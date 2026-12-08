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

CREATE TABLE IF NOT EXISTS booking_holds (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    token uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    request_key text NOT NULL UNIQUE CHECK (length(request_key) BETWEEN 1 AND 128),
    staff_id uuid,
    patient_id integer NOT NULL REFERENCES patients(id),
    service text NOT NULL CHECK (service IN ('general', 'follow-up')),
    starts_at timestamptz NOT NULL,
    scheduling_policy_version integer NOT NULL REFERENCES facility_scheduling_policies(version),
    expires_at timestamptz NOT NULL,
    appointment_id integer UNIQUE REFERENCES appointments(id) DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX IF NOT EXISTS pending_holds_by_start ON booking_holds(starts_at)
    WHERE appointment_id IS NULL;

ALTER TABLE appointments ADD COLUMN IF NOT EXISTS hold_id integer UNIQUE REFERENCES booking_holds(id);
ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
    ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
        'patient.register', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
        'appointment.handed_off', 'appointment.cancelled'
    ));

-- All claims for a start time serialize before reading competing claims.
-- Under READ COMMITTED each subsequent query sees the previous winner.
CREATE OR REPLACE FUNCTION claim_booking_slot() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(7, hashint8(extract(epoch FROM NEW.starts_at)::bigint));
    IF TG_TABLE_NAME = 'booking_holds' THEN
        NEW.expires_at := clock_timestamp() + interval '2 minutes';
        IF EXISTS (SELECT FROM appointments WHERE starts_at = NEW.starts_at
            AND status <> 'cancelled' AND (service = NEW.service OR patient_id = NEW.patient_id)) THEN
            RAISE unique_violation USING MESSAGE = 'Slot already booked';
        END IF;
    ELSIF NEW.hold_id IS NOT NULL THEN
        -- Check expiry after lock waits. A failed insert rolls back consumption.
        UPDATE booking_holds SET appointment_id = NEW.id
        WHERE id = NEW.hold_id AND appointment_id IS NULL AND expires_at > clock_timestamp()
            AND patient_id = NEW.patient_id AND service = NEW.service
            AND starts_at = NEW.starts_at AND scheduling_policy_version = NEW.scheduling_policy_version;
        IF NOT FOUND THEN
            RAISE EXCEPTION USING ERRCODE = 'VH001', MESSAGE = 'Hold unavailable';
        END IF;
    END IF;
    IF EXISTS (SELECT FROM booking_holds WHERE starts_at = NEW.starts_at
        AND appointment_id IS NULL AND expires_at > clock_timestamp()
        AND (service = NEW.service OR patient_id = NEW.patient_id)) THEN
        RAISE unique_violation USING MESSAGE = 'Slot held';
    END IF;
    RETURN NEW;
END;
$$;
CREATE OR REPLACE TRIGGER claim_hold BEFORE INSERT ON booking_holds
    FOR EACH ROW EXECUTE FUNCTION claim_booking_slot();
CREATE OR REPLACE TRIGGER claim_appointment BEFORE INSERT ON appointments
    FOR EACH ROW EXECUTE FUNCTION claim_booking_slot();
