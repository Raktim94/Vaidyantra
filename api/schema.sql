CREATE TABLE IF NOT EXISTS demo_instance (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    id uuid NOT NULL DEFAULT gen_random_uuid()
);
INSERT INTO demo_instance (singleton) VALUES (true) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS patients (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    alias text NOT NULL UNIQUE CHECK (alias ~ '^Demo Patient [0-9]{4}$')
);

CREATE TABLE IF NOT EXISTS appointments (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    patient_id integer NOT NULL REFERENCES patients(id),
    service text NOT NULL CHECK (service IN ('general', 'follow-up')),
    starts_at timestamptz NOT NULL,
    status text NOT NULL DEFAULT 'scheduled'
        CHECK (status IN ('scheduled', 'checked_in', 'handed_off', 'cancelled'))
);

CREATE UNIQUE INDEX IF NOT EXISTS booked_patient_slot
    ON appointments (patient_id, starts_at) WHERE status <> 'cancelled';

CREATE TABLE IF NOT EXISTS appointment_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    appointment_id integer NOT NULL REFERENCES appointments(id),
    status text NOT NULL CHECK (status IN ('scheduled', 'checked_in', 'handed_off', 'cancelled')),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- Retain request intent even after cancellation so a delayed retry cannot rebook.
CREATE TABLE IF NOT EXISTS booking_requests (
    request_key text PRIMARY KEY CHECK (length(request_key) BETWEEN 1 AND 128),
    appointment_id integer NOT NULL REFERENCES appointments(id),
    patient_id integer NOT NULL REFERENCES patients(id),
    service text NOT NULL,
    starts_at timestamptz NOT NULL
);

-- Single synthetic installation scope, not a multi-facility policy model.
CREATE TABLE IF NOT EXISTS staff_facility (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    id uuid NOT NULL UNIQUE DEFAULT gen_random_uuid()
);
INSERT INTO staff_facility (singleton) VALUES (true) ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS staff_accounts (
    id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    issuer text NOT NULL CHECK (length(issuer) BETWEEN 1 AND 512),
    subject text NOT NULL CHECK (length(subject) BETWEEN 1 AND 512),
    enabled boolean NOT NULL DEFAULT true,
    UNIQUE (issuer, subject)
);
CREATE TABLE IF NOT EXISTS staff_grants (
    staff_id uuid NOT NULL REFERENCES staff_accounts(id),
    facility_id uuid NOT NULL REFERENCES staff_facility(id),
    role text NOT NULL CHECK (role IN ('receptionist', 'reception_viewer')),
    PRIMARY KEY (staff_id, facility_id)
);
CREATE TABLE IF NOT EXISTS staff_sessions (
    token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
    staff_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    instance_id uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    FOREIGN KEY (staff_id, facility_id) REFERENCES staff_grants(staff_id, facility_id) ON DELETE CASCADE,
    CHECK (expires_at > created_at)
);

-- Existing sessions have no matching generation and require fresh issuance.
ALTER TABLE staff_accounts
    ADD COLUMN IF NOT EXISTS session_generation uuid NOT NULL DEFAULT gen_random_uuid();
ALTER TABLE staff_sessions
    ADD COLUMN IF NOT EXISTS account_generation uuid;
-- A name for colleague pickers. Set by provisioning; the sign-in provider is not yet selected.
ALTER TABLE staff_accounts
    ADD COLUMN IF NOT EXISTS display_name text CHECK (display_name IS NULL OR length(btrim(display_name)) BETWEEN 1 AND 80);

CREATE OR REPLACE FUNCTION rotate_disabled_staff_session_generation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    NEW.session_generation := gen_random_uuid();
    RETURN NEW;
END;
$$;

CREATE OR REPLACE TRIGGER staff_account_disable_rotates_sessions
    BEFORE UPDATE ON staff_accounts
    FOR EACH ROW WHEN (OLD.enabled AND NOT NEW.enabled)
    EXECUTE FUNCTION rotate_disabled_staff_session_generation();

-- Keep the recorded identity and scope after a grant or account is removed.
CREATE TABLE IF NOT EXISTS staff_reception_audit (
    request_id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    staff_id uuid NOT NULL,
    facility_id uuid NOT NULL,
    instance_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    source text NOT NULL DEFAULT 'staff_api' CHECK (source = 'staff_api'),
    action text NOT NULL CHECK (action IN (
        'patient.register', 'appointment.book', 'appointment.checked_in',
        'appointment.handed_off', 'appointment.cancelled'
    )),
    record_id integer NOT NULL CHECK (record_id > 0)
);
