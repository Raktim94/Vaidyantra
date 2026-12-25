package main

import "context"

// seedDemoFacility gives a fresh judging demo a published synthetic hospital, so the
// administrator, bed, ward and patient-account screens have something to work with.
// It runs once per database and never changes a facility that is already set up.
func seedDemoFacility(ctx context.Context, a app) error {
	tx, err := a.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE staff_facility SET name='Vaidyantra Demo Hospital', facility_type='hospital',
 address='Synthetic demo address', public_listing=true, setup_completed_at=clock_timestamp()
 WHERE singleton AND setup_completed_at IS NULL`)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	for _, statement := range []string{
		`INSERT INTO facility_departments(facility_id,name,kind) SELECT f.id,d.name,d.kind FROM staff_facility f,
 (VALUES ('General medicine','outpatient'),('Pathology laboratory','laboratory'),('Pharmacy','pharmacy'),('Inpatient ward','inpatient')) AS d(name,kind)
 WHERE f.singleton ON CONFLICT DO NOTHING`,
		`UPDATE staff_grants g SET department_id=d.id FROM staff_accounts s, facility_departments d
 WHERE g.staff_id=s.id AND g.is_primary AND d.name='Inpatient ward' AND s.issuer='https://demo-staff.invalid'
 AND s.subject IN ('demo-ward-nurse','demo-housekeeping')`,
		`INSERT INTO wards(name,department_id) SELECT 'General ward',id FROM facility_departments WHERE name='Inpatient ward' ON CONFLICT DO NOTHING`,
		`INSERT INTO beds(ward_id,label,capabilities,staffed) SELECT w.id,b.label,b.capabilities,true FROM wards w,
 (VALUES ('G1','{}'::text[]),('G2','{}'::text[]),('G3',ARRAY['oxygen']),('G4',ARRAY['oxygen','monitored']),('G5',ARRAY['isolation']),('G6','{}'::text[])) AS b(label,capabilities)
 WHERE w.name='General ward' ON CONFLICT DO NOTHING`,
	} {
		if _, err := tx.Exec(ctx, statement); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
