package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

type expiringInventory struct {
	ReceiptID   int64  `json:"receiptId"`
	ItemName    string `json:"itemName"`
	BaseUnit    string `json:"baseUnit"`
	Lot         string `json:"lot"`
	Expiry      string `json:"expiry"`
	Quantity    int64  `json:"quantity"`
	Quarantined bool   `json:"quarantined"`
}

// listExpiringInventory counts physical units across central stores, transfers,
// and wards, excluding rejected and recorded missing units. It is not a usable balance.
func (a app) listExpiringInventory(w http.ResponseWriter, r *http.Request) {
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		var err error
		days, err = strconv.Atoi(raw)
		if err != nil || days < 0 || days > 3650 {
			problem(w, 400, "Days must be between 0 and 3650.")
			return
		}
	}
	rows, err := a.db.Query(r.Context(), `SELECT r.id,i.name,i.base_unit,r.lot,r.expiry::text,
 r.quantity-COALESCE(x.rejected,0)-COALESCE((SELECT sum(d.quantity-t.quantity) FROM inventory_dispatches d JOIN inventory_transfer_receipts t ON t.dispatch_id=d.id AND t.facility_id=d.facility_id WHERE d.receipt_id=r.id AND d.facility_id=r.facility_id),0) AS quantity, COALESCE((SELECT q.kind <> 'released' FROM batch_quarantine_events q WHERE q.receipt_id=r.id AND q.facility_id=r.facility_id ORDER BY q.id DESC LIMIT 1),false)
 FROM inventory_receipts r JOIN demo_instance di ON di.id=r.instance_id
 JOIN inventory_items i ON i.id=r.item_id AND i.facility_id=r.facility_id
 LEFT JOIN inventory_inspections x ON x.receipt_id=r.id AND x.facility_id=r.facility_id
 WHERE r.facility_id=$1::text::uuid AND r.expiry BETWEEN (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date AND (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date+$2::integer
 AND r.quantity-COALESCE(x.rejected,0)-COALESCE((SELECT sum(d.quantity-t.quantity) FROM inventory_dispatches d JOIN inventory_transfer_receipts t ON t.dispatch_id=d.id AND t.facility_id=d.facility_id WHERE d.receipt_id=r.id AND d.facility_id=r.facility_id),0)>0
 ORDER BY r.expiry,r.id LIMIT 200`, requestStaffPrincipal(r).FacilityID, days)
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[expiringInventory])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]expiringInventory{}, items...))
}

// recordBatchQuarantine serializes state changes with stock dispatches.
func (a app) recordBatchQuarantine(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ReceiptID int64  `json:"receiptId"`
		Kind      string `json:"kind"`
		Note      string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || in.ReceiptID <= 0 || (in.Kind != "recall" && in.Kind != "cold_chain_exception" && in.Kind != "released") || len(in.Note) < 1 || len(in.Note) > 300 {
		problem(w, 400, "Provide a batch, event and note of at most 300 bytes.")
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
	var id, receiptID int64
	var kind, note, savedActor, savedInstance, savedFacility string
	err := tx.QueryRow(ctx, `SELECT id,receipt_id,kind,note,actor_staff_id::text,instance_id::text,facility_id::text FROM batch_quarantine_events WHERE request_key=$1`, key).Scan(&id, &receiptID, &kind, &note, &savedActor, &savedInstance, &savedFacility)
	if err == nil {
		if receiptID != in.ReceiptID || kind != in.Kind || note != in.Note || savedActor != actor || savedInstance != instance || savedFacility != facility {
			problem(w, 409, "This quarantine key was already used.")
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
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_receipts WHERE id=$1 AND instance_id=$2::text::uuid AND facility_id=$3::text::uuid)`, in.ReceiptID, instance, facility).Scan(&exists); err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 404, "Receipt not found in this database.")
		return
	}
	var lastKind, lastActor string
	err = tx.QueryRow(ctx, `SELECT kind,actor_staff_id::text FROM batch_quarantine_events WHERE receipt_id=$1 AND facility_id=$2::text::uuid ORDER BY id DESC LIMIT 1`, in.ReceiptID, facility).Scan(&lastKind, &lastActor)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	if in.Kind == "released" {
		if lastKind == "" || lastKind == "released" || lastActor == actor {
			problem(w, 409, "Release requires another staff member to review an active quarantine.")
			return
		}
	} else if lastKind != "" && lastKind != "released" {
		problem(w, 409, "This batch is already quarantined.")
		return
	}
	err = tx.QueryRow(ctx, `INSERT INTO batch_quarantine_events(receipt_id,facility_id,instance_id,actor_staff_id,kind,note,request_key) VALUES($1,$2::text::uuid,$3::text::uuid,$4::text::uuid,$5,$6,$7) RETURNING id`, in.ReceiptID, facility, instance, actor, in.Kind, in.Note, key).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "inventory.quarantine."+in.Kind, id) {
		return
	}
	respond(w, 201, map[string]int64{"id": id})
}
