CREATE TABLE IF NOT EXISTS incidents (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, instance_id uuid NOT NULL,
 kind text NOT NULL CHECK (kind IN ('incident','complaint')),
 summary text NOT NULL CHECK (length(btrim(summary)) BETWEEN 1 AND 200),
 severity text NOT NULL CHECK (severity IN ('low','medium','high')),
 state text NOT NULL CHECK (state IN ('reported','under_review','action_assigned','action_done','verified','closed')),
 owner_staff_id uuid NOT NULL REFERENCES staff_accounts(id), created_by uuid NOT NULL REFERENCES staff_accounts(id),
 assigned_to uuid REFERENCES staff_accounts(id), due_date date, done_note text NOT NULL DEFAULT '', done_by uuid REFERENCES staff_accounts(id),
 revision integer NOT NULL DEFAULT 1 CHECK (revision > 0), request_key text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,created_by,request_key)
);
CREATE TABLE IF NOT EXISTS incident_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, incident_id bigint NOT NULL REFERENCES incidents(id),
 revision integer NOT NULL, state text NOT NULL, actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 assigned_to uuid REFERENCES staff_accounts(id), due_date date, done_note text NOT NULL DEFAULT '',
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), UNIQUE(incident_id,revision)
);
CREATE OR REPLACE TRIGGER immutable_incident_events BEFORE UPDATE OR DELETE ON incident_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
