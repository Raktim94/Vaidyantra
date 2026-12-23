package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type inventoryDispatch struct {
	ID          int64     `json:"id"`
	ReceiptID   int64     `json:"receiptId"`
	Destination string    `json:"destination"`
	Quantity    int64     `json:"quantity"`
	CreatedAt   time.Time `json:"createdAt"`
}

func scanInventoryDispatch(row pgx.Row) (v inventoryDispatch, err error) {
	err = row.Scan(&v.ID, &v.ReceiptID, &v.Destination, &v.Quantity, &v.CreatedAt)
	return
}
func (a app) dispatchInventory(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReceiptID   int64  `json:"receiptId"`
		Destination string `json:"destination"`
		Quantity    int64  `json:"quantity"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Destination = strings.TrimSpace(in.Destination)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || in.ReceiptID <= 0 || len(in.Destination) < 1 || len(in.Destination) > 120 || in.Quantity < 1 || in.Quantity > 1000000000 {
		problem(w, 400, "Provide a receipt, destination, and positive base-unit quantity.")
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
	saved, err := scanInventoryDispatch(tx.QueryRow(ctx, `SELECT id,receipt_id,destination,quantity,created_at FROM inventory_dispatches WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3 AND facility_id=$4::text::uuid`, instance, actor, key, facility))
	if err == nil {
		if saved.ReceiptID != in.ReceiptID || saved.Destination != in.Destination || saved.Quantity != in.Quantity {
			problem(w, 409, "This dispatch key was already used.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var available int64
	var eligible bool
	err = tx.QueryRow(ctx, `SELECT COALESCE(i.accepted,0)-COALESCE((SELECT sum(d.quantity) FROM inventory_dispatches d WHERE d.receipt_id=r.id AND d.facility_id=r.facility_id),0),r.expiry >= (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date AND COALESCE((SELECT q.kind='released' FROM batch_quarantine_events q WHERE q.receipt_id=r.id AND q.facility_id=r.facility_id ORDER BY q.id DESC LIMIT 1),true) FROM inventory_receipts r LEFT JOIN inventory_inspections i ON i.receipt_id=r.id AND i.facility_id=r.facility_id WHERE r.id=$1 AND r.instance_id=$2::text::uuid AND r.facility_id=$3::text::uuid`, in.ReceiptID, instance, facility).Scan(&available, &eligible)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Receipt not found in this database.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if !eligible || available < in.Quantity {
		problem(w, 409, "Insufficient unexpired accepted stock in central stores.")
		return
	}
	saved, err = scanInventoryDispatch(tx.QueryRow(ctx, `INSERT INTO inventory_dispatches(receipt_id,destination,quantity,actor_staff_id,instance_id,request_key,facility_id) VALUES($1,$2,$3,$4::text::uuid,$5::text::uuid,$6,$7::text::uuid) RETURNING id,receipt_id,destination,quantity,created_at`, in.ReceiptID, in.Destination, in.Quantity, actor, instance, key, facility))
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "inventory.transfer.dispatch", saved.ID) {
		return
	}
	respond(w, 201, saved)
}

type inventoryTransferReceipt struct {
	ID         int64     `json:"id"`
	DispatchID int64     `json:"dispatchId"`
	Quantity   int64     `json:"quantity"`
	Missing    int64     `json:"missing"`
	CreatedAt  time.Time `json:"createdAt"`
}

func scanTransferReceipt(row pgx.Row) (v inventoryTransferReceipt, err error) {
	err = row.Scan(&v.ID, &v.DispatchID, &v.Quantity, &v.Missing, &v.CreatedAt)
	return
}
func (a app) receiveInventoryTransfer(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DispatchID int64 `json:"dispatchId"`
		Quantity   int64 `json:"quantity"`
	}
	if !decode(w, r, &in) {
		return
	}
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || in.DispatchID <= 0 || in.Quantity < 0 || in.Quantity > 1000000000 {
		problem(w, 400, "Provide a dispatch and received base-unit quantity.")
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
	saved, err := scanTransferReceipt(tx.QueryRow(ctx, `SELECT x.id,x.dispatch_id,x.quantity,d.quantity-x.quantity,x.created_at FROM inventory_transfer_receipts x JOIN inventory_dispatches d ON d.id=x.dispatch_id WHERE x.instance_id=$1::text::uuid AND x.actor_staff_id=$2::text::uuid AND x.request_key=$3 AND x.facility_id=$4::text::uuid`, instance, actor, key, facility))
	if err == nil {
		if saved.DispatchID != in.DispatchID || saved.Quantity != in.Quantity {
			problem(w, 409, "This transfer receipt key was already used.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var sent int64
	err = tx.QueryRow(ctx, `SELECT quantity FROM inventory_dispatches WHERE id=$1 AND instance_id=$2::text::uuid AND facility_id=$3::text::uuid`, in.DispatchID, instance, facility).Scan(&sent)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Dispatch not found in this database.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if in.Quantity > sent {
		problem(w, 400, "Received quantity cannot exceed dispatch.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO inventory_transfer_receipts(dispatch_id,quantity,actor_staff_id,instance_id,request_key,facility_id) VALUES($1,$2,$3::text::uuid,$4::text::uuid,$5,$6::text::uuid) RETURNING id,dispatch_id,quantity,created_at`, in.DispatchID, in.Quantity, actor, instance, key, facility).Scan(&saved.ID, &saved.DispatchID, &saved.Quantity, &saved.CreatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "inventory_transfer_receipts_dispatch_id_key" {
			problem(w, 409, "This transfer has already been received.")
			return
		}
		databaseError(w, err)
		return
	}
	saved.Missing = sent - in.Quantity
	if saved.Missing > 0 {
		if _, err = tx.Exec(ctx, `INSERT INTO inventory_discrepancies(transfer_receipt_id,missing_quantity,facility_id) VALUES($1,$2,$3::text::uuid)`, saved.ID, saved.Missing, facility); err != nil {
			databaseError(w, err)
			return
		}
	}
	if !a.commitWorkflow(w, r, tx, "inventory.transfer.receive", saved.ID) {
		return
	}
	respond(w, 201, saved)
}

type inventoryStockLine struct {
	ReceiptID int64  `json:"receiptId"`
	ItemName  string `json:"itemName"`
	BaseUnit  string `json:"baseUnit"`
	Lot       string `json:"lot"`
	Expiry    string `json:"expiry"`
	Location  string `json:"location"`
	Quantity  int64  `json:"quantity"`
	Expired   bool   `json:"expired"`
}

func (a app) listInventoryStock(w http.ResponseWriter, r *http.Request) {
	afterID := int64(0)
	afterLocation := r.URL.Query().Get("afterLocation")
	if raw := r.URL.Query().Get("afterReceiptId"); raw != "" {
		var err error
		afterID, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || afterID <= 0 || afterLocation == "" || len(afterLocation) > 126 {
			problem(w, 400, "Invalid stock cursor.")
			return
		}
	} else if afterLocation != "" {
		problem(w, 400, "Invalid stock cursor.")
		return
	}
	rows, err := a.db.Query(r.Context(), `WITH balances AS (
 SELECT r.id receipt_id,'central'::text location,i.accepted-COALESCE((SELECT sum(d.quantity) FROM inventory_dispatches d WHERE d.receipt_id=r.id),0) quantity FROM inventory_receipts r JOIN inventory_inspections i ON i.receipt_id=r.id
 UNION ALL SELECT d.receipt_id,'in transit',sum(d.quantity) FROM inventory_dispatches d LEFT JOIN inventory_transfer_receipts t ON t.dispatch_id=d.id WHERE t.id IS NULL GROUP BY d.receipt_id
 UNION ALL SELECT d.receipt_id,'ward: '||d.destination,sum(t.quantity) FROM inventory_dispatches d JOIN inventory_transfer_receipts t ON t.dispatch_id=d.id GROUP BY d.receipt_id,d.destination
 ) SELECT r.id,i.name,i.base_unit,r.lot,r.expiry::text,b.location,b.quantity,r.expiry < (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date FROM balances b JOIN inventory_receipts r ON r.id=b.receipt_id JOIN demo_instance x ON x.id=r.instance_id JOIN inventory_items i ON i.id=r.item_id WHERE b.quantity>0 AND r.facility_id=$3::text::uuid AND (r.id,b.location)>($1,$2) ORDER BY r.id,b.location LIMIT 501`, afterID, afterLocation, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	lines, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inventoryStockLine])
	if err != nil {
		databaseError(w, err)
		return
	}
	hasMore := len(lines) > 500
	if hasMore {
		lines = lines[:500]
	}
	respond(w, 200, struct {
		Lines   []inventoryStockLine `json:"lines"`
		HasMore bool                 `json:"hasMore"`
	}{append([]inventoryStockLine{}, lines...), hasMore})
}

type inventoryTransferLine struct {
	DispatchID  int64  `json:"dispatchId"`
	ReceiptID   int64  `json:"receiptId"`
	ItemName    string `json:"itemName"`
	BaseUnit    string `json:"baseUnit"`
	Lot         string `json:"lot"`
	Destination string `json:"destination"`
	Dispatched  int64  `json:"dispatched"`
	Received    *int64 `json:"received"`
	Missing     *int64 `json:"missing"`
}

func (a app) listInventoryTransfers(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT d.id,d.receipt_id,i.name,i.base_unit,r.lot,d.destination,d.quantity,t.quantity,CASE WHEN t.id IS NULL THEN NULL ELSE d.quantity-t.quantity END FROM inventory_dispatches d JOIN demo_instance x ON x.id=d.instance_id JOIN inventory_receipts r ON r.id=d.receipt_id JOIN inventory_items i ON i.id=r.item_id LEFT JOIN inventory_transfer_receipts t ON t.dispatch_id=d.id AND t.facility_id=d.facility_id WHERE d.facility_id=$1::text::uuid ORDER BY d.id DESC LIMIT 200`, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	lines, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inventoryTransferLine])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]inventoryTransferLine{}, lines...))
}
