package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type itemApproval struct {
	ID        int64     `json:"id"`
	ItemID    int64     `json:"itemId"`
	CreatedAt time.Time `json:"createdAt"`
}

func scanItemApproval(row pgx.Row) (v itemApproval, err error) {
	err = row.Scan(&v.ID, &v.ItemID, &v.CreatedAt)
	return
}
func (a app) approveInventoryItem(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ItemID int64 `json:"itemId"`
	}
	if !decode(w, r, &in) {
		return
	}
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if in.ItemID <= 0 || instance == "" || !requestKey.MatchString(key) {
		problem(w, 400, "Provide an item and request key.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, inventoryWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanItemApproval(tx.QueryRow(ctx, `SELECT id,item_id,created_at FROM inventory_item_approvals WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key))
	if err == nil {
		if saved.ItemID != in.ItemID {
			problem(w, 409, "This approval key was already used.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	saved, err = scanItemApproval(tx.QueryRow(ctx, `INSERT INTO inventory_item_approvals(item_id,actor_staff_id,instance_id,request_key) SELECT id,$2::text::uuid,$3::text::uuid,$4 FROM inventory_items WHERE id=$1 AND instance_id=$3::text::uuid RETURNING id,item_id,created_at`, in.ItemID, actor, instance, key))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Item not found in this database.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !commitWorkflow(w, r, tx, "inventory.item.approve", saved.ID) {
		return
	}
	respond(w, 201, saved)
}

type inventoryInspection struct {
	ID          int64     `json:"id"`
	ReceiptID   int64     `json:"receiptId"`
	Accepted    int64     `json:"accepted"`
	Quarantined int64     `json:"quarantined"`
	Rejected    int64     `json:"rejected"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"createdAt"`
}

func scanInventoryInspection(row pgx.Row) (v inventoryInspection, err error) {
	err = row.Scan(&v.ID, &v.ReceiptID, &v.Accepted, &v.Quarantined, &v.Rejected, &v.Note, &v.CreatedAt)
	return
}
func (a app) inspectInventoryReceipt(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReceiptID   int64  `json:"receiptId"`
		Accepted    int64  `json:"accepted"`
		Quarantined int64  `json:"quarantined"`
		Rejected    int64  `json:"rejected"`
		Note        string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || in.ReceiptID <= 0 || in.Accepted < 0 || in.Accepted > 1000000000 || in.Quarantined < 0 || in.Quarantined > 1000000000 || in.Rejected < 0 || in.Rejected > 1000000000 || len(in.Note) < 1 || len(in.Note) > 500 {
		problem(w, 400, "Provide valid inspection quantities and note.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, inventoryWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	saved, err := scanInventoryInspection(tx.QueryRow(ctx, `SELECT id,receipt_id,accepted,quarantined,rejected,note,created_at FROM inventory_inspections WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key))
	if err == nil {
		if saved.ReceiptID != in.ReceiptID || saved.Accepted != in.Accepted || saved.Quarantined != in.Quarantined || saved.Rejected != in.Rejected || saved.Note != in.Note {
			problem(w, 409, "This inspection key was already used.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var quantity int64
	var eligible bool
	err = tx.QueryRow(ctx, `SELECT r.quantity, r.condition='intact' AND r.expiry >= (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date AND EXISTS (SELECT 1 FROM inventory_item_approvals a WHERE a.item_id=r.item_id AND a.instance_id=r.instance_id) FROM inventory_receipts r WHERE r.id=$1 AND r.instance_id=$2::text::uuid`, in.ReceiptID, instance).Scan(&quantity, &eligible)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Receipt not found in this database.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if in.Accepted+in.Quarantined+in.Rejected != quantity {
		problem(w, 400, "Inspection must account for the full receipt quantity.")
		return
	}
	if in.Accepted > 0 && !eligible {
		problem(w, 409, "Acceptance requires an approved item, intact receipt and unexpired lot.")
		return
	}
	saved, err = scanInventoryInspection(tx.QueryRow(ctx, `INSERT INTO inventory_inspections(receipt_id,accepted,quarantined,rejected,note,actor_staff_id,instance_id,request_key) VALUES($1,$2,$3,$4,$5,$6::text::uuid,$7::text::uuid,$8) RETURNING id,receipt_id,accepted,quarantined,rejected,note,created_at`, in.ReceiptID, in.Accepted, in.Quarantined, in.Rejected, in.Note, actor, instance, key))
	if err != nil {
		databaseError(w, err)
		return
	}
	if !commitWorkflow(w, r, tx, "inventory.receipt.inspect", saved.ID) {
		return
	}
	respond(w, 201, saved)
}
