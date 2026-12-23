package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

func (a app) listEquipment(w http.ResponseWriter, r *http.Request) {
	var board json.RawMessage
	err := a.db.QueryRow(r.Context(), `
		SELECT json_build_object(
		  'equipment', COALESCE((SELECT json_agg(json_build_object(
		    'id',id,'assetTag',asset_tag,'name',name,'location',location,'state',state,
		    'revision',revision,'needsOtherChecker',removed_by IS NOT DISTINCT FROM $2::uuid)
		    ORDER BY asset_tag) FROM equipment WHERE instance_id=$1::uuid), '[]'),
		  'outages', COALESCE((SELECT json_agg(json_build_object(
		    'id',id,'utility',utility,'location',location,'impact',impact,
		    'startedAt',started_at,'revision',revision) ORDER BY started_at DESC)
		    FROM utility_outages WHERE instance_id=$1::uuid AND ended_at IS NULL), '[]'))`,
		requestStaffPrincipal(r).instanceID, requestStaffPrincipal(r).StaffID).Scan(&board)
	if err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, board)
}

func equipmentText(s string, limit int) bool {
	return s != "" && utf8.RuneCountInString(s) <= limit
}

func (a app) createEquipment(w http.ResponseWriter, r *http.Request) {
	var in struct{ AssetTag, Name, Location string }
	if !decode(w, r, &in) {
		return
	}
	tag, name, location := strings.TrimSpace(in.AssetTag), strings.TrimSpace(in.Name), strings.TrimSpace(in.Location)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if !requestKey.MatchString(key) || !equipmentText(tag, 40) || !equipmentText(name, 100) || !equipmentText(location, 60) {
		problem(w, 400, "Provide an asset tag, name, location and request key.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, equipmentManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	// Asset tags differing only by case are the same label on the machine. A retry of the
	// same request is excluded so it still replays.
	var taken bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM equipment WHERE instance_id=$1::uuid AND lower(asset_tag)=lower($2) AND request_key<>$3)`, instance, tag, key).Scan(&taken); err != nil {
		databaseError(w, err)
		return
	}
	if taken {
		problem(w, 409, "Asset tag already used.")
		return
	}
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO equipment(instance_id,created_by,request_key,asset_tag,name,location)
		VALUES($1::uuid,$2::uuid,$3,$4,$5,$6) ON CONFLICT DO NOTHING RETURNING id`,
		instance, actor, key, tag, name, location).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT id FROM equipment WHERE instance_id=$1::uuid AND created_by=$2::uuid
			AND request_key=$3 AND asset_tag=$4 AND name=$5 AND location=$6`, instance, actor, key, tag, name, location).Scan(&id)
		equipmentReplay(w, id, err, "Asset tag or request key already used.")
		return
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "equipment.create", id) {
		respond(w, 201, map[string]int64{"id": id})
	}
}

func equipmentReplay(w http.ResponseWriter, id int64, err error, conflict string) {
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, conflict)
	} else if err != nil {
		databaseError(w, err)
	} else {
		respond(w, 200, map[string]int64{"id": id})
	}
}

func (a app) reportOutage(w http.ResponseWriter, r *http.Request) {
	var in struct{ Utility, Location, Impact string }
	if !decode(w, r, &in) {
		return
	}
	switch in.Utility {
	case "power", "water", "oxygen", "network", "hvac":
	default:
		problem(w, 400, "Choose a utility.")
		return
	}
	location, impact := strings.TrimSpace(in.Location), strings.TrimSpace(in.Impact)
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	if !requestKey.MatchString(key) || !equipmentText(location, 60) || !equipmentText(impact, 300) {
		problem(w, 400, "Provide a location, impact and request key.")
		return
	}
	tx, ok := a.beginWorkflow(w, r, instance, equipmentCheck)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	var id int64
	err := tx.QueryRow(ctx, `INSERT INTO utility_outages(instance_id,reported_by,request_key,utility,location,impact)
		VALUES($1::uuid,$2::uuid,$3,$4,$5,$6) ON CONFLICT DO NOTHING RETURNING id`,
		instance, actor, key, in.Utility, location, impact).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, `SELECT id FROM utility_outages WHERE instance_id=$1::uuid AND reported_by=$2::uuid
			AND request_key=$3 AND utility=$4 AND location=$5 AND impact=$6`, instance, actor, key, in.Utility, location, impact).Scan(&id)
		equipmentReplay(w, id, err, "Outage already open here or request key already used.")
		return
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO utility_outage_events(outage_id,revision,action,note,actor_staff_id)
			VALUES($1,1,'reported',$2,$3::uuid)`, id, impact, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "outage.report", id) {
		respond(w, 201, map[string]int64{"id": id})
	}
}

type equipmentAction struct {
	Action           string
	Note             string
	ExpectedRevision int
}

func readEquipmentAction(w http.ResponseWriter, r *http.Request) (int64, equipmentAction, bool) {
	var in equipmentAction
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if !decode(w, r, &in) {
		return 0, in, false
	}
	in.Note = strings.TrimSpace(in.Note)
	if err != nil || id < 1 || in.ExpectedRevision < 1 || utf8.RuneCountInString(in.Note) > 300 {
		problem(w, 400, "Select a record and revision. Limit notes to 300 characters.")
		return 0, in, false
	}
	return id, in, true
}

func (a app) changeEquipment(w http.ResponseWriter, r *http.Request) {
	id, in, ok := readEquipmentAction(w, r)
	if !ok {
		return
	}
	required := equipmentCheck
	switch in.Action {
	case "taken_out_of_service", "returned_to_service":
		required = equipmentManage
	case "check_passed", "check_failed":
	default:
		problem(w, 400, "Choose an equipment action.")
		return
	}
	instance := r.Header.Get("Demo-Instance")
	tx, ok := a.beginWorkflow(w, r, instance, required)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	// Releasing the asset for inspection preserves the removal actor across
	// failed checks. Only an independent pass clears that restriction.
	var revision int
	err := tx.QueryRow(ctx, `UPDATE equipment SET revision=revision+1,
		state=CASE $4::text WHEN 'taken_out_of_service' THEN 'out_of_service'
		      WHEN 'check_passed' THEN 'ready' ELSE 'needs_check' END,
		removed_by=CASE $4 WHEN 'taken_out_of_service' THEN $5::uuid
		      WHEN 'check_passed' THEN NULL ELSE removed_by END
		WHERE id=$1 AND instance_id=$2::uuid AND revision=$3
		  AND (state='out_of_service') = ($4='returned_to_service')
		  AND ($4<>'check_passed' OR removed_by IS DISTINCT FROM $5::uuid)
		RETURNING revision`, id, instance, in.ExpectedRevision, in.Action, actor).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "Equipment changed or this action is unavailable. A different person must pass the return check.")
		return
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO equipment_events(equipment_id,revision,action,note,actor_staff_id)
			VALUES($1,$2,$3,$4,$5::uuid)`, id, revision, in.Action, in.Note, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "equipment.change", id) {
		respond(w, 200, map[string]int{"revision": revision})
	}
}

func (a app) resolveOutage(w http.ResponseWriter, r *http.Request) {
	id, in, ok := readEquipmentAction(w, r)
	if !ok {
		return
	}
	if in.Note == "" {
		problem(w, 409, "Enter a resolution note.")
		return
	}
	instance := r.Header.Get("Demo-Instance")
	tx, ok := a.beginWorkflow(w, r, instance, equipmentManage)
	if !ok {
		return
	}
	ctx := r.Context()
	defer tx.Rollback(ctx)
	actor := requestStaffPrincipal(r).StaffID
	var revision int
	err := tx.QueryRow(ctx, `UPDATE utility_outages SET ended_at=clock_timestamp(), resolved_by=$4::uuid, revision=revision+1
		WHERE id=$1 AND instance_id=$2::uuid AND revision=$3 AND ended_at IS NULL RETURNING revision`,
		id, instance, in.ExpectedRevision, actor).Scan(&revision)
	if errors.Is(err, pgx.ErrNoRows) {
		problem(w, 409, "Outage changed or already resolved.")
		return
	}
	if err == nil {
		_, err = tx.Exec(ctx, `INSERT INTO utility_outage_events(outage_id,revision,action,note,actor_staff_id)
			VALUES($1,$2,'resolved',$3,$4::uuid)`, id, revision, in.Note, actor)
	}
	if err != nil {
		databaseError(w, err)
		return
	}
	if a.commitWorkflow(w, r, tx, "outage.resolve", id) {
		respond(w, 200, map[string]int{"revision": revision})
	}
}
