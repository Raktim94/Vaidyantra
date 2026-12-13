package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type labTest struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

var labTests = []labTest{{"cbc", "Complete blood count"}, {"glucose", "Blood glucose"}, {"urinalysis", "Urinalysis"}}

type labOrderRecord struct {
	ID            int64      `json:"id"`
	AppointmentID int64      `json:"appointmentId"`
	Patient       string     `json:"patient"`
	TestCode      string     `json:"testCode"`
	Status        string     `json:"status"`
	Result        *string    `json:"result"`
	OrderedBy     string     `json:"orderedBy"`
	OrderedAt     time.Time  `json:"orderedAt"`
	CollectedBy   *string    `json:"collectedBy"`
	CollectedAt   *time.Time `json:"collectedAt"`
	ResultedBy    *string    `json:"resultedBy"`
	ResultedAt    *time.Time `json:"resultedAt"`
}

// Lab data is never exposed through the anonymous reception demo mode.
func (a app) requireLabStaff(required permission, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !a.staffAccess {
			problem(w, http.StatusForbidden, "Staff access is required for laboratory work.")
			return
		}
		a.requireStaff(required, next)(w, r)
	}
}

func (a app) labCatalogue(w http.ResponseWriter, r *http.Request) { respond(w, 200, labTests) }
func (a app) listLabOrders(w http.ResponseWriter, r *http.Request) {
	var visitID int64
	if raw := r.URL.Query().Get("appointmentId"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id < 1 {
			problem(w, 400, "Select a valid visit.")
			return
		}
		visitID = id
	}
	rows, err := a.db.Query(r.Context(), `SELECT o.id,o.appointment_id,p.alias,o.test_code,o.status,o.result,o.ordered_by::text,o.ordered_at,o.collected_by::text,o.collected_at,o.resulted_by::text,o.resulted_at FROM lab_orders o JOIN appointments a ON a.id=o.appointment_id JOIN patients p ON p.id=a.patient_id WHERE ($1::bigint=0 OR o.appointment_id=$1) AND ($2::text = '' OR EXISTS (SELECT 1 FROM staff_grants g WHERE g.staff_id::text=$2 AND g.department_id IS NOT DISTINCT FROM a.department_id)) ORDER BY o.ordered_at DESC,o.id DESC LIMIT 200`, visitID, doctorScope(r))
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	orders := []labOrderRecord{}
	for rows.Next() {
		var order labOrderRecord
		if err := rows.Scan(&order.ID, &order.AppointmentID, &order.Patient, &order.TestCode, &order.Status, &order.Result, &order.OrderedBy, &order.OrderedAt, &order.CollectedBy, &order.CollectedAt, &order.ResultedBy, &order.ResultedAt); err != nil {
			databaseError(w, err)
			return
		}
		orders = append(orders, order)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, orders)
}
func (a app) createLabOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	if !ok {
		problem(w, 400, "Select a valid visit.")
		return
	}
	var input struct {
		TestCode string `json:"testCode"`
	}
	if !decode(w, r, &input) {
		return
	}
	valid := false
	for _, test := range labTests {
		if input.TestCode == test.Code {
			valid = true
		}
	}
	if !valid {
		problem(w, 400, "Choose a test from the catalogue.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), labOrder)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	if !doctorVisitAccess(w, r, tx, id) {
		return
	}
	var status string
	err := tx.QueryRow(r.Context(), `SELECT status FROM appointments WHERE id=$1 FOR SHARE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Visit not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if status != "handed_off" {
		problem(w, 409, "Only a handed-off visit can have lab orders.")
		return
	}
	var result struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO lab_orders(appointment_id,test_code,ordered_by) VALUES($1,$2,$3::text::uuid) RETURNING id,status`, id, input.TestCode, requestStaffPrincipal(r).StaffID).Scan(&result.ID, &result.Status)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !commitWorkflow(w, r, tx, "lab.order", result.ID) {
		return
	}
	respond(w, 201, result)
}
func (a app) updateLabOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseVisitID(r)
	if !ok {
		problem(w, 400, "Select a valid lab order.")
		return
	}
	var input struct {
		Action string `json:"action"`
		Result string `json:"result"`
	}
	if !decode(w, r, &input) {
		return
	}
	result := strings.TrimSpace(input.Result)
	if (input.Action != "collect" && input.Action != "result") || (input.Action == "collect" && result != "") || (input.Action == "result" && (result == "" || len(result) > 2000)) {
		problem(w, 400, "Choose a valid action and enter a result of up to 2000 bytes.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), labResult)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	var status string
	err := tx.QueryRow(r.Context(), `SELECT status FROM lab_orders WHERE id=$1 FOR UPDATE`, id).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Lab order not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	if input.Action == "collect" && status == "ordered" {
		_, err = tx.Exec(r.Context(), `UPDATE lab_orders SET status='collected',collected_by=$2::text::uuid,collected_at=clock_timestamp() WHERE id=$1`, id, actor)
	} else if input.Action == "result" && status == "collected" {
		_, err = tx.Exec(r.Context(), `UPDATE lab_orders SET status='resulted',result=$2,resulted_by=$3::text::uuid,resulted_at=clock_timestamp() WHERE id=$1`, id, result, actor)
	} else {
		problem(w, 409, "This lab order cannot move to that state.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !commitWorkflow(w, r, tx, "lab."+input.Action, id) {
		return
	}
	respond(w, 200, map[string]string{"status": map[string]string{"collect": "collected", "result": "resulted"}[input.Action]})
}
