-- Give existing grants stable identities before allowing more than one assignment.
ALTER TABLE staff_grants ADD COLUMN IF NOT EXISTS id uuid NOT NULL DEFAULT gen_random_uuid();
CREATE UNIQUE INDEX IF NOT EXISTS staff_grants_id_staff_facility_key ON staff_grants (id, staff_id, facility_id);
ALTER TABLE staff_grants ADD COLUMN IF NOT EXISTS is_primary boolean NOT NULL DEFAULT true;
ALTER TABLE staff_sessions ADD COLUMN IF NOT EXISTS grant_id uuid;
UPDATE staff_sessions s SET grant_id = g.id FROM staff_grants g
 WHERE s.grant_id IS NULL AND g.staff_id = s.staff_id AND g.facility_id = s.facility_id AND g.is_primary;
ALTER TABLE staff_sessions ALTER COLUMN grant_id SET NOT NULL;
DO $$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid = 'staff_sessions'::regclass AND conname = 'staff_sessions_assignment_fk') THEN
  ALTER TABLE staff_sessions ADD CONSTRAINT staff_sessions_assignment_fk FOREIGN KEY (grant_id, staff_id, facility_id)
   REFERENCES staff_grants (id, staff_id, facility_id) ON DELETE CASCADE;
 END IF;
END $$;
-- One primary grant remains the sign-in default; additional assignments are explicit.
ALTER TABLE staff_grants ADD COLUMN IF NOT EXISTS active boolean NOT NULL DEFAULT true;
DO $$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='staff_grants'::regclass AND conname='staff_grants_assignment_policy') THEN
  ALTER TABLE staff_grants ADD CONSTRAINT staff_grants_assignment_policy CHECK ((NOT is_primary OR active) AND (is_primary OR role <> 'facility_admin'));
 END IF;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS staff_grants_primary_key ON staff_grants (staff_id, facility_id) WHERE is_primary;
CREATE UNIQUE INDEX IF NOT EXISTS staff_grants_id_key ON staff_grants (id);
ALTER TABLE staff_sessions DROP CONSTRAINT IF EXISTS staff_sessions_staff_id_facility_id_fkey;
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='staff_grants'::regclass AND conname='staff_grants_pkey' AND pg_get_constraintdef(oid) = 'PRIMARY KEY (staff_id, facility_id)') THEN
  ALTER TABLE staff_grants DROP CONSTRAINT staff_grants_pkey;
 END IF;
END $$;
CREATE UNIQUE INDEX IF NOT EXISTS staff_grants_active_assignment_key ON staff_grants (staff_id, facility_id, role, COALESCE(department_id, 0)) WHERE active;
-- Existing audit entries predate assignment selection and stay unknown.
ALTER TABLE staff_reception_audit ADD COLUMN IF NOT EXISTS grant_id uuid;
CREATE TABLE IF NOT EXISTS staff_assignment_audit (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 target_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 grant_id uuid NOT NULL,
 role text NOT NULL,
 department_id bigint,
 action text NOT NULL CHECK (action IN ('assignment.added', 'assignment.retired')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
