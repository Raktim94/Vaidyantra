package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type discrepancyEvent struct {
	ID            int64     `json:"id"`
	DiscrepancyID int64     `json:"discrepancyId"`
	Action        string    `json:"action"`
	Note          string    `json:"note"`
	CreatedAt     time.Time `json:"createdAt"`
}

func scanDiscrepancyEvent(row pgx.Row) (v discrepancyEvent, err error) {
	err = row.Scan(&v.ID, &v.DiscrepancyID, &v.Action, &v.Note, &v.CreatedAt)
	return
}
func (a app) recordInventoryDiscrepancyEvent(w http.ResponseWriter, r *http.Request) {
	var in struct {
		DiscrepancyID int64  `json:"discrepancyId"`
		Action        string `json:"action"`
		Note          string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || in.DiscrepancyID <= 0 || (in.Action != "claim" && in.Action != "reclaim" && in.Action != "resolve") || len(in.Note) < 1 || len(in.Note) > 500 {
		problem(w, 400, "Provide a discrepancy, action and note.")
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
	saved, err := scanDiscrepancyEvent(tx.QueryRow(ctx, `SELECT id,discrepancy_id,action,note,created_at FROM inventory_discrepancy_events WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3 AND facility_id=$4::text::uuid`, instance, actor, key, facility))
	if err == nil {
		if saved.DiscrepancyID != in.DiscrepancyID || saved.Action != in.Action || saved.Note != in.Note {
			problem(w, 409, "This follow-up key was already used.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var exists bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_discrepancies d JOIN inventory_transfer_receipts t ON t.id=d.transfer_receipt_id WHERE d.id=$1 AND t.instance_id=$2::text::uuid AND d.facility_id=$3::text::uuid AND t.facility_id=d.facility_id)`, in.DiscrepancyID, instance, facility).Scan(&exists)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !exists {
		problem(w, 404, "Discrepancy not found in this database.")
		return
	}
	var owner *string
	var resolved bool
	err = tx.QueryRow(ctx, `SELECT (SELECT actor_staff_id::text FROM inventory_discrepancy_events WHERE discrepancy_id=$1 AND facility_id=$2::text::uuid AND action IN ('claim','reclaim') ORDER BY id DESC LIMIT 1), EXISTS(SELECT 1 FROM inventory_discrepancy_events WHERE discrepancy_id=$1 AND facility_id=$2::text::uuid AND action='resolve')`, in.DiscrepancyID, facility).Scan(&owner, &resolved)
	if err != nil {
		databaseError(w, err)
		return
	}
	if in.Action == "reclaim" && owner != nil && !resolved {
		// Hold the account row until commit so it cannot be re-enabled during recovery.
		var enabled bool
		err = tx.QueryRow(ctx, `SELECT enabled FROM staff_accounts WHERE id=$1::text::uuid FOR SHARE`, *owner).Scan(&enabled)
		if err != nil {
			databaseError(w, err)
			return
		}
		if enabled {
			problem(w, 409, "The current owner is still active.")
			return
		}
	}
	if resolved || (in.Action == "claim" && owner != nil) || (in.Action == "reclaim" && owner == nil) || (in.Action == "resolve" && (owner == nil || *owner != actor)) {
		problem(w, 409, "Discrepancy is already claimed or resolved, or belongs to another staff member.")
		return
	}
	saved, err = scanDiscrepancyEvent(tx.QueryRow(ctx, `INSERT INTO inventory_discrepancy_events(discrepancy_id,action,note,actor_staff_id,instance_id,request_key,facility_id) VALUES($1,$2,$3,$4::text::uuid,$5::text::uuid,$6,$7::text::uuid) RETURNING id,discrepancy_id,action,note,created_at`, in.DiscrepancyID, in.Action, in.Note, actor, instance, key, facility))
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "inventory.discrepancy."+in.Action, saved.ID) {
		return
	}
	respond(w, 201, saved)
}

type discrepancyLine struct {
	ID             int64   `json:"id"`
	DispatchID     int64   `json:"dispatchId"`
	ItemName       string  `json:"itemName"`
	Lot            string  `json:"lot"`
	Destination    string  `json:"destination"`
	Missing        int64   `json:"missing"`
	BaseUnit       string  `json:"baseUnit"`
	Owner          *string `json:"owner"`
	OwnerEnabled   *bool   `json:"ownerEnabled"`
	ClaimNote      *string `json:"claimNote"`
	ResolutionNote *string `json:"resolutionNote"`
}

func (a app) listInventoryDiscrepancies(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT d.id,t.dispatch_id,CASE WHEN EXISTS(SELECT 1 FROM inventory_items o WHERE o.facility_id=i.facility_id AND o.instance_id=i.instance_id AND o.id<>i.id AND lower(o.name)=lower(i.name)) THEN concat(i.name,' ',i.strength,' (',i.form,')') ELSE i.name END,r.lot,x.destination,d.missing_quantity,i.base_unit,c.actor_staff_id::text,owner.enabled,c.note,z.note FROM inventory_discrepancies d JOIN inventory_transfer_receipts t ON t.id=d.transfer_receipt_id JOIN demo_instance di ON di.id=t.instance_id JOIN inventory_dispatches x ON x.id=t.dispatch_id JOIN inventory_receipts r ON r.id=x.receipt_id JOIN inventory_items i ON i.id=r.item_id LEFT JOIN LATERAL (SELECT actor_staff_id,note FROM inventory_discrepancy_events WHERE discrepancy_id=d.id AND facility_id=d.facility_id AND action IN ('claim','reclaim') ORDER BY id DESC LIMIT 1) c ON true LEFT JOIN staff_accounts owner ON owner.id=c.actor_staff_id LEFT JOIN inventory_discrepancy_events z ON z.discrepancy_id=d.id AND z.action='resolve' WHERE d.facility_id=$1::text::uuid ORDER BY d.id DESC`, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	lines, err := pgx.CollectRows(rows, pgx.RowToStructByPos[discrepancyLine])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]discrepancyLine{}, lines...))
}
