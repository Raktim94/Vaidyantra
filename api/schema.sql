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

CREATE UNIQUE INDEX IF NOT EXISTS booked_service_slot
    ON appointments (service, starts_at) WHERE status <> 'cancelled';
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
