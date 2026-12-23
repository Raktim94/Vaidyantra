package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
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
	principal := requestStaffPrincipal(r)
	actor, facility := principal.StaffID, principal.FacilityID
	saved, err := scanItemApproval(tx.QueryRow(ctx, `SELECT id,item_id,created_at FROM inventory_item_approvals WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3 AND facility_id=$4::text::uuid`, instance, actor, key, facility))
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
	saved, err = scanItemApproval(tx.QueryRow(ctx, `INSERT INTO inventory_item_approvals(item_id,actor_staff_id,instance_id,request_key,facility_id) SELECT id,$2::text::uuid,$3::text::uuid,$4,$5::text::uuid FROM inventory_items WHERE id=$1 AND instance_id=$3::text::uuid AND facility_id=$5::text::uuid RETURNING id,item_id,created_at`, in.ItemID, actor, instance, key, facility))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Item not found in this database.")
		return
	}
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "inventory_item_approvals_item_id_key" {
			problem(w, 409, "This item is already approved.")
			return
		}
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "inventory.item.approve", saved.ID) {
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
	principal := requestStaffPrincipal(r)
	actor, facility := principal.StaffID, principal.FacilityID
	saved, err := scanInventoryInspection(tx.QueryRow(ctx, `SELECT id,receipt_id,accepted,quarantined,rejected,note,created_at FROM inventory_inspections WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3 AND facility_id=$4::text::uuid`, instance, actor, key, facility))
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
	err = tx.QueryRow(ctx, `SELECT r.quantity, r.condition='intact' AND r.expiry >= (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date AND EXISTS (SELECT 1 FROM inventory_item_approvals a WHERE a.item_id=r.item_id AND a.instance_id=r.instance_id AND a.facility_id=r.facility_id) FROM inventory_receipts r WHERE r.id=$1 AND r.instance_id=$2::text::uuid AND r.facility_id=$3::text::uuid`, in.ReceiptID, instance, facility).Scan(&quantity, &eligible)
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
	saved, err = scanInventoryInspection(tx.QueryRow(ctx, `INSERT INTO inventory_inspections(receipt_id,accepted,quarantined,rejected,note,actor_staff_id,instance_id,request_key,facility_id) VALUES($1,$2,$3,$4,$5,$6::text::uuid,$7::text::uuid,$8,$9::text::uuid) RETURNING id,receipt_id,accepted,quarantined,rejected,note,created_at`, in.ReceiptID, in.Accepted, in.Quarantined, in.Rejected, in.Note, actor, instance, key, facility))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "inventory_inspections_receipt_id_key" {
			problem(w, 409, "This receipt has already been inspected.")
			return
		}
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "inventory.receipt.inspect", saved.ID) {
		return
	}
	respond(w, 201, saved)
}

// The worklist reports historical inspection outcomes, not a current stock balance.
type inventoryWorklistLine struct {
	ReceiptID   int64  `json:"receiptId"`
	ItemID      int64  `json:"itemId"`
	ItemName    string `json:"itemName"`
	BaseUnit    string `json:"baseUnit"`
	Approved    bool   `json:"approved"`
	Supplier    string `json:"supplier"`
	DeliveryRef string `json:"deliveryRef"`
	Lot         string `json:"lot"`
	Expiry      string `json:"expiry"`
	Quantity    int64  `json:"quantity"`
	Condition   string `json:"condition"`
	Accepted    *int64 `json:"accepted"`
	Quarantined *int64 `json:"quarantined"`
	Rejected    *int64 `json:"rejected"`
}

func (a app) listInventoryWorklist(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT r.id,r.item_id,CASE WHEN EXISTS(SELECT 1 FROM inventory_items o WHERE o.facility_id=i.facility_id AND o.instance_id=i.instance_id AND o.id<>i.id AND lower(o.name)=lower(i.name)) THEN concat(i.name,' ',i.strength,' (',i.form,')') ELSE i.name END,i.base_unit,EXISTS(SELECT 1 FROM inventory_item_approvals a WHERE a.item_id=i.id AND a.instance_id=r.instance_id AND a.facility_id=r.facility_id),r.supplier,r.delivery_ref,r.lot,r.expiry::text,r.quantity,r.condition,x.accepted,x.quarantined,x.rejected FROM inventory_receipts r JOIN demo_instance d ON d.id=r.instance_id JOIN inventory_items i ON i.id=r.item_id AND i.facility_id=r.facility_id LEFT JOIN inventory_inspections x ON x.receipt_id=r.id AND x.facility_id=r.facility_id WHERE r.facility_id=$1::text::uuid ORDER BY r.id DESC LIMIT 200`, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	lines, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inventoryWorklistLine])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]inventoryWorklistLine{}, lines...))
}
