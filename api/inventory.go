package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type inventoryItem struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Form      string    `json:"form"`
	Strength  string    `json:"strength"`
	BaseUnit  string    `json:"baseUnit"`
	CreatedAt time.Time `json:"createdAt"`
}

func scanInventoryItem(row pgx.Row) (item inventoryItem, err error) {
	err = row.Scan(&item.ID, &item.Name, &item.Form, &item.Strength, &item.BaseUnit, &item.CreatedAt)
	return
}

func (a app) createInventoryItem(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name, Form, Strength, BaseUnit string }
	if !decode(w, r, &in) {
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Form = strings.TrimSpace(in.Form)
	in.Strength = strings.TrimSpace(in.Strength)
	in.BaseUnit = strings.TrimSpace(in.BaseUnit)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || len(in.Name) < 1 || len(in.Name) > 160 || len(in.Form) < 1 || len(in.Form) > 80 || len(in.Strength) < 1 || len(in.Strength) > 80 || len(in.BaseUnit) < 1 || len(in.BaseUnit) > 40 {
		problem(w, 400, "Provide the current database, request key and item details within the length limits.")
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
	saved, err := scanInventoryItem(tx.QueryRow(ctx, `SELECT id,name,form,strength,base_unit,created_at FROM inventory_items WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3 AND facility_id=$4::text::uuid`, instance, actor, key, facility))
	if err == nil {
		if saved.Name != in.Name || saved.Form != in.Form || saved.Strength != in.Strength || saved.BaseUnit != in.BaseUnit {
			problem(w, 409, "This item key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var listed bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM inventory_items WHERE facility_id=$1::text::uuid AND instance_id=$2::text::uuid AND lower(name)=lower($3) AND lower(form)=lower($4) AND lower(strength)=lower($5) AND lower(base_unit)=lower($6))`, facility, instance, in.Name, in.Form, in.Strength, in.BaseUnit).Scan(&listed); err != nil {
		databaseError(w, err)
		return
	}
	if listed {
		problem(w, 409, "This item is already in the catalogue.")
		return
	}
	saved, err = scanInventoryItem(tx.QueryRow(ctx, `INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key,facility_id) VALUES($1,$2,$3,$4,$5::text::uuid,$6::text::uuid,$7,$8::text::uuid) RETURNING id,name,form,strength,base_unit,created_at`, in.Name, in.Form, in.Strength, in.BaseUnit, actor, instance, key, facility))
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "inventory.item.create", saved.ID) {
		return
	}
	respond(w, 201, saved)
}

func (a app) listInventoryItems(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT i.id,i.name,i.form,i.strength,i.base_unit,i.created_at FROM inventory_items i JOIN demo_instance d ON d.id=i.instance_id WHERE i.facility_id=$1::text::uuid ORDER BY i.id DESC LIMIT 200`, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[inventoryItem])
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, append([]inventoryItem{}, items...))
}
