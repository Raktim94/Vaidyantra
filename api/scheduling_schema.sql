-- Scheduling versions apply by appointment date in the synthetic facility timezone.
CREATE TABLE IF NOT EXISTS facility_scheduling_policies (
    version integer PRIMARY KEY CHECK (version > 0),
    facility_id uuid NOT NULL REFERENCES staff_facility(id),
    effective_from date NOT NULL,
    opens_minute integer NOT NULL CHECK (opens_minute >= 0),
    closes_minute integer NOT NULL CHECK (closes_minute <= 1440),
    slot_minutes integer NOT NULL CHECK (slot_minutes > 0),
    UNIQUE (facility_id, effective_from),
    CHECK (closes_minute > opens_minute),
    CHECK ((closes_minute - opens_minute) % NULLIF(slot_minutes, 0) = 0)
);
INSERT INTO facility_scheduling_policies
    (version, facility_id, effective_from, opens_minute, closes_minute, slot_minutes)
SELECT 1, id, '-infinity', 480, 1080, 30 FROM staff_facility WHERE singleton
ON CONFLICT (version) DO NOTHING;

CREATE OR REPLACE FUNCTION reject_scheduling_policy_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Scheduling policy versions are immutable';
END;
$$;

CREATE OR REPLACE TRIGGER scheduling_policy_versions_are_immutable
    BEFORE UPDATE OR DELETE ON facility_scheduling_policies
    FOR EACH ROW EXECUTE FUNCTION reject_scheduling_policy_change();

-- Existing bookings were all made under the original synthetic schedule.
ALTER TABLE appointments
    ADD COLUMN IF NOT EXISTS scheduling_policy_version integer NOT NULL DEFAULT 1
    REFERENCES facility_scheduling_policies(version);
ALTER TABLE appointments ALTER COLUMN scheduling_policy_version DROP DEFAULT;

ALTER TABLE staff_grants
    DROP CONSTRAINT IF EXISTS staff_grants_role_check,
    ADD CONSTRAINT staff_grants_role_check
        CHECK (role IN ('receptionist', 'reception_viewer', 'scheduling_admin'));

CREATE TABLE IF NOT EXISTS scheduling_publications (
    version integer PRIMARY KEY REFERENCES facility_scheduling_policies(version),
    request_id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    staff_id uuid NOT NULL,
    instance_id uuid NOT NULL,
    reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
    published_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

CREATE OR REPLACE TRIGGER scheduling_publications_are_immutable
    BEFORE UPDATE OR DELETE ON scheduling_publications
    FOR EACH ROW EXECUTE FUNCTION reject_scheduling_policy_change();
