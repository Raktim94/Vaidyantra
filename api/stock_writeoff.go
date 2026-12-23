package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

type writeoffDetails struct {
	ReceiptID int64  `json:"receiptId"`
	Quantity  int64  `json:"quantity"`
	Reason    string `json:"reason"`
	Note      string `json:"note"`
}

func (a app) pendingWriteoffs(w http.ResponseWriter, r *http.Request) {
	type pending struct {
		ID         int64  `json:"id"`
		ItemName   string `json:"itemName"`
		Lot        string `json:"lot"`
		BaseUnit   string `json:"baseUnit"`
		Quantity   int64  `json:"quantity"`
		Reason     string `json:"reason"`
		Note       string `json:"note"`
		CanApprove bool   `json:"canApprove"`
	}
	p := requestStaffPrincipal(r)
	rows, err := a.db.Query(r.Context(), `SELECT q.id,CASE WHEN EXISTS(SELECT 1 FROM inventory_items o WHERE o.facility_id=i.facility_id AND o.instance_id=i.instance_id AND o.id<>i.id AND lower(o.name)=lower(i.name)) THEN concat(i.name,' ',i.strength,' (',i.form,')') ELSE i.name END,r.lot,i.base_unit,q.quantity,q.reason,q.note,q.requested_by<>$2::text::uuid
 FROM stock_writeoff_requests q JOIN demo_instance d ON d.id=q.instance_id
 JOIN inventory_receipts r ON r.id=q.receipt_id JOIN inventory_items i ON i.id=r.item_id
 WHERE q.facility_id=$1::text::uuid AND NOT EXISTS (SELECT 1 FROM stock_writeoffs WHERE request_id=q.id)
 ORDER BY q.id`, p.FacilityID, p.StaffID)
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[pending])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]pending{}, items...))
}

// Both stages run under the facility lock. A request does not reserve stock.
func checkWriteoffBalance(w http.ResponseWriter, r *http.Request, tx pgx.Tx, in writeoffDetails) bool {
	var available int64
	err := tx.QueryRow(r.Context(), `SELECT central FROM inventory_batch_balances
 WHERE receipt_id=$1 AND facility_id=$2::text::uuid AND instance_id=$3::text::uuid`,
		in.ReceiptID, requestStaffPrincipal(r).FacilityID, r.Header.Get("Demo-Instance")).Scan(&available)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Receipt not found in this database.")
	} else if err != nil {
		databaseError(w, err)
	} else if in.Quantity > available {
		problem(w, 409, "Insufficient accepted stock in central stores.")
	} else {
		return true
	}
	return false
}

func (a app) requestWriteoff(w http.ResponseWriter, r *http.Request) {
	var in writeoffDetails
	if !decode(w, r, &in) {
		return
	}
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	in.Note = strings.TrimSpace(in.Note)
	switch in.Reason {
	case "expired", "damaged", "recalled", "cold_chain", "other":
	default:
		problem(w, 400, "Choose a write-off reason.")
		return
	}
	if instance == "" || !requestKey.MatchString(key) || in.ReceiptID <= 0 || in.Quantity <= 0 || utf8.RuneCountInString(in.Note) > 300 {
		problem(w, 400, "Provide a batch, positive quantity and a note of at most 300 characters.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, stockWriteoff)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	p := requestStaffPrincipal(r)
	var id int64
	var actor string
	var saved writeoffDetails
	err := tx.QueryRow(ctx, `SELECT id,receipt_id,quantity,reason,note,requested_by::text FROM stock_writeoff_requests
 WHERE facility_id=$1::text::uuid AND instance_id=$2::text::uuid AND request_key=$3`, p.FacilityID, instance, key).
		Scan(&id, &saved.ReceiptID, &saved.Quantity, &saved.Reason, &saved.Note, &actor)
	if err == nil {
		if saved != in || actor != p.StaffID {
			problem(w, 409, "This write-off key was already used.")
			return
		}
		respond(w, 200, map[string]int64{"id": id})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if !checkWriteoffBalance(w, r, tx, in) {
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO stock_writeoff_requests(receipt_id,quantity,reason,note,requested_by,facility_id,instance_id,request_key)
 VALUES($1,$2,$3,$4,$5::text::uuid,$6::text::uuid,$7::text::uuid,$8) RETURNING id`,
		in.ReceiptID, in.Quantity, in.Reason, in.Note, p.StaffID, p.FacilityID, instance, key).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "inventory.writeoff.request", id) {
		respond(w, 201, map[string]int64{"id": id})
	}
}

func (a app) approveWriteoff(w http.ResponseWriter, r *http.Request) {
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	requestID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || requestID <= 0 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Provide a write-off request and key.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, stockWriteoff)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	p := requestStaffPrincipal(r)
	var id int64
	var replay bool
	err = tx.QueryRow(ctx, `SELECT id,request_id=$1 AND request_key=$2 AND approved_by=$3::text::uuid
 FROM stock_writeoffs WHERE facility_id=$4::text::uuid AND instance_id=$5::text::uuid AND (request_id=$1 OR request_key=$2)`,
		requestID, key, p.StaffID, p.FacilityID, instance).Scan(&id, &replay)
	if err == nil {
		if !replay {
			problem(w, 409, "Request already approved or key already used.")
			return
		}
		respond(w, 200, map[string]int64{"id": id})
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var in writeoffDetails
	var requester string
	err = tx.QueryRow(ctx, `SELECT receipt_id,quantity,requested_by::text FROM stock_writeoff_requests
 WHERE id=$1 AND facility_id=$2::text::uuid AND instance_id=$3::text::uuid`, requestID, p.FacilityID, instance).
		Scan(&in.ReceiptID, &in.Quantity, &requester)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Write-off request not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if requester == p.StaffID {
		problem(w, 409, "Another staff member must approve this write-off.")
		return
	}
	if !checkWriteoffBalance(w, r, tx, in) {
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO stock_writeoffs(request_id,receipt_id,quantity,reason,note,requested_by,facility_id,instance_id,approved_by,request_key)
 SELECT id,receipt_id,quantity,reason,note,requested_by,facility_id,instance_id,$2::text::uuid,$3 FROM stock_writeoff_requests WHERE id=$1 RETURNING id`,
		requestID, p.StaffID, key).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "inventory.writeoff.approve", id) {
		respond(w, 201, map[string]int64{"id": id})
	}
}
