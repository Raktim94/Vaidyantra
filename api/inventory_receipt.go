package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type inventoryReceipt struct {
	ID          int64     `json:"id"`
	ItemID      int64     `json:"itemId"`
	Supplier    string    `json:"supplier"`
	DeliveryRef string    `json:"deliveryRef"`
	Lot         string    `json:"lot"`
	Expiry      string    `json:"expiry"`
	Quantity    int64     `json:"quantity"`
	Condition   string    `json:"condition"`
	CreatedAt   time.Time `json:"createdAt"`
}

func scanInventoryReceipt(row pgx.Row) (v inventoryReceipt, err error) {
	err = row.Scan(&v.ID, &v.ItemID, &v.Supplier, &v.DeliveryRef, &v.Lot, &v.Expiry, &v.Quantity, &v.Condition, &v.CreatedAt)
	return
}

func (a app) createInventoryReceipt(w http.ResponseWriter, r *http.Request) {
	var in inventoryReceipt
	if !decode(w, r, &in) {
		return
	}
	in.Supplier = strings.TrimSpace(in.Supplier)
	in.DeliveryRef = strings.TrimSpace(in.DeliveryRef)
	in.Lot = strings.TrimSpace(in.Lot)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	date, dateErr := time.Parse("2006-01-02", in.Expiry)
	if instance == "" || !requestKey.MatchString(key) || in.ID != 0 || !in.CreatedAt.IsZero() || in.ItemID <= 0 || len(in.Supplier) < 1 || len(in.Supplier) > 120 || len(in.DeliveryRef) < 1 || len(in.DeliveryRef) > 120 || len(in.Lot) < 1 || len(in.Lot) > 120 || dateErr != nil || date.Year() < 1 || date.Format("2006-01-02") != in.Expiry || in.Quantity < 1 || in.Quantity > 1000000000 || (in.Condition != "intact" && in.Condition != "damaged" && in.Condition != "unknown") {
		problem(w, 400, "Provide valid receipt details and quantity in base units.")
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
	saved, err := scanInventoryReceipt(tx.QueryRow(ctx, `SELECT id,item_id,supplier,delivery_ref,lot,expiry::text,quantity,condition,created_at FROM inventory_receipts WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3 AND facility_id=$4::text::uuid`, instance, actor, key, facility))
	if err == nil {
		if saved.ItemID != in.ItemID || saved.Supplier != in.Supplier || saved.DeliveryRef != in.DeliveryRef || saved.Lot != in.Lot || saved.Expiry != in.Expiry || saved.Quantity != in.Quantity || saved.Condition != in.Condition {
			problem(w, 409, "This receipt key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	saved, err = scanInventoryReceipt(tx.QueryRow(ctx, `INSERT INTO inventory_receipts(item_id,supplier,delivery_ref,lot,expiry,quantity,condition,actor_staff_id,instance_id,request_key,facility_id) SELECT id,$2,$3,$4,$5::date,$6,$7,$8::text::uuid,$9::text::uuid,$10,$11::text::uuid FROM inventory_items WHERE id=$1 AND instance_id=$9::text::uuid AND facility_id=$11::text::uuid RETURNING id,item_id,supplier,delivery_ref,lot,expiry::text,quantity,condition,created_at`, in.ItemID, in.Supplier, in.DeliveryRef, in.Lot, in.Expiry, in.Quantity, in.Condition, actor, instance, key, facility))
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Item not found in this database.")
		return
	}
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			problem(w, 409, "This delivery line is already recorded.")
			return
		}
		databaseError(w, err)
		return
	}
	if _, err = tx.Exec(ctx, `INSERT INTO inventory_movements(receipt_id,quantity,bucket,facility_id) VALUES($1,$2,'inspection',$3::text::uuid)`, saved.ID, saved.Quantity, facility); err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "inventory.receipt.create", saved.ID) {
		return
	}
	respond(w, 201, saved)
}

func (a app) listInventoryReceipts(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT i.id,i.item_id,i.supplier,i.delivery_ref,i.lot,i.expiry::text,i.quantity,i.condition,i.created_at FROM inventory_receipts i JOIN demo_instance d ON d.id=i.instance_id WHERE i.facility_id=$1::text::uuid ORDER BY i.id DESC LIMIT 200`, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inventoryReceipt])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]inventoryReceipt{}, items...))
}
