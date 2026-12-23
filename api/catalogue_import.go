package main

import (
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Catalogue import, profile catalogue-csv-v1: a CSV file with the header
// name,form,strength,base_unit. Every row is checked before anything is written.
// Valid rows become catalogue items; rejected rows are kept with their reason and
// never reach inventory_items. A dry run returns the same report and writes nothing.
const (
	catalogueImportProfile   = "catalogue-csv-v1"
	maxCatalogueImportBytes  = 64 << 10
	maxCatalogueImportRows   = 500
	catalogueImportAuditName = "inventory.catalogue_import"
)

var catalogueHeader = []string{"name", "form", "strength", "base_unit"}

// Units the stores team has approved for catalogue entries. An unknown unit is rejected,
// never guessed.
var catalogueUnits = map[string]bool{"tablet": true, "capsule": true, "ml": true, "mg": true, "g": true, "unit": true, "vial": true, "ampoule": true, "bottle": true, "sachet": true, "strip": true, "pack": true}

type catalogueRowResult struct {
	LineNo   int    `json:"lineNo"`
	Status   string `json:"status"`
	Reason   string `json:"reason"`
	Name     string `json:"name"`
	Form     string `json:"form"`
	Strength string `json:"strength"`
	BaseUnit string `json:"baseUnit"`
	ItemID   *int64 `json:"itemId"`
}

type catalogueReport struct {
	BatchID  int64                `json:"batchId"`
	Profile  string               `json:"profile"`
	DryRun   bool                 `json:"dryRun"`
	SHA256   string               `json:"sha256"`
	Rows     int                  `json:"rows"`
	Accepted int                  `json:"accepted"`
	Rejected int                  `json:"rejected"`
	Results  []catalogueRowResult `json:"results"`
}

func catalogueKey(name, form, strength string) string {
	return strings.ToLower(name) + "\x00" + strings.ToLower(form) + "\x00" + strings.ToLower(strength)
}

// checkCatalogueRows validates the file as a whole. It does not touch the database; the
// caller adds the rows that already exist in the catalogue.
func checkCatalogueRows(file string) ([]catalogueRowResult, error) {
	reader := csv.NewReader(strings.NewReader(file))
	reader.FieldsPerRecord = len(catalogueHeader)
	reader.TrimLeadingSpace = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("The file is not valid CSV: %v", err)
	}
	if len(records) == 0 || strings.Join(records[0], ",") != strings.Join(catalogueHeader, ",") {
		return nil, errors.New("The first line must be the header: name,form,strength,base_unit.")
	}
	if len(records) == 1 {
		return nil, errors.New("The file has no rows below the header.")
	}
	if len(records)-1 > maxCatalogueImportRows {
		return nil, fmt.Errorf("A file can hold at most %d rows.", maxCatalogueImportRows)
	}
	seen := map[string]int{}
	var out []catalogueRowResult
	for i, record := range records[1:] {
		res := catalogueRowResult{LineNo: i + 2, Name: strings.TrimSpace(record[0]), Form: strings.TrimSpace(record[1]), Strength: strings.TrimSpace(record[2]), BaseUnit: strings.ToLower(strings.TrimSpace(record[3]))}
		switch {
		case res.Name == "" || len(res.Name) > 160:
			res.Reason = "Name must be 1 to 160 bytes."
		case res.Form == "" || len(res.Form) > 80:
			res.Reason = "Form must be 1 to 80 bytes."
		case res.Strength == "" || len(res.Strength) > 80:
			res.Reason = "Strength must be 1 to 80 bytes."
		case !catalogueUnits[res.BaseUnit]:
			res.Reason = fmt.Sprintf("Unknown unit %q. Use one of the approved units.", res.BaseUnit)
		}
		if res.Reason == "" {
			key := catalogueKey(res.Name, res.Form, res.Strength)
			if first, dup := seen[key]; dup {
				res.Reason = fmt.Sprintf("Duplicate of line %d in this file.", first)
			} else {
				seen[key] = res.LineNo
			}
		}
		if res.Reason == "" {
			res.Status = "accepted"
		} else {
			res.Status = "rejected"
		}
		out = append(out, res)
	}
	return out, nil
}

// POST /api/inventory/catalogue-imports
func (a app) importCatalogue(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Profile string
		CSV     string
		DryRun  bool
	}
	if !decode(w, r, &in) {
		return
	}
	key, instance := r.Header.Get("Idempotency-Key"), r.Header.Get("Demo-Instance")
	switch {
	case in.Profile != catalogueImportProfile:
		problem(w, 400, "Choose the catalogue-csv-v1 profile.")
		return
	case len(in.CSV) == 0 || len(in.CSV) > maxCatalogueImportBytes:
		problem(w, 400, "Provide a CSV file of up to 64 KB.")
		return
	case instance == "" || !requestKey.MatchString(key):
		problem(w, 400, "Select the current database and provide a request key.")
		return
	}
	sum := sha256.Sum256([]byte(in.CSV))
	digest := hex.EncodeToString(sum[:])
	rows, err := checkCatalogueRows(in.CSV)
	if err != nil {
		problem(w, 400, err.Error())
		return
	}
	ctx := r.Context()
	tx, ok := a.beginWorkflow(w, r, instance, inventoryWrite)
	if !ok {
		return
	}
	defer tx.Rollback(ctx)
	principal := requestStaffPrincipal(r)
	actor := principal.StaffID

	// A retried import with the same key and file returns the stored outcome.
	var batchID int64
	err = tx.QueryRow(ctx, `SELECT id FROM catalogue_import_batches WHERE instance_id=$1::text::uuid AND actor_staff_id=$2::text::uuid AND request_key=$3`, instance, actor, key).Scan(&batchID)
	if err == nil {
		var stored string
		if err = tx.QueryRow(ctx, `SELECT source_sha256 FROM catalogue_import_batches WHERE id=$1`, batchID).Scan(&stored); err != nil {
			databaseError(w, err)
			return
		}
		if stored != digest {
			problem(w, 409, "This import key was already used for a different file.")
			return
		}
		report, rerr := loadCatalogueReport(ctx, tx, batchID)
		if rerr != nil {
			databaseError(w, rerr)
			return
		}
		respond(w, 200, report)
		return
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		databaseError(w, err)
		return
	}

	// Rows that match an item already in the catalogue are rejected, not duplicated.
	for i := range rows {
		if rows[i].Status != "accepted" {
			continue
		}
		var exists bool
		if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM inventory_items WHERE lower(name)=lower($1) AND lower(form)=lower($2) AND lower(strength)=lower($3))`, rows[i].Name, rows[i].Form, rows[i].Strength).Scan(&exists); err != nil {
			databaseError(w, err)
			return
		}
		if exists {
			rows[i].Status, rows[i].Reason = "rejected", "This item is already in the catalogue."
		}
	}
	report := catalogueReport{Profile: catalogueImportProfile, DryRun: in.DryRun, SHA256: digest, Rows: len(rows), Results: rows}
	for _, row := range rows {
		if row.Status == "accepted" {
			report.Accepted++
		} else {
			report.Rejected++
		}
	}
	if in.DryRun {
		respond(w, 200, report)
		return
	}

	err = tx.QueryRow(ctx, `INSERT INTO catalogue_import_batches(profile,source_sha256,row_count,accepted_count,rejected_count,actor_staff_id,instance_id,request_key)
 VALUES($1,$2,$3,$4,$5,$6::text::uuid,$7::text::uuid,$8) RETURNING id`, catalogueImportProfile, digest, report.Rows, report.Accepted, report.Rejected, actor, instance, key).Scan(&batchID)
	if err != nil {
		databaseError(w, err)
		return
	}
	report.BatchID = batchID
	for i := range report.Results {
		row := &report.Results[i]
		var itemID *int64
		if row.Status == "accepted" {
			var id int64
			err = tx.QueryRow(ctx, `INSERT INTO inventory_items(name,form,strength,base_unit,actor_staff_id,instance_id,request_key)
 VALUES($1,$2,$3,$4,$5::text::uuid,$6::text::uuid,$7) RETURNING id`, row.Name, row.Form, row.Strength, row.BaseUnit, actor, instance, fmt.Sprintf("catalogue-%d-%d", batchID, row.LineNo)).Scan(&id)
			if err != nil {
				databaseError(w, err)
				return
			}
			itemID = &id
			row.ItemID = itemID
		}
		if _, err = tx.Exec(ctx, `INSERT INTO catalogue_import_rows(batch_id,line_no,status,reason,name,form,strength,base_unit,item_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
			batchID, row.LineNo, row.Status, row.Reason, row.Name, row.Form, row.Strength, row.BaseUnit, itemID); err != nil {
			databaseError(w, err)
			return
		}
	}
	if !a.commitWorkflow(w, r, tx, catalogueImportAuditName, batchID) {
		return
	}
	respond(w, 201, report)
}

func loadCatalogueReport(ctx context.Context, tx pgx.Tx, batchID int64) (catalogueReport, error) {
	var rep catalogueReport
	rep.BatchID, rep.Profile = batchID, catalogueImportProfile
	if err := tx.QueryRow(ctx, `SELECT source_sha256,row_count,accepted_count,rejected_count FROM catalogue_import_batches WHERE id=$1`, batchID).
		Scan(&rep.SHA256, &rep.Rows, &rep.Accepted, &rep.Rejected); err != nil {
		return rep, err
	}
	rows, err := tx.Query(ctx, `SELECT line_no,status,reason,name,form,strength,base_unit,item_id FROM catalogue_import_rows WHERE batch_id=$1 ORDER BY line_no`, batchID)
	if err != nil {
		return rep, err
	}
	defer rows.Close()
	for rows.Next() {
		var res catalogueRowResult
		if err := rows.Scan(&res.LineNo, &res.Status, &res.Reason, &res.Name, &res.Form, &res.Strength, &res.BaseUnit, &res.ItemID); err != nil {
			return rep, err
		}
		rep.Results = append(rep.Results, res)
	}
	return rep, rows.Err()
}

// GET /api/inventory/catalogue-imports: the last 20 batches, newest first, without row detail.
func (a app) listCatalogueImports(w http.ResponseWriter, r *http.Request) {
	rows, err := a.db.Query(r.Context(), `SELECT id,source_sha256,row_count,accepted_count,rejected_count FROM catalogue_import_batches ORDER BY id DESC LIMIT 20`)
	if err != nil {
		databaseError(w, err)
		return
	}
	defer rows.Close()
	out := []catalogueReport{}
	for rows.Next() {
		var rep catalogueReport
		rep.Profile = catalogueImportProfile
		if err := rows.Scan(&rep.BatchID, &rep.SHA256, &rep.Rows, &rep.Accepted, &rep.Rejected); err != nil {
			databaseError(w, err)
			return
		}
		out = append(out, rep)
	}
	if err := rows.Err(); err != nil {
		databaseError(w, err)
		return
	}
	respond(w, 200, out)
}
