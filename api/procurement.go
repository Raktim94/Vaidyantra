package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type purchaseLine struct {
	ItemID   int64  `json:"itemId"`
	Quantity int    `json:"quantity"`
	Name     string `json:"name,omitempty"`
}
type purchaseRequest struct {
	ID        int64          `json:"id"`
	Requester string         `json:"requesterStaffId"`
	Supplier  string         `json:"supplierName"`
	State     string         `json:"state"`
	Revision  int            `json:"revision"`
	CreatedAt time.Time      `json:"createdAt"`
	Lines     []purchaseLine `json:"lines"`
	// Why it was turned down, so the requester can see it.
	RejectionNote string `json:"rejectionNote,omitempty"`
}

const purchaseSelect = `SELECT p.id,p.requester_staff_id::text,p.supplier_name,p.state,p.revision,p.created_at,COALESCE((SELECT json_agg(json_build_object('itemId',l.item_id,'quantity',l.quantity,'name',CASE WHEN EXISTS(SELECT 1 FROM inventory_items o WHERE o.facility_id=i.facility_id AND o.instance_id=i.instance_id AND o.id<>i.id AND lower(o.name)=lower(i.name)) THEN concat(i.name,' ',i.strength,' (',i.form,')') ELSE i.name END) ORDER BY l.item_id) FROM purchase_request_lines l JOIN inventory_items i ON i.id=l.item_id AND i.facility_id=l.facility_id WHERE l.request_id=p.id),'[]'::json),COALESCE((SELECT e.note FROM purchase_request_events e WHERE e.request_id=p.id AND e.facility_id=p.facility_id AND e.action='rejected' ORDER BY e.id DESC LIMIT 1),'') FROM purchase_requests p `

func scanPurchase(row pgx.Row) (p purchaseRequest, err error) {
	var lines []byte
	err = row.Scan(&p.ID, &p.Requester, &p.Supplier, &p.State, &p.Revision, &p.CreatedAt, &lines, &p.RejectionNote)
	if err == nil {
		err = json.Unmarshal(lines, &p.Lines)
	}
	return
}
func purchaseByID(ctx context.Context, tx pgx.Tx, id int64, facility string) (purchaseRequest, error) {
	return scanPurchase(tx.QueryRow(ctx, purchaseSelect+` WHERE p.id=$1 AND p.facility_id=$2::text::uuid`, id, facility))
}

func (a app) createPurchaseRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Supplier string         `json:"supplierName"`
		Lines    []purchaseLine `json:"lines"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Supplier = strings.TrimSpace(in.Supplier)
	instance, key := r.Header.Get("Demo-Instance"), r.Header.Get("Idempotency-Key")
	if instance == "" || !requestKey.MatchString(key) || len(in.Supplier) < 1 || len(in.Supplier) > 120 || len(in.Lines) < 1 || len(in.Lines) > 100 {
		problem(w, 400, "Provide a supplier and valid purchase lines.")
		return
	}
	sort.Slice(in.Lines, func(i, j int) bool { return in.Lines[i].ItemID < in.Lines[j].ItemID })
	for i, l := range in.Lines {
		if l.ItemID <= 0 || l.Quantity <= 0 || l.Quantity > 1000000000 || l.Name != "" || (i > 0 && in.Lines[i-1].ItemID == l.ItemID) {
			problem(w, 400, "Provide valid, distinct items and quantities.")
			return
		}
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, inventoryWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	principal := requestStaffPrincipal(r)
	actor, facility := principal.StaffID, principal.FacilityID
	saved, err := scanPurchase(tx.QueryRow(ctx, purchaseSelect+` WHERE p.requester_staff_id=$1::text::uuid AND p.idempotency_key=$2`, actor, key))
	if err == nil {
		var sameScope bool
		if err := tx.QueryRow(ctx, `SELECT facility_id=$2::text::uuid AND instance_id=$3::text::uuid FROM purchase_requests WHERE id=$1`, saved.ID, facility, instance).Scan(&sameScope); err != nil {
			databaseError(w, err)
			return
		}
		same := sameScope && saved.Supplier == in.Supplier && len(saved.Lines) == len(in.Lines)
		if same {
			for i, l := range saved.Lines {
				if l.ItemID != in.Lines[i].ItemID || l.Quantity != in.Lines[i].Quantity {
					same = false
					break
				}
			}
		}
		if !same {
			problem(w, 409, "This request key was already used for different details.")
			return
		}
		respond(w, 200, saved)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO purchase_requests(requester_staff_id,facility_id,instance_id,supplier_name,idempotency_key) VALUES($1::text::uuid,$2::text::uuid,$3::text::uuid,$4,$5) RETURNING id`, actor, facility, instance, in.Supplier, key).Scan(&id)
	if err != nil {
		databaseError(w, err)
		return
	}
	for _, l := range in.Lines {
		tag, e := tx.Exec(ctx, `INSERT INTO purchase_request_lines(request_id,item_id,facility_id,quantity) SELECT $1,id,facility_id,$2 FROM inventory_items WHERE id=$3 AND facility_id=$4::text::uuid AND instance_id=$5::text::uuid`, id, l.Quantity, l.ItemID, facility, instance)
		if e != nil {
			databaseError(w, e)
			return
		}
		if tag.RowsAffected() != 1 {
			problem(w, 404, "Item not found in this database.")
			return
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO purchase_request_events(request_id,facility_id,actor_staff_id,action) VALUES($1,$2::text::uuid,$3::text::uuid,'requested')`, id, facility, actor)
	if err != nil {
		databaseError(w, err)
		return
	}
	saved, err = purchaseByID(ctx, tx, id, facility)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "procurement.request.create", id) {
		return
	}
	respond(w, 201, saved)
}
func (a app) listPurchaseRequests(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), purchaseSelect+` JOIN demo_instance d ON d.id=p.instance_id WHERE p.facility_id=$1::text::uuid ORDER BY p.id DESC LIMIT 200`, requestStaffPrincipal(r).FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	result := []purchaseRequest{}
	for rows.Next() {
		p, e := scanPurchase(rows)
		if e != nil {
			databaseError(w, e)
			return
		}
		result = append(result, p)
	}
	if err = rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, result)
}
func (a app) transitionPurchaseRequest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ExpectedRevision int    `json:"expectedRevision"`
		Note             string `json:"note"`
	}
	if !decode(w, r, &in) {
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	action := r.PathValue("action")
	instance := r.Header.Get("Demo-Instance")
	if err != nil || id <= 0 || in.ExpectedRevision < 1 || instance == "" || len(in.Note) > 300 || (action != "approve" && action != "reject" && action != "order") || (action == "reject" && in.Note == "") {
		problem(w, 400, "Provide a valid action, revision and rejection reason.")
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, inventoryWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	principal := requestStaffPrincipal(r)
	p, err := purchaseByID(ctx, tx, id, principal.FacilityID)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 404, "Purchase request not found.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if p.Revision != in.ExpectedRevision {
		problem(w, 409, "Purchase request has changed.")
		return
	}
	if action == "approve" && p.Requester == principal.StaffID {
		problem(w, 409, "A requester cannot approve their own request.")
		return
	}
	next := map[string]string{"approve": "approved", "reject": "rejected", "order": "ordered"}[action]
	if ((action == "approve" || action == "reject") && p.State != "requested") || (action == "order" && p.State != "approved") {
		problem(w, 409, "Invalid purchase request transition.")
		return
	}
	_, err = tx.Exec(ctx, `UPDATE purchase_requests SET state=$1,revision=revision+1 WHERE id=$2 AND facility_id=$3::text::uuid`, next, id, principal.FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	_, err = tx.Exec(ctx, `INSERT INTO purchase_request_events(request_id,facility_id,actor_staff_id,action,note) VALUES($1,$2::text::uuid,$3::text::uuid,$4,$5)`, id, principal.FacilityID, principal.StaffID, next, in.Note)
	if err != nil {
		databaseError(w, err)
		return
	}
	p, err = purchaseByID(ctx, tx, id, principal.FacilityID)
	if err != nil {
		databaseError(w, err)
		return
	}
	if !a.commitWorkflow(w, r, tx, "procurement.request."+action, id) {
		return
	}
	respond(w, 200, p)
}
