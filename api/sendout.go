package main

import (
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type sendout struct {
	ID              int64      `json:"id"`
	LabOrderID      int64      `json:"labOrderId"`
	ExternalLabName string     `json:"externalLabName"`
	TrackingRef     string     `json:"trackingRef"`
	State           string     `json:"state"`
	ExpectedBy      string     `json:"expectedBy"`
	DispatchedBy    *string    `json:"dispatchedBy"`
	DispatchedAt    *time.Time `json:"dispatchedAt"`
	Revision        int        `json:"revision"`
	CreatedAt       time.Time  `json:"createdAt"`
	Overdue         bool       `json:"overdue"`
}

type criticalAck struct {
	ID             int64      `json:"id"`
	LabOrderID     int64      `json:"labOrderId"`
	RecordedBy     string     `json:"recordedBy"`
	CreatedAt      time.Time  `json:"createdAt"`
	AcknowledgedBy *string    `json:"acknowledgedBy"`
	AcknowledgedAt *time.Time `json:"acknowledgedAt"`
	Overdue        bool       `json:"overdue"`
}

// Match lab order visibility: doctors follow the visit, technicians the lab.
const scopedLabOrders = `SELECT o.id FROM lab_orders o JOIN appointments v ON v.id=o.appointment_id
 JOIN staff_grants g ON g.id=$1::uuid AND g.active
 WHERE (g.role='doctor' AND g.department_id IS NOT DISTINCT FROM v.department_id)
 OR (g.role='lab_technician' AND g.department_id IS NOT DISTINCT FROM o.lab_department_id)`

const sendoutColumns = `id,lab_order_id,external_lab_name,tracking_ref,state,expected_by::text,
 dispatched_by::text,dispatched_at,revision,created_at,
 expected_by < (now() AT TIME ZONE 'Asia/Kolkata')::date AND state <> 'result_received' AS overdue`

const ackColumns = `id,lab_order_id,recorded_by::text,created_at,acknowledged_by::text,acknowledged_at,
 acknowledged_at IS NULL AND created_at < now() - interval '30 minutes' AS overdue`

func (a app) listSendouts(w http.ResponseWriter, r *http.Request) {
	grant := requestStaffPrincipal(r).AssignmentID
	rows, err := a.db.Query(r.Context(), `SELECT `+sendoutColumns+` FROM lab_sendouts
 WHERE lab_order_id IN (`+scopedLabOrders+`) ORDER BY overdue DESC,expected_by,id`, grant)
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sendout])
	if err != nil {
		databaseError(w, err)
		return
	}
	rows, err = a.db.Query(r.Context(), `SELECT `+ackColumns+` FROM critical_result_acks
 WHERE lab_order_id IN (`+scopedLabOrders+`) ORDER BY overdue DESC,id DESC`, grant)
	if err != nil {
		databaseError(w, err)
		return
	}
	acks, err := pgx.CollectRows(rows, pgx.RowToStructByPos[criticalAck])
	if err != nil {
		databaseError(w, err)
		return
	}
	// Names for the rows above, so a doctor can see which patient and value this is.
	type orderInfo struct {
		OrderID    int64  `json:"orderId"`
		Patient    string `json:"patient"`
		TestCode   string `json:"testCode"`
		Result     string `json:"result"`
		ResultedBy string `json:"resultedBy"`
	}
	rows, err = a.db.Query(r.Context(), `SELECT o.id,p.alias,o.test_code,COALESCE(o.result,''),COALESCE(s.display_name,'')
 FROM lab_orders o JOIN appointments v ON v.id=o.appointment_id JOIN patients p ON p.id=v.patient_id
 LEFT JOIN staff_accounts s ON s.id=o.resulted_by WHERE o.id IN (`+scopedLabOrders+`)
 AND o.id IN (SELECT lab_order_id FROM lab_sendouts UNION SELECT lab_order_id FROM critical_result_acks)`, grant)
	if err != nil {
		databaseError(w, err)
		return
	}
	orders, err := pgx.CollectRows(rows, pgx.RowToStructByPos[orderInfo])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, map[string]any{"sendouts": items, "criticalAcks": acks, "orders": orders})
}

func scanSendout(row pgx.Row) (s sendout, err error) {
	err = row.Scan(&s.ID, &s.LabOrderID, &s.ExternalLabName, &s.TrackingRef, &s.State, &s.ExpectedBy, &s.DispatchedBy, &s.DispatchedAt, &s.Revision, &s.CreatedAt, &s.Overdue)
	return
}

func (a app) saveSendoutEvent(w http.ResponseWriter, r *http.Request, tx pgx.Tx, s sendout, action string, status int) {
	_, err := tx.Exec(r.Context(), `INSERT INTO lab_sendout_events(sendout_id,revision,state,actor_staff_id)
 VALUES($1,$2,$3,$4::uuid)`, s.ID, s.Revision, s.State, requestStaffPrincipal(r).StaffID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, action, s.ID) {
		respond(w, status, s)
	}
}

func (a app) createSendout(w http.ResponseWriter, r *http.Request) {
	var in struct {
		LabOrderID                               int64 `json:"labOrderId"`
		ExternalLabName, TrackingRef, ExpectedBy string
	}
	if !decode(w, r, &in) {
		return
	}
	in.ExternalLabName = strings.TrimSpace(in.ExternalLabName)
	in.TrackingRef = strings.TrimSpace(in.TrackingRef)
	key := r.Header.Get("Idempotency-Key")
	date, err := time.Parse("2006-01-02", in.ExpectedBy)
	if err != nil || date.Year() < 1 || in.LabOrderID < 1 || !requestKey.MatchString(key) || in.ExternalLabName == "" || utf8.RuneCountInString(in.ExternalLabName) > 100 || utf8.RuneCountInString(in.TrackingRef) > 60 {
		problem(w, 400, "Provide a valid order, external lab, tracking reference, expected date and request key.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), sendoutWrite)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	p := requestStaffPrincipal(r)
	var allowed bool
	err = tx.QueryRow(r.Context(), `SELECT $2::bigint IN (`+scopedLabOrders+`)`, p.AssignmentID, in.LabOrderID).Scan(&allowed)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !allowed {
		problem(w, 403, "Select an order in your laboratory.")
		return
	}
	s, err := scanSendout(tx.QueryRow(r.Context(), `SELECT `+sendoutColumns+` FROM lab_sendouts WHERE created_by=$1::uuid AND idempotency_key=$2`, p.StaffID, key))
	if err == nil {
		if s.LabOrderID != in.LabOrderID || s.ExternalLabName != in.ExternalLabName || s.TrackingRef != in.TrackingRef || s.ExpectedBy != in.ExpectedBy {
			problem(w, 409, "This key was used for different details.")
			return
		}
		respond(w, 200, s)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var resulted bool
	if err = tx.QueryRow(r.Context(), `SELECT status='resulted' FROM lab_orders WHERE id=$1`, in.LabOrderID).Scan(&resulted); err != nil {
		databaseError(w, err)
		return
	}
	if resulted {
		problem(w, 409, "This order already has a result, so it cannot be sent out.")
		return
	}
	s, err = scanSendout(tx.QueryRow(r.Context(), `INSERT INTO lab_sendouts(lab_order_id,external_lab_name,tracking_ref,expected_by,created_by,idempotency_key)
 VALUES($1,$2,$3,$4::text::date,$5::uuid,$6) RETURNING `+sendoutColumns, in.LabOrderID, in.ExternalLabName, in.TrackingRef, in.ExpectedBy, p.StaffID, key))
	if err != nil {
		databaseError(w, err)
		return
	}
	a.saveSendoutEvent(w, r, tx, s, "sendout.create", 201)
}

func (a app) changeSendout(from, to, action string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parseVisitID(r)
		var in struct{ ExpectedRevision int }
		if !decode(w, r, &in) {
			return
		}
		if !ok || in.ExpectedRevision < 1 {
			problem(w, 400, "Select a send-out and revision.")
			return
		}
		tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), sendoutWrite)
		if !ok {
			return
		}
		defer tx.Rollback(r.Context())
		p := requestStaffPrincipal(r)
		s, err := scanSendout(tx.QueryRow(r.Context(), `UPDATE lab_sendouts SET state=$2,revision=revision+1,
 dispatched_by=COALESCE(dispatched_by,$3::uuid),dispatched_at=COALESCE(dispatched_at,clock_timestamp())
 WHERE id=$4 AND revision=$5 AND state=$6 AND lab_order_id IN (`+scopedLabOrders+`)
 RETURNING `+sendoutColumns, p.AssignmentID, to, p.StaffID, id, in.ExpectedRevision, from))
		if errors.Is(err, pgx.ErrNoRows) {
			problem(w, 409, "This send-out is unavailable, changed or cannot move to that state.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
		a.saveSendoutEvent(w, r, tx, s, action, 200)
	}
}

func (a app) acknowledgeCriticalResult(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	if !ok {
		problem(w, 400, "Select a critical result.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), criticalAcknowledge)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	p := requestStaffPrincipal(r)
	var ack criticalAck
	err := tx.QueryRow(r.Context(), `UPDATE critical_result_acks SET acknowledged_by=$2::uuid,acknowledged_at=clock_timestamp()
 WHERE id=$3 AND acknowledged_at IS NULL AND recorded_by<>$2::uuid AND lab_order_id IN (`+scopedLabOrders+`)
 RETURNING `+ackColumns, p.AssignmentID, p.StaffID, id).Scan(&ack.ID, &ack.LabOrderID, &ack.RecordedBy, &ack.CreatedAt, &ack.AcknowledgedBy, &ack.AcknowledgedAt, &ack.Overdue)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "Select an unacknowledged result recorded by another staff member.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "lab.acknowledge", id) {
		respond(w, 200, ack)
	}
}
