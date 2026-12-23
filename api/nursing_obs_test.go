package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestNursingObs(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	db, err := pgxpool.New(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(ctx, q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec(schema)
	const issuer = "https://nursing-obs-fixture.invalid"
	exec(`DELETE FROM beds WHERE ward_id IN (SELECT id FROM wards WHERE name='Nursing observation fixture')`)
	exec(`DELETE FROM wards WHERE name='Nursing observation fixture'`)
	exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
	exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
	exec(`INSERT INTO staff_accounts(issuer,subject) VALUES ($1,'nurse'),($1,'nurse2'),($1,'doctor'),($1,'receptionist')`, issuer)
	exec(`INSERT INTO staff_grants(staff_id,facility_id,role) SELECT a.id,f.id,CASE WHEN a.subject='nurse2' THEN 'nurse' ELSE a.subject END FROM staff_accounts a CROSS JOIN staff_facility f WHERE a.issuer=$1`, issuer)
	var instance string
	var ward, bed, patient, admission int
	if err = db.QueryRow(ctx, `SELECT id::text FROM demo_instance WHERE singleton`).Scan(&instance); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO wards(name) VALUES ('Nursing observation fixture') RETURNING id`).Scan(&ward); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO beds(ward_id,label,status) VALUES($1,'Synthetic','occupied') RETURNING id`, ward).Scan(&bed); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO patients(alias,full_name) VALUES('Demo Patient 9876','Synthetic Patient') RETURNING id`).Scan(&patient); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(ctx, `INSERT INTO admissions(patient_id,status,bed_id,request_key,accepted_at,placed_at,required_capabilities,requested_capabilities) VALUES($1,'placed',$2,'nursing-obs-fixture',now(),now(),'{}','{}') RETURNING id`, patient, bed).Scan(&admission); err != nil {
		t.Fatal(err)
	}
	defer func() {
		exec(`ALTER TABLE nursing_observations DISABLE TRIGGER immutable_nursing_observations`)
		exec(`DELETE FROM nursing_observations WHERE admission_id=$1`, admission)
		exec(`ALTER TABLE nursing_observations ENABLE TRIGGER immutable_nursing_observations`)
		exec(`ALTER TABLE nursing_shift_acknowledgements DISABLE TRIGGER immutable_nursing_shift_acknowledgements`)
		exec(`DELETE FROM nursing_shift_acknowledgements WHERE handoff_id IN (SELECT id FROM nursing_shift_handoffs WHERE ward_id=$1)`, ward)
		exec(`ALTER TABLE nursing_shift_acknowledgements ENABLE TRIGGER immutable_nursing_shift_acknowledgements`)
		exec(`ALTER TABLE nursing_shift_handoffs DISABLE TRIGGER immutable_nursing_shift_handoffs`)
		exec(`DELETE FROM nursing_shift_handoffs WHERE ward_id=$1`, ward)
		exec(`ALTER TABLE nursing_shift_handoffs ENABLE TRIGGER immutable_nursing_shift_handoffs`)
		exec(`DELETE FROM staff_reception_audit WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM admissions WHERE id=$1`, admission)
		exec(`DELETE FROM beds WHERE id=$1`, bed)
		exec(`DELETE FROM wards WHERE id=$1`, ward)
		exec(`DELETE FROM patients WHERE id=$1`, patient)
		exec(`DELETE FROM staff_grants WHERE staff_id IN (SELECT id FROM staff_accounts WHERE issuer=$1)`, issuer)
		exec(`DELETE FROM staff_accounts WHERE issuer=$1`, issuer)
	}()
	a := app{db: db, zone: time.UTC, staffAccess: true}
	handler := demoBoundary(a.routes())
	issue := func(subject string) string {
		t.Helper()
		s, e := a.createStaffSession(ctx, issuer, subject)
		if e != nil {
			t.Fatal(e)
		}
		return s
	}
	nurse, nurse2, doctor, reception := issue("nurse"), issue("nurse2"), issue("doctor"), issue("receptionist")
	call := func(method, path, body, token, key string, want int) string {
		t.Helper()
		r := httptest.NewRequest(method, "http://localhost:8080"+path, strings.NewReader(body)).WithContext(ctx)
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Demo-Instance", instance)
		r.Header.Set("Idempotency-Key", key)
		r.Header.Set("X-CSRF-Token", csrfToken(token))
		r.AddCookie(staffSessionCookie(token))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	body := fmt.Sprintf(`{"admissionId":%d,"pulse":80,"systolic":120,"diastolic":80,"temperatureTenths":370,"spo2":98,"respiratoryRate":16}`, admission)
	t.Run("out of range", func(t *testing.T) {
		call("POST", "/api/nursing/observations", strings.Replace(body, `"spo2":98`, `"spo2":101`, 1), nurse, "bad", 400)
	})
	var original, replay, correction nursingObs
	if err = json.Unmarshal([]byte(call("POST", "/api/nursing/observations", body, nurse, "obs-key", 201)), &original); err != nil {
		t.Fatal(err)
	}
	t.Run("idempotent create", func(t *testing.T) {
		if err = json.Unmarshal([]byte(call("POST", "/api/nursing/observations", body, nurse, "obs-key", 200)), &replay); err != nil || replay.ID != original.ID {
			t.Fatalf("replay: %+v %v", replay, err)
		}
	})
	t.Run("correction preserves original", func(t *testing.T) {
		corrected := strings.TrimSuffix(strings.Replace(body, `"pulse":80`, `"pulse":81`, 1), "}") + fmt.Sprintf(`,"correctsId":%d}`, original.ID)
		if err = json.Unmarshal([]byte(call("POST", "/api/nursing/observations", corrected, nurse, "correction", 201)), &correction); err != nil || correction.CorrectsID == nil || *correction.CorrectsID != original.ID {
			t.Fatal(err)
		}
		var pulse int
		if err = db.QueryRow(ctx, `SELECT pulse FROM nursing_observations WHERE id=$1`, original.ID).Scan(&pulse); err != nil || pulse != 80 {
			t.Fatalf("original %d %v", pulse, err)
		}
	})
	t.Run("immutable", func(t *testing.T) {
		for _, q := range []string{`UPDATE nursing_observations SET pulse=3 WHERE id=$1`, `DELETE FROM nursing_observations WHERE id=$1`} {
			if _, e := db.Exec(ctx, q, original.ID); e == nil {
				t.Fatal("mutation succeeded")
			}
		}
	})
	t.Run("roles", func(t *testing.T) {
		call("GET", "/api/nursing/observations", "", doctor, "", 200)
		call("GET", "/api/nursing/handoffs", "", doctor, "", 200)
		call("POST", "/api/nursing/observations", body, doctor, "doctor", 403)
		call("GET", "/api/nursing/observations", "", reception, "", 403)
		call("GET", "/api/nursing/handoffs", "", reception, "", 403)
	})
	var handoff struct {
		ID int64 `json:"id"`
	}
	if err = json.Unmarshal([]byte(call("POST", "/api/nursing/handoffs", fmt.Sprintf(`{"wardId":%d,"bedSet":"Synthetic bed","note":"Synthetic handoff"}`, ward), nurse, "handoff", 201)), &handoff); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/nursing/handoffs/%d/ack", handoff.ID)
	t.Run("self acknowledgement", func(t *testing.T) { call("POST", path, `{}`, nurse, "", 409) })
	t.Run("overdue clock fixture", func(t *testing.T) {
		var actor string
		if err = db.QueryRow(ctx, `SELECT id::text FROM staff_accounts WHERE issuer=$1 AND subject='nurse'`, issuer).Scan(&actor); err != nil {
			t.Fatal(err)
		}
		exec(`INSERT INTO nursing_shift_handoffs(instance_id,ward_id,bed_set,note,recorded_by,request_key,recorded_at) VALUES($1::uuid,$2,'Bed','Old fixture',$3::uuid,'old',clock_timestamp()-interval '31 minutes')`, instance, ward, actor)
		var rows []nursingHandoff
		if err = json.Unmarshal([]byte(call("GET", "/api/nursing/handoffs", "", nurse, "", 200)), &rows); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, h := range rows {
			if h.Note == "Old fixture" {
				found = h.Overdue
			}
		}
		if !found {
			t.Fatal("old handoff not overdue")
		}
	})
	call("POST", path, `{}`, nurse2, "", 200)
}
