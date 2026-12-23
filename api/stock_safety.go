package main

import (
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5"
)

type expiringInventory struct {
	ReceiptID int64  `json:"receiptId"`
	ItemName  string `json:"itemName"`
	BaseUnit  string `json:"baseUnit"`
	Lot       string `json:"lot"`
	Expiry    string `json:"expiry"`
	Quantity  int64  `json:"quantity"`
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
 r.quantity-COALESCE(x.rejected,0)-COALESCE((SELECT sum(d.quantity-t.quantity) FROM inventory_dispatches d JOIN inventory_transfer_receipts t ON t.dispatch_id=d.id AND t.facility_id=d.facility_id WHERE d.receipt_id=r.id AND d.facility_id=r.facility_id),0) AS quantity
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
