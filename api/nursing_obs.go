package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type nursingObsInput struct {
	AdmissionID       int    `json:"admissionId"`
	Pulse             int    `json:"pulse"`
	Systolic          int    `json:"systolic"`
	Diastolic         int    `json:"diastolic"`
	TemperatureTenths int    `json:"temperatureTenths"`
	Spo2              int    `json:"spo2"`
	RespiratoryRate   int    `json:"respiratoryRate"`
	Note              string `json:"note"`
	CorrectsID        *int64 `json:"correctsId"`
}
type nursingObs struct {
	nursingObsInput
	ID         int64     `json:"id"`
	BedID      int       `json:"bedId"`
	RecordedBy string    `json:"recordedBy"`
	RecordedAt time.Time `json:"recordedAt"`
}

const nursingObsColumns = `id,admission_id,bed_id,pulse,systolic,diastolic,temperature_tenths,spo2,respiratory_rate,note,corrects_id,recorded_by::text,recorded_at`

func scanNursingObs(r pgx.Row) (o nursingObs, err error) {
	err = r.Scan(&o.ID, &o.AdmissionID, &o.BedID, &o.Pulse, &o.Systolic, &o.Diastolic, &o.TemperatureTenths, &o.Spo2, &o.RespiratoryRate, &o.Note, &o.CorrectsID, &o.RecordedBy, &o.RecordedAt)
	return
}
func (a app) listNursingObs(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT `+nursingObsColumns+` FROM nursing_observations WHERE instance_id=(SELECT id FROM demo_instance WHERE singleton) ORDER BY recorded_at DESC,id DESC`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []nursingObs{}
	for rows.Next() {
		o, e := scanNursingObs(rows)
		if e != nil {
			databaseError(w, e)
			return
		}
		out = append(out, o)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, out)
}
func (a app) createNursingObs(w http.ResponseWriter, r *http.Request) {
	var in nursingObsInput
	if !decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if instance == "" || !requestKey.MatchString(key) || in.AdmissionID < 1 || in.Pulse < 1 || in.Pulse > 300 || in.Systolic < 1 || in.Systolic > 300 || in.Diastolic < 1 || in.Diastolic > 200 || in.Diastolic > in.Systolic || in.TemperatureTenths < 250 || in.TemperatureTenths > 450 || in.Spo2 < 1 || in.Spo2 > 100 || in.RespiratoryRate < 1 || in.RespiratoryRate > 100 || utf8.RuneCountInString(in.Note) > 200 || (in.CorrectsID != nil && *in.CorrectsID < 1) {
		problem(w, 400, "Provide a valid admission and observation values.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, nursingObsWrite)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanNursingObs(tx.QueryRow(r.Context(), `SELECT `+nursingObsColumns+` FROM nursing_observations WHERE instance_id=$1::uuid AND recorded_by=$2::uuid AND request_key=$3`, instance, actor, key))
	if err == nil {
		if saved.AdmissionID != in.AdmissionID || saved.Pulse != in.Pulse || saved.Systolic != in.Systolic || saved.Diastolic != in.Diastolic || saved.TemperatureTenths != in.TemperatureTenths || saved.Spo2 != in.Spo2 || saved.RespiratoryRate != in.RespiratoryRate || saved.Note != in.Note || !sameObsID(saved.CorrectsID, in.CorrectsID) {
			problem(w, 409, "This key was used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var bed int
	err = tx.QueryRow(r.Context(), `SELECT bed_id FROM admissions WHERE id=$1 AND status='placed' FOR UPDATE`, in.AdmissionID).Scan(&bed)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 400, "Select a placed admission.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if in.CorrectsID != nil {
		var exists bool
		err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM nursing_observations WHERE id=$1 AND admission_id=$2 AND instance_id=$3::uuid)`, *in.CorrectsID, in.AdmissionID, instance).Scan(&exists)
		if err != nil {
			databaseError(w, err)
			return
		}
		if !exists {
			problem(w, 400, "Select an observation from this admission.")
			return
		}
	}
	saved, err = scanNursingObs(tx.QueryRow(r.Context(), `INSERT INTO nursing_observations(instance_id,admission_id,bed_id,pulse,systolic,diastolic,temperature_tenths,spo2,respiratory_rate,note,corrects_id,recorded_by,request_key) VALUES($1::uuid,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12::uuid,$13) RETURNING `+nursingObsColumns, instance, in.AdmissionID, bed, in.Pulse, in.Systolic, in.Diastolic, in.TemperatureTenths, in.Spo2, in.RespiratoryRate, in.Note, in.CorrectsID, actor, key))
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "nursing.observation", saved.ID) {
		respond(w, 201, saved)
	}
}
func sameObsID(a, b *int64) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

type nursingHandoff struct {
	ID             int64      `json:"id"`
	WardID         int        `json:"wardId"`
	BedSet         string     `json:"bedSet"`
	Note           string     `json:"note"`
	RecordedBy     string     `json:"recordedBy"`
	RecordedAt     time.Time  `json:"recordedAt"`
	AcknowledgedBy string     `json:"acknowledgedBy"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt"`
	Overdue        bool       `json:"overdue"`
}

const nursingHandoffColumns = `h.id,h.ward_id,h.bed_set,h.note,h.recorded_by::text,h.recorded_at,COALESCE(a.acknowledged_by::text,''),a.acknowledged_at,(a.handoff_id IS NULL AND h.recorded_at < clock_timestamp()-interval '30 minutes')`

func scanNursingHandoff(row pgx.Row) (h nursingHandoff, err error) {
	err = row.Scan(&h.ID, &h.WardID, &h.BedSet, &h.Note, &h.RecordedBy, &h.RecordedAt, &h.AcknowledgedBy, &h.AcknowledgedAt, &h.Overdue)
	return
}
func (a app) listNursingShiftHandoffs(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT `+nursingHandoffColumns+` FROM nursing_shift_handoffs h LEFT JOIN nursing_shift_acknowledgements a ON a.handoff_id=h.id WHERE h.instance_id=(SELECT id FROM demo_instance WHERE singleton) ORDER BY h.recorded_at DESC,h.id DESC`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []nursingHandoff{}
	for rows.Next() {
		h, e := scanNursingHandoff(rows)
		if e != nil {
			databaseError(w, e)
			return
		}
		out = append(out, h)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, out)
}
func (a app) createNursingShiftHandoff(w http.ResponseWriter, r *http.Request) {
	var in struct {
		WardID int    `json:"wardId"`
		BedSet string `json:"bedSet"`
		Note   string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.BedSet = strings.TrimSpace(in.BedSet)
	in.Note = strings.TrimSpace(in.Note)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || in.WardID < 1 || utf8.RuneCountInString(in.BedSet) < 1 || utf8.RuneCountInString(in.BedSet) > 200 || utf8.RuneCountInString(in.Note) < 1 || utf8.RuneCountInString(in.Note) > 500 {
		problem(w, 400, "Provide a ward, bed set and handoff note.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, nursingObsWrite)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	actor := requestStaffPrincipal(r).StaffID
	var id int64
	var ward int
	var beds, note string
	err := tx.QueryRow(r.Context(), `SELECT id,ward_id,bed_set,note FROM nursing_shift_handoffs WHERE instance_id=$1::uuid AND recorded_by=$2::uuid AND request_key=$3`, instance, actor, key).Scan(&id, &ward, &beds, &note)
	if err == nil {
		if ward != in.WardID || beds != in.BedSet || note != in.Note {
			problem(w, 409, "This key was used for different details.")
			return
		}
		respond(w, 200, map[string]int64{"id": id})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var exists bool
	err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM wards WHERE id=$1)`, in.WardID).Scan(&exists)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 400, "Select an existing ward.")
		return
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO nursing_shift_handoffs(instance_id,ward_id,bed_set,note,recorded_by,request_key) VALUES($1::uuid,$2,$3,$4,$5::uuid,$6) RETURNING id`, instance, in.WardID, in.BedSet, in.Note, actor, key).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "nursing.handoff", id) {
		respond(w, 201, map[string]int64{"id": id})
	}
}
func (a app) ackNursingShiftHandoff(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		problem(w, 400, "Select a handoff.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), nursingObsWrite)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	var writer string
	err = tx.QueryRow(r.Context(), `SELECT recorded_by::text FROM nursing_shift_handoffs WHERE id=$1 AND instance_id=$2::uuid FOR UPDATE`, id, r.Header.Get("Demo-Instance")).Scan(&writer)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Handoff not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	if actor == writer {
		problem(w, 409, "A different nurse must acknowledge this handoff.")
		return
	}
	var exists bool
	err = tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM nursing_shift_acknowledgements WHERE handoff_id=$1)`, id).Scan(&exists)
	if err != nil {
		databaseError(w, err)
		return
	}
	if exists {
		problem(w, 409, "This handoff is already acknowledged.")
		return
	}
	_, err = tx.Exec(r.Context(), `INSERT INTO nursing_shift_acknowledgements(handoff_id,acknowledged_by) VALUES($1,$2::uuid)`, id, actor)
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "nursing.ack", id) {
		respond(w, 200, map[string]int64{"id": id})
	}
}
