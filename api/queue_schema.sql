-- An installation must publish an outpatient policy before admitting visits.
-- This operational queue has no payment fields or clinical triage categories.
CREATE TABLE IF NOT EXISTS outpatient_queue_policies (
    version integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    allow_expedited boolean NOT NULL,
    reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 200),
    staff_id uuid NOT NULL,
    instance_id uuid NOT NULL,
    request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    published_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (instance_id, staff_id, request_key)
);
CREATE TABLE IF NOT EXISTS outpatient_queue_entries (
    appointment_id integer PRIMARY KEY REFERENCES appointments(id),
    ticket uuid NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    entered_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE IF NOT EXISTS outpatient_queue_actions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    appointment_id integer NOT NULL REFERENCES appointments(id),
    policy_version integer NOT NULL REFERENCES outpatient_queue_policies(version),
    entry_kind text NOT NULL CHECK (entry_kind IN ('scheduled', 'walk_in')),
    priority text NOT NULL CHECK (priority IN ('routine', 'expedited')),
    reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 200),
    staff_id uuid NOT NULL,
    instance_id uuid NOT NULL,
    request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    UNIQUE (instance_id, staff_id, request_key)
);
CREATE INDEX IF NOT EXISTS outpatient_actions_by_appointment ON outpatient_queue_actions(appointment_id,id DESC);
CREATE OR REPLACE FUNCTION reject_queue_record_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Queue history is immutable';
END;
$$;
CREATE OR REPLACE TRIGGER immutable_outpatient_policy BEFORE UPDATE OR DELETE ON outpatient_queue_policies
    FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE OR REPLACE TRIGGER immutable_outpatient_actions BEFORE UPDATE OR DELETE ON outpatient_queue_actions
    FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

ALTER TABLE outpatient_queue_actions ADD COLUMN IF NOT EXISTS expected_id bigint;
