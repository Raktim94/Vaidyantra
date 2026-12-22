package main

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

const maxTaskEvidenceSize = 1 << 20

type taskEvidence struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	ContentType string    `json:"contentType"`
	Size        int       `json:"size"`
	ActorID     string    `json:"actorId"`
	CreatedAt   time.Time `json:"createdAt"`
}

func (a app) addTaskEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := attachmentID(r)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	rawTitle, titleErr := url.PathUnescape(r.Header.Get("X-Attachment-Title"))
	title, typ := strings.TrimSpace(rawTitle), r.Header.Get("Content-Type")
	if err != nil || titleErr != nil || !utf8.ValidString(title) || strings.ContainsAny(title, "\x00\r\n") || !requestKey.MatchString(key) || instance == "" || len(title) == 0 || len(title) > 200 {
		problem(w, 400, "Select a task and provide a title and request key.")
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxTaskEvidenceSize))
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			problem(w, 413, "Evidence must be no larger than 1 MiB.")
		} else {
			problem(w, 400, "Could not read the evidence file. Please try again.")
		}
		return
	}
	if !attachmentType(data, typ) {
		problem(w, 400, "Choose a PDF, PNG or JPEG file with matching content.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, receptionWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	// Serialize retries for the same actor and request key before checking for
	// an existing attachment. The task lock alone cannot do this: a reused key
	// may be submitted concurrently against two different tasks.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, instance+":"+actor+":"+key); err != nil {
		databaseError(w, err)
		return
	}
	var existingID, existingTask int64
	var existingTitle, existingType string
	var existingData []byte
	err = tx.QueryRow(ctx, `SELECT id,task_id,title,content_type,content FROM task_evidence_attachments WHERE instance_id=$1::uuid AND actor_staff_id=$2::uuid AND request_key=$3`, instance, actor, key).Scan(&existingID, &existingTask, &existingTitle, &existingType, &existingData)
	if err == nil {
		if existingTask != id || existingTitle != title || existingType != typ || !bytes.Equal(existingData, data) {
			problem(w, 409, "This request key was already used for different evidence.")
			return
		}
		respond(w, 200, map[string]any{"id": existingID})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var owner, status string
	err = tx.QueryRow(ctx, `SELECT owner_staff_id::text,status FROM work_tasks WHERE id=$1 AND instance_id=$2::uuid FOR UPDATE`, id, instance).Scan(&owner, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Task not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if owner != actor {
		problem(w, 403, "Only the accountable owner can attach evidence.")
		return
	}
	if status != "open" {
		problem(w, 409, "Evidence can only be added to an open task.")
		return
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM task_evidence_attachments WHERE task_id=$1`, id).Scan(&count); err != nil {
		databaseError(w, err)
		return
	}
	if count >= 20 {
		problem(w, 409, "This task already has 20 evidence attachments.")
		return
	}
	var evidenceID int64
	err = tx.QueryRow(ctx, `INSERT INTO task_evidence_attachments(task_id,instance_id,actor_staff_id,request_key,title,content_type,content) VALUES($1,$2::uuid,$3::uuid,$4,$5,$6,$7) RETURNING id`, id, instance, actor, key, title, typ, data).Scan(&evidenceID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "task.change", id) {
		return
	}
	respond(w, 201, map[string]any{"id": evidenceID})
}

func (a app) listTaskEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := attachmentID(r)
	if err != nil {
		problem(w, 400, "Select a task.")
		return
	}
	var exists bool
	if err = a.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM work_tasks t JOIN demo_instance d ON d.id=t.instance_id WHERE t.id=$1)`, id).Scan(&exists); err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 404, "Task not found.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT e.id,e.title,e.content_type,octet_length(e.content),e.actor_staff_id::text,e.created_at FROM task_evidence_attachments e JOIN work_tasks t ON t.id=e.task_id AND t.instance_id=e.instance_id JOIN demo_instance d ON d.id=e.instance_id WHERE e.task_id=$1 ORDER BY e.id`, id)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	items := []taskEvidence{}
	for rows.Next() {
		var e taskEvidence
		if err = rows.Scan(&e.ID, &e.Title, &e.ContentType, &e.Size, &e.ActorID, &e.CreatedAt); err != nil {
			databaseError(w, err)
			return
		}
		items = append(items, e)
	}
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, items)
}

func (a app) downloadTaskEvidence(w http.ResponseWriter, r *http.Request) {
	taskID, err := attachmentID(r)
	evidenceID, e := strconv.ParseInt(r.PathValue("evidenceId"), 10, 64)
	if err != nil || e != nil || evidenceID < 1 {
		problem(w, 400, "Select evidence.")
		return
	}
	var data []byte
	var typ string
	err = a.db.QueryRow(r.Context(), `SELECT e.content,e.content_type FROM task_evidence_attachments e JOIN work_tasks t ON t.id=e.task_id AND t.instance_id=e.instance_id JOIN demo_instance d ON d.id=e.instance_id WHERE e.id=$1 AND e.task_id=$2`, evidenceID, taskID).Scan(&data, &typ)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Evidence not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Content-Disposition", "attachment")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(data)
}
