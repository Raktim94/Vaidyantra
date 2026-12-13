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
        CHECK (role IN ('receptionist', 'reception_viewer', 'scheduling_admin', 'doctor', 'facility_admin')) NOT VALID;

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
        'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show'
    )) NOT VALID;

-- Versioned assignments preserve the original one-place schedule on upgrade.
ALTER TABLE facility_scheduling_policies ADD COLUMN IF NOT EXISTS capacity jsonb NOT NULL DEFAULT
'{"general":{"places":1,"slots":1,"provider":"general","providerLimit":1,"location":"general","locationLimit":1,"resource":"general","resourceLimit":1},
  "follow-up":{"places":1,"slots":1,"provider":"follow-up","providerLimit":1,"location":"follow-up","locationLimit":1,"resource":"follow-up","resourceLimit":1}}';

-- Count simultaneous use at each grid interval, not the sum of all visits
-- touching the requested range. Adjacent visits may reuse the same place.
CREATE OR REPLACE FUNCTION booking_capacity(v integer, svc text, at_time timestamptz, patient integer, as_of timestamptz, except_id integer DEFAULT NULL)
RETURNS TABLE(remaining integer, reason text) LANGUAGE sql STABLE AS $$
-- Visits cannot cross closing time, including a midnight close. Keep
-- claims on the same local day as the lock and the effective policy.
WITH facility_day AS (
    SELECT (at_time AT TIME ZONE 'Asia/Kolkata')::date AS day
), bounds AS (
    SELECT day::timestamp AT TIME ZONE 'Asia/Kolkata' AS opens,
        (day + 1)::timestamp AT TIME ZONE 'Asia/Kolkata' AS closes
    FROM facility_day
), policy AS (
    SELECT capacity, capacity->svc AS target, make_interval(mins => slot_minutes) AS step
    FROM facility_scheduling_policies WHERE version = v
), claims AS (
    SELECT patient_id, service, starts_at, false AS held FROM appointments CROSS JOIN bounds
    WHERE status NOT IN ('cancelled', 'no_show') AND id IS DISTINCT FROM except_id
        AND starts_at >= opens AND starts_at < closes
    UNION ALL
    SELECT patient_id, service, starts_at, true FROM booking_holds CROSS JOIN bounds
    WHERE appointment_id IS NULL AND expires_at > as_of
        AND starts_at >= opens AND starts_at < closes
), usage_by_slot AS (
    SELECT n, p.target,
        count(*) FILTER (WHERE c.service = svc) AS booked,
        count(*) FILTER (WHERE c.patient_id = patient) AS busy,
        count(*) FILTER (WHERE p.capacity->c.service->>'provider' = p.target->>'provider') AS providers,
        count(*) FILTER (WHERE p.capacity->c.service->>'location' = p.target->>'location') AS locations,
        count(*) FILTER (WHERE p.capacity->c.service->>'resource' = p.target->>'resource') AS resources,
        bool_or(c.held AND (c.service = svc OR c.patient_id = patient)) AS held
    FROM policy p CROSS JOIN LATERAL generate_series(0, (p.target->>'slots')::int - 1) n
    LEFT JOIN claims c ON c.starts_at <= at_time + n * p.step
        AND c.starts_at + (p.capacity->c.service->>'slots')::int * p.step > at_time + n * p.step
    GROUP BY n, p.target
), limits AS (
    SELECT least((target->>'places')::int - booked, (target->>'providerLimit')::int - providers,
        (target->>'locationLimit')::int - locations, (target->>'resourceLimit')::int - resources) AS free,
        busy, held, booked >= (target->>'places')::int AS service_full
    FROM usage_by_slot
)
SELECT greatest(0, CASE WHEN max(busy)>0 THEN 0 ELSE min(free) END)::int,
    CASE WHEN min(free)>0 AND max(busy)=0 THEN ''
         WHEN bool_or(held) THEN 'Temporarily held'
         WHEN bool_or(service_full) THEN 'Service fully booked'
         WHEN max(busy)>0 THEN 'Patient already booked'
         ELSE 'Shared capacity unavailable' END
FROM limits
$$;

-- A service may use multiple slots. Serialize by facility-local day so
-- overlapping visits with different starts cannot both take the last place.
CREATE OR REPLACE FUNCTION claim_booking_slot() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
    local_start timestamp := NEW.starts_at AT TIME ZONE 'Asia/Kolkata';
    minute_of_day integer := extract(hour FROM local_start)::int * 60 + extract(minute FROM local_start)::int;
BEGIN
    PERFORM pg_advisory_xact_lock(7, local_start::date - DATE '2000-01-01');
    IF NOT EXISTS (SELECT FROM facility_scheduling_policies p
        WHERE p.version = NEW.scheduling_policy_version
        AND p.version = (SELECT version FROM facility_scheduling_policies
            WHERE effective_from <= local_start::date ORDER BY effective_from DESC LIMIT 1)
        AND date_trunc('minute',local_start) = local_start
        AND minute_of_day >= p.opens_minute
        AND (minute_of_day - p.opens_minute) % p.slot_minutes = 0
        AND minute_of_day + (p.capacity->NEW.service->>'slots')::int * p.slot_minutes <= p.closes_minute) THEN
        RAISE unique_violation USING MESSAGE = 'Visit outside schedule';
    END IF;
    IF TG_TABLE_NAME = 'booking_holds' THEN
        NEW.expires_at := clock_timestamp() + interval '2 minutes';
    ELSIF TG_OP = 'INSERT' AND NEW.hold_id IS NOT NULL THEN
        UPDATE booking_holds SET appointment_id = NEW.id
        WHERE id = NEW.hold_id AND appointment_id IS NULL AND expires_at > clock_timestamp()
            AND patient_id = NEW.patient_id AND service = NEW.service
            AND starts_at = NEW.starts_at AND scheduling_policy_version = NEW.scheduling_policy_version;
        IF NOT FOUND THEN
            RAISE EXCEPTION USING ERRCODE = 'VH001', MESSAGE = 'Hold unavailable';
        END IF;
    END IF;
    IF NOT EXISTS (SELECT FROM booking_capacity(NEW.scheduling_policy_version, NEW.service,
        NEW.starts_at, NEW.patient_id, clock_timestamp(), CASE WHEN TG_OP = 'UPDATE' THEN OLD.id END) WHERE remaining > 0) THEN
        RAISE unique_violation USING MESSAGE = 'Capacity unavailable';
    END IF;
    RETURN NEW;
END;
$$;
CREATE OR REPLACE TRIGGER claim_hold BEFORE INSERT ON booking_holds
    FOR EACH ROW EXECUTE FUNCTION claim_booking_slot();
CREATE OR REPLACE TRIGGER claim_appointment BEFORE INSERT ON appointments
    FOR EACH ROW EXECUTE FUNCTION claim_booking_slot();

CREATE OR REPLACE TRIGGER recheck_appointment BEFORE UPDATE ON appointments
    FOR EACH ROW WHEN (NEW.status NOT IN ('cancelled', 'no_show') AND (OLD.status IN ('cancelled', 'no_show')
        OR (OLD.patient_id, OLD.service, OLD.starts_at, OLD.scheduling_policy_version)
        IS DISTINCT FROM (NEW.patient_id, NEW.service, NEW.starts_at, NEW.scheduling_policy_version)))
    EXECUTE FUNCTION claim_booking_slot();

CREATE INDEX IF NOT EXISTS active_appointment_start ON appointments (starts_at) WHERE status NOT IN ('cancelled', 'no_show');
DROP INDEX IF EXISTS booked_service_slot;

-- Each original appointment may be replaced once. Preserve its booking keys,
-- hold receipt and event history, including when the replacement later moves.
CREATE TABLE IF NOT EXISTS appointment_moves (
    original_id integer PRIMARY KEY REFERENCES appointments(id),
    replacement_id integer NOT NULL UNIQUE REFERENCES appointments(id),
    request_id uuid NOT NULL UNIQUE REFERENCES staff_reception_audit(request_id),
    CHECK (original_id <> replacement_id)
);

-- Keep each contact attempt for follow-up. The clinic supplies the channel
-- and records the outcome; this service does not contact patients.
CREATE TABLE IF NOT EXISTS appointment_notice_attempts (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    appointment_id integer NOT NULL REFERENCES appointments(id),
    request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    instance_id uuid NOT NULL,
    staff_id uuid NOT NULL,
    outcome text NOT NULL CHECK (outcome IN ('contacted', 'retry', 'assisted_contact')),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (instance_id, staff_id, request_key)
);
CREATE INDEX IF NOT EXISTS notice_attempts_by_appointment
    ON appointment_notice_attempts(appointment_id, id DESC);

-- Extend existing installations as well as fresh databases.
ALTER TABLE appointments DROP CONSTRAINT IF EXISTS appointments_status_check,
    ADD CONSTRAINT appointments_status_check CHECK (status IN
        ('scheduled', 'checked_in', 'late', 'handed_off', 'cancelled', 'no_show'));
ALTER TABLE appointment_events DROP CONSTRAINT IF EXISTS appointment_events_status_check,
    ADD CONSTRAINT appointment_events_status_check CHECK (status IN
        ('scheduled', 'checked_in', 'late', 'handed_off', 'cancelled', 'no_show'));
DROP INDEX IF EXISTS booked_patient_slot;
CREATE UNIQUE INDEX booked_patient_slot ON appointments(patient_id, starts_at)
    WHERE status NOT IN ('cancelled', 'no_show');
-- Replace the old partial predicate during upgrades.
DROP INDEX IF EXISTS active_appointment_start;
CREATE INDEX active_appointment_start ON appointments(starts_at)
    WHERE status NOT IN ('cancelled', 'no_show');

-- Append-only operational estimates: zero minutes clears the delay; uncertain
-- means no estimate is available. No patient-facing promise or message is sent.
CREATE TABLE IF NOT EXISTS appointment_delays (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    appointment_id integer NOT NULL REFERENCES appointments(id),
    request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    instance_id uuid NOT NULL,
    staff_id uuid NOT NULL,
    minutes integer NOT NULL CHECK (minutes BETWEEN 0 AND 480),
    uncertain boolean NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK (NOT uncertain OR minutes = 0),
    UNIQUE (instance_id, staff_id, request_key)
);
CREATE INDEX IF NOT EXISTS delays_by_appointment ON appointment_delays(appointment_id, id DESC);

-- Optional preconditions bind snapshot-based follow-up writes to their source.
ALTER TABLE appointment_delays ADD COLUMN IF NOT EXISTS expected_id bigint;
ALTER TABLE appointment_notice_attempts ADD COLUMN IF NOT EXISTS expected_id bigint;
