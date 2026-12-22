package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"github.com/jackc/pgx/v5"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const maxAttachmentSize = 10 << 20

type attachmentResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (w *attachmentResponse) Header() http.Header { return w.header }
func (w *attachmentResponse) WriteHeader(status int) {
	if w.status == 0 {
		w.status = status
	}
}
func (w *attachmentResponse) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(200)
	}
	return w.body.Write(b)
}

func (a app) attachmentAuth(required permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out := &attachmentResponse{header: make(http.Header)}
		p, token, err := a.staffSession(r)
		defer func() {
			status := out.status
			if status == 0 {
				status = 200
			}
			var attachment, patient any
			if strings.HasPrefix(r.URL.Path, "/api/attachments/") {
				if id, e := strconv.ParseInt(r.PathValue("id"), 10, 64); e == nil && id > 0 {
					attachment = id
				}
			}
			if strings.HasPrefix(r.URL.Path, "/api/patients/") {
				if id, e := strconv.ParseInt(r.PathValue("id"), 10, 32); e == nil && id > 0 {
					patient = id
				}
			}
			_, logErr := a.db.Exec(context.WithoutCancel(r.Context()), `INSERT INTO attachment_access_log(attachment_id,patient_id,facility_id,staff_id,action,allowed) VALUES($1,$2,NULLIF($3,'')::uuid,NULLIF($4,'')::uuid,$5,$6)`, attachment, patient, p.FacilityID, p.StaffID, r.Method+" "+r.Pattern, status < 400)
			if logErr != nil {
				problem(w, 500, "Could not record attachment access.")
				return
			}
			for k, values := range out.header {
				for _, v := range values {
					w.Header().Add(k, v)
				}
			}
			w.WriteHeader(status)
			_, _ = w.Write(out.body.Bytes())
		}()
		if errors.Is(err, pgx.ErrNoRows) {
			problem(out, 401, "A current staff session is required.")
			return
		}
		if err != nil {
			databaseError(out, err)
			return
		}
		if !p.allows(required) || p.MustChangePassword {
			problem(out, 403, "This staff role cannot perform this action.")
			return
		}
		if r.Method != http.MethodGet && subtle.ConstantTimeCompare([]byte(r.Header.Get("X-CSRF-Token")), []byte(csrfToken(token))) != 1 {
			problem(out, 403, "A valid session CSRF token is required.")
			return
		}
		next(out, r.WithContext(context.WithValue(r.Context(), staffPrincipalKey{}, p)))
	}
}
func attachmentID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}
func attachmentRandom() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}
func attachmentType(data []byte, t string) bool {
	switch t {
	case "application/pdf":
		return len(data) >= 5 && string(data[:5]) == "%PDF-"
	case "image/png":
		return len(data) >= 8 && string(data[:8]) == "\x89PNG\r\n\x1a\n"
	case "image/jpeg":
		return len(data) >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff
	}
	return false
}

func (a app) attachmentTx(w http.ResponseWriter, r *http.Request, required permission) (pgx.Tx, bool) {
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), required)
	if !ok {
		return nil, false
	}
	fail := func() { _ = tx.Rollback(r.Context()) }
	p := requestStaffPrincipal(r)
	current, _, err := readStaffSession(r, tx, true)
	if errors.Is(err, pgx.ErrNoRows) {
		fail()
		problem(w, 401, "A current staff session is required.")
		return nil, false
	}
	if err != nil {
		fail()
		databaseError(w, err)
		return nil, false
	}
	if current.StaffID != p.StaffID || current.FacilityID != p.FacilityID || current.AssignmentID != p.AssignmentID || current.MustChangePassword || !current.allows(required) {
		fail()
		problem(w, 403, "This staff role cannot perform this action.")
		return nil, false
	}
	return tx, true
}
func (a app) listAttachments(w http.ResponseWriter, r *http.Request) {
	id, err := attachmentID(r)
	if err != nil {
		problem(w, 400, "Invalid patient.")
		return
	}
	tx, ok := a.attachmentTx(w, r, receptionRead)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	rows, err := tx.Query(r.Context(), `WITH canonical AS (
 SELECT COALESCE((SELECT x.target_patient_id FROM patient_reconciliations x
   JOIN demo_instance d ON d.id=x.instance_id WHERE x.temporary_patient_id=$1), $1) AS id
 )
 SELECT a.id,a.title,a.content_type,a.size_bytes,a.created_at,a.patient_id,p.alias
 FROM patient_attachments a JOIN patients p ON p.id=a.patient_id CROSS JOIN canonical c
 WHERE (a.patient_id=c.id OR EXISTS (SELECT 1 FROM patient_reconciliations x
   JOIN demo_instance d ON d.id=x.instance_id
   WHERE x.target_patient_id=c.id AND x.temporary_patient_id=a.patient_id))
 AND a.facility_id=$2::uuid AND a.revoked_at IS NULL ORDER BY a.id DESC`, id, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type item struct {
		ID           int64     `json:"id"`
		Title        string    `json:"title"`
		ContentType  string    `json:"contentType"`
		Size         int64     `json:"sizeBytes"`
		CreatedAt    time.Time `json:"createdAt"`
		PatientID    int64     `json:"patientId"`
		PatientAlias string    `json:"patientAlias"`
	}
	items := []item{}
	for rows.Next() {
		var v item
		if err = rows.Scan(&v.ID, &v.Title, &v.ContentType, &v.Size, &v.CreatedAt, &v.PatientID, &v.PatientAlias); err != nil {
			databaseError(w, err)
			return
		}
		items = append(items, v)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	rows.Close()
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, items)
}
func (a app) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := attachmentID(r)
	if err != nil {
		problem(w, 400, "Invalid patient.")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAttachmentSize+1)
	data, err := io.ReadAll(r.Body)
	if err != nil || len(data) > maxAttachmentSize {
		problem(w, 413, "File exceeds the 10 MB limit.")
		return
	}
	typ := r.Header.Get("Content-Type")
	title := strings.TrimSpace(r.Header.Get("X-Attachment-Title"))
	if len(title) == 0 || len(title) > 200 || !attachmentType(data, typ) {
		problem(w, 415, "Use a PDF, PNG or JPEG with matching contents and a valid title.")
		return
	}
	dir := os.Getenv("FRONT_DESK_ATTACHMENT_DIR")
	if dir == "" {
		problem(w, 503, "Attachment storage is not configured.")
		return
	}
	if err = os.MkdirAll(dir, 0700); err != nil {
		problem(w, 500, "Attachment storage is unavailable.")
		return
	}
	name, err := attachmentRandom()
	if err != nil {
		problem(w, 500, "Attachment storage is unavailable.")
		return
	}
	path := filepath.Join(dir, name)
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		problem(w, 500, "Attachment storage is unavailable.")
		return
	}
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(path)
		}
	}()
	_, err = file.Write(data)
	if err == nil {
		err = file.Sync()
	}
	if e := file.Close(); err == nil {
		err = e
	}
	if err != nil {
		problem(w, 500, "Could not save file.")
		return
	}
	tx, ok := a.attachmentTx(w, r, receptionWrite)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	p := requestStaffPrincipal(r)
	// Serialize with reconciliation, which locks the same patient row before
	// creating the link. New documents must use the permanent chart afterwards.
	var patientID int64
	err = tx.QueryRow(r.Context(), `SELECT id FROM patients WHERE id=$1 FOR UPDATE`, id).Scan(&patientID)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Patient not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	var linked bool
	err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM patient_reconciliations x JOIN demo_instance d ON d.id=x.instance_id WHERE x.temporary_patient_id=$1)`, patientID).Scan(&linked)
	if err != nil {
		databaseError(w, err)
		return
	}
	if linked {
		problem(w, 409, "This temporary chart is linked. Upload to the permanent patient chart instead.")
		return
	}
	sum := sha256.Sum256(data)
	var attachment int64
	err = tx.QueryRow(r.Context(), `INSERT INTO patient_attachments(facility_id,patient_id,title,content_type,size_bytes,sha256,storage_path,created_by) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8::uuid) RETURNING id`, p.FacilityID, id, title, typ, len(data), sum[:], name, p.StaffID).Scan(&attachment)
	if err == nil {
		_, err = tx.Exec(r.Context(), `INSERT INTO attachment_versions(attachment_id,version,content_type,size_bytes,sha256,storage_path,created_by) VALUES($1,1,$2,$3,$4,$5,$6::uuid)`, attachment, typ, len(data), sum[:], name, p.StaffID)
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	keep = true
	respond(w, 201, map[string]any{"id": attachment})
}
func (a app) createAttachmentGrant(w http.ResponseWriter, r *http.Request) {
	id, err := attachmentID(r)
	if err != nil {
		problem(w, 400, "Invalid attachment.")
		return
	}
	var input struct {
		Seconds int `json:"seconds"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.Seconds == 0 {
		input.Seconds = 300
	}
	if input.Seconds < 1 || input.Seconds > 3600 {
		problem(w, 400, "Expiration must be between 1 and 3600 seconds.")
		return
	}
	token, err := attachmentRandom()
	if err != nil {
		problem(w, 500, "Could not create link.")
		return
	}
	digest := sha256.Sum256([]byte(token))
	tx, ok := a.attachmentTx(w, r, receptionWrite)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	var grant int64
	var expiry time.Time
	p := requestStaffPrincipal(r)
	err = tx.QueryRow(r.Context(), `INSERT INTO attachment_grants(attachment_id,token_hash,expires_at,created_by) SELECT id,$2,clock_timestamp()+$3*interval '1 second',$4::uuid FROM patient_attachments WHERE id=$1 AND facility_id=$5::uuid AND revoked_at IS NULL RETURNING id,expires_at`, id, digest[:], input.Seconds, p.StaffID, p.FacilityID).Scan(&grant, &expiry)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Attachment not found.")
		return
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 201, map[string]any{"id": grant, "token": token, "expiresAt": expiry})
}
func (a app) downloadAttachment(w http.ResponseWriter, r *http.Request) {
	id, err := attachmentID(r)
	if err != nil {
		problem(w, 400, "Invalid attachment.")
		return
	}
	tx, ok := a.attachmentTx(w, r, receptionRead)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	var name, typ string
	var size int64
	var digest []byte
	err = tx.QueryRow(r.Context(), `SELECT storage_path,content_type,size_bytes,sha256 FROM patient_attachments WHERE id=$1 AND facility_id=$2::uuid AND revoked_at IS NULL FOR SHARE`, id, requestStaffPrincipal(r).FacilityID).Scan(&name, &typ, &size, &digest)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Attachment not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if token := r.URL.Query().Get("grant"); token != "" {
		sum := sha256.Sum256([]byte(token))
		var valid bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM attachment_grants WHERE attachment_id=$1 AND token_hash=$2 AND revoked_at IS NULL AND expires_at>clock_timestamp())`, id, sum[:]).Scan(&valid)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !valid {
			problem(w, 403, "This link has expired or been revoked.")
			return
		}
	}
	dir := os.Getenv("FRONT_DESK_ATTACHMENT_DIR")
	if dir == "" || filepath.Base(name) != name {
		problem(w, 500, "Attachment storage is unavailable.")
		return
	}
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil || int64(len(data)) != size {
		problem(w, 500, "Attachment storage is unavailable.")
		return
	}
	sum := sha256.Sum256(data)
	if subtle.ConstantTimeCompare(sum[:], digest) != 1 {
		problem(w, 500, "Attachment integrity check failed.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
func (a app) revokeAttachment(w http.ResponseWriter, r *http.Request) {
	a.revokeAttachmentRecord(w, r, false)
}
func (a app) revokeAttachmentGrant(w http.ResponseWriter, r *http.Request) {
	a.revokeAttachmentRecord(w, r, true)
}
func (a app) revokeAttachmentRecord(w http.ResponseWriter, r *http.Request, grant bool) {
	id, err := attachmentID(r)
	if err != nil {
		problem(w, 400, "Invalid record.")
		return
	}
	tx, ok := a.attachmentTx(w, r, receptionWrite)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	query := `UPDATE patient_attachments SET revoked_at=clock_timestamp() WHERE id=$1 AND facility_id=$2::uuid AND revoked_at IS NULL`
	if grant {
		query = `UPDATE attachment_grants g SET revoked_at=clock_timestamp() FROM patient_attachments a WHERE g.id=$1 AND a.id=g.attachment_id AND a.facility_id=$2::uuid AND g.revoked_at IS NULL`
	}
	result, err := tx.Exec(r.Context(), query, id, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if result.RowsAffected() != 1 {
		problem(w, 404, "Record not found.")
		return
	}
	if err = tx.Commit(r.Context()); err != nil {
		databaseError(w, err)
		return
	}
	w.WriteHeader(204)
}
