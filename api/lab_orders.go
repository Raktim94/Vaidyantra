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
	ID                    int64      `json:"id"`
	AppointmentID         int64      `json:"appointmentId"`
	Patient               string     `json:"patient"`
	LinkedPatient         *string    `json:"linkedPatient"`
	TestCode              string     `json:"testCode"`
	DepartmentID          *int64     `json:"departmentId"`
	Department            *string    `json:"department"`
	Status                string     `json:"status"`
	Result                *string    `json:"result"`
	OrderedBy             string     `json:"orderedBy"`
	OrderedAt             time.Time  `json:"orderedAt"`
	CollectedBy           *string    `json:"collectedBy"`
	CollectedAt           *time.Time `json:"collectedAt"`
	ResultedBy            *string    `json:"resultedBy"`
	ResultedAt            *time.Time `json:"resultedAt"`
	RejectionID           *int64     `json:"rejectionId"`
	RejectionReason       *string    `json:"rejectionReason"`
	RejectionNote         *string    `json:"rejectionNote"`
	RejectionOwner        *string    `json:"rejectionOwner"`
	RejectionOwnerName    *string    `json:"rejectionOwnerName"`
	RejectionOwnerEnabled *bool      `json:"rejectionOwnerEnabled"`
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

// Only active laboratory departments can receive new orders.
func (a app) labDepartments(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT id,name FROM facility_departments WHERE active AND kind='laboratory' ORDER BY lower(name),id`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	type department struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	}
	departments := []department{}
	for rows.Next() {
		var item department
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			databaseError(w, err)
			return
		}
		departments = append(departments, item)
	}
	if rows.Err() != nil {
		databaseError(w, rows.Err())
		return
	}
	respond(w, 200, departments)
}

func labTechnicianScope(r *http.Request) string {
	principal := requestStaffPrincipal(r)
	if principal.Role == "lab_technician" {
		return principal.AssignmentID
	}
	return ""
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
	var offset int64
	if raw := r.URL.Query().Get("offset"); raw != "" {
		value, err := strconv.ParseInt(raw, 10, 32)
		if err != nil || value < 0 || value > 1000000 {
			problem(w, 400, "Select a valid lab order page.")
			return
		}
		offset = value
	}
	status := r.URL.Query().Get("status")
	if status != "" && status != "ordered" && status != "collected" && status != "resulted" && status != "recollection" {
		problem(w, 400, "Select a valid lab order status.")
		return
	}
	patientQuery := strings.TrimSpace(r.URL.Query().Get("patient"))
	if len(patientQuery) > 100 {
		problem(w, 400, "Patient search must be at most 100 bytes.")
		return
	}
	rows, err := a.db.Query(r.Context(), `SELECT o.id,o.appointment_id,p.alias,target.alias,o.test_code,o.lab_department_id,ld.name,o.status,o.result,o.ordered_by::text,o.ordered_at,o.collected_by::text,o.collected_at,o.resulted_by::text,o.resulted_at,rej.id,rej.reason,rej.note,rej.owner_staff_id::text,owner.display_name,owner.enabled FROM lab_orders o JOIN appointments a ON a.id=o.appointment_id JOIN patients p ON p.id=a.patient_id LEFT JOIN patient_reconciliations link ON link.temporary_patient_id=p.id AND link.instance_id=(SELECT id FROM demo_instance LIMIT 1) LEFT JOIN patients target ON target.id=link.target_patient_id LEFT JOIN facility_departments ld ON ld.id=o.lab_department_id LEFT JOIN LATERAL (SELECT r.id,r.reason,r.note,COALESCE((SELECT t.actor_staff_id FROM lab_recollection_takeovers t WHERE t.rejection_id=r.id ORDER BY t.id DESC LIMIT 1),r.owner_staff_id) AS owner_staff_id FROM lab_sample_rejections r WHERE r.order_id=o.id AND NOT EXISTS (SELECT 1 FROM lab_recollection_resolutions z WHERE z.rejection_id=r.id) ORDER BY r.id DESC LIMIT 1) rej ON true LEFT JOIN staff_accounts owner ON owner.id=rej.owner_staff_id WHERE ($1::bigint=0 OR o.appointment_id=$1) AND ($2::text = '' OR EXISTS (SELECT 1 FROM staff_grants g WHERE g.id::text=$2 AND g.active AND g.department_id IS NOT DISTINCT FROM a.department_id)) AND ($3::text = '' OR EXISTS (SELECT 1 FROM staff_grants g WHERE g.id::text=$3 AND g.active AND g.department_id IS NOT DISTINCT FROM o.lab_department_id)) AND ($5::text = '' OR o.status=$5 OR ($5='recollection' AND rej.id IS NOT NULL)) AND ($6::text = '' OR strpos(lower(p.alias),lower($6)) > 0 OR strpos(lower(target.alias),lower($6)) > 0) ORDER BY o.ordered_at DESC,o.id DESC LIMIT 200 OFFSET $4`, visitID, doctorScope(r), labTechnicianScope(r), offset, status, patientQuery)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	orders := []labOrderRecord{}
	for rows.Next() {
		var order labOrderRecord
		if err := rows.Scan(&order.ID, &order.AppointmentID, &order.Patient, &order.LinkedPatient, &order.TestCode, &order.DepartmentID, &order.Department, &order.Status, &order.Result, &order.OrderedBy, &order.OrderedAt, &order.CollectedBy, &order.CollectedAt, &order.ResultedBy, &order.ResultedAt, &order.RejectionID, &order.RejectionReason, &order.RejectionNote, &order.RejectionOwner, &order.RejectionOwnerName, &order.RejectionOwnerEnabled); err != nil {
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
		TestCode     string `json:"testCode"`
		DepartmentID *int64 `json:"departmentId"`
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
	if input.DepartmentID != nil {
		var usable bool
		err := tx.QueryRow(r.Context(), `SELECT active AND kind='laboratory' FROM facility_departments WHERE id=$1 FOR SHARE`, *input.DepartmentID).Scan(&usable)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !usable) {
			problem(w, 400, "Choose an active laboratory department.")
			return
		}
		if err != nil {
			databaseError(w, err)
			return
		}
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
	err = tx.QueryRow(r.Context(), `INSERT INTO lab_orders(appointment_id,test_code,ordered_by,lab_department_id) VALUES($1,$2,$3::text::uuid,$4) RETURNING id,status`, id, input.TestCode, requestStaffPrincipal(r).StaffID, input.DepartmentID).Scan(&result.ID, &result.Status)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "lab.order", result.ID) {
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
		Critical     bool   `json:"critical"`
		Action       string `json:"action"`
		Result       string `json:"result"`
		PatientAlias string `json:"patientAlias"`
	}
	if !decode(w, r, &input) {
		return
	}
	result := strings.TrimSpace(input.Result)
	alias := strings.TrimSpace(input.PatientAlias)
	if (input.Action != "collect" && input.Action != "result") || (input.Action == "collect" && (input.Critical || result != "" || alias == "" || len(alias) > 100)) || (input.Action == "result" && (result == "" || len(result) > 2000 || alias != "")) {
		problem(w, 400, "For collection enter the sample patient alias; for a result enter up to 2000 bytes.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, r.Header.Get("Demo-Instance"), labResult)
	if !ok {
		return
	}
	defer tx.Rollback(r.Context())
	var status, patientAlias string
	var allowed bool
	err := tx.QueryRow(r.Context(), `SELECT o.status,o.lab_department_id IS NOT DISTINCT FROM g.department_id,p.alias FROM lab_orders o JOIN appointments a ON a.id=o.appointment_id JOIN patients p ON p.id=a.patient_id JOIN staff_grants g ON g.id=$2::text::uuid AND g.active AND g.facility_id=$3::text::uuid WHERE o.id=$1 FOR UPDATE OF o FOR SHARE OF p`, id, requestStaffPrincipal(r).AssignmentID, requestStaffPrincipal(r).FacilityID).Scan(&status, &allowed, &patientAlias)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Lab order not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !allowed {
		problem(w, http.StatusForbidden, "This order belongs to another laboratory department.")
		return
	}
	if input.Action == "collect" {
		var open bool
		if err := tx.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM lab_sample_rejections r WHERE r.order_id=$1 AND NOT EXISTS (SELECT 1 FROM lab_recollection_resolutions z WHERE z.rejection_id=r.id))`, id).Scan(&open); err != nil {
			databaseError(w, err)
			return
		}
		if open {
			problem(w, 409, "Review the rejected sample before collecting again.")
			return
		}
	}
	if input.Action == "collect" && alias != patientAlias {
		problem(w, 409, "The sample alias does not match this order. Collection was not recorded.")
		return
	}
	actor := requestStaffPrincipal(r).StaffID
	if input.Action == "collect" && status == "ordered" {
		_, err = tx.Exec(r.Context(), `UPDATE lab_orders SET status='collected',collected_by=$2::text::uuid,collected_at=clock_timestamp() WHERE id=$1`, id, actor)
	} else if input.Action == "result" && status == "collected" {
		_, err = tx.Exec(r.Context(), `UPDATE lab_orders SET status='resulted',result=$2,resulted_by=$3::text::uuid,resulted_at=clock_timestamp() WHERE id=$1`, id, result, actor)
		if err == nil && input.Critical {
			_, err = tx.Exec(r.Context(), `INSERT INTO critical_result_acks(lab_order_id,recorded_by) VALUES($1,$2::uuid)`, id, actor)
		}
	} else {
		problem(w, 409, "This lab order cannot move to that state.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "lab."+input.Action, id) {
		return
	}
	respond(w, 200, map[string]string{"status": map[string]string{"collect": "collected", "result": "resulted"}[input.Action]})
}
