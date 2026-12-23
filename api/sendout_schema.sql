CREATE TABLE IF NOT EXISTS lab_sendouts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 lab_order_id bigint NOT NULL REFERENCES lab_orders(id),
 external_lab_name text NOT NULL CHECK (btrim(external_lab_name) <> '' AND length(external_lab_name) <= 100),
 tracking_ref text NOT NULL CHECK (length(tracking_ref) <= 60),
 state text NOT NULL DEFAULT 'pending_dispatch' CHECK (state IN ('pending_dispatch','dispatched','result_received')),
 expected_by date NOT NULL,
 dispatched_by uuid REFERENCES staff_accounts(id),
 dispatched_at timestamptz,
 revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
 created_by uuid NOT NULL REFERENCES staff_accounts(id),
 idempotency_key text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 CHECK ((dispatched_by IS NULL) = (state = 'pending_dispatch')),
 CHECK ((dispatched_at IS NULL) = (state = 'pending_dispatch')),
 UNIQUE (created_by, idempotency_key)
);
CREATE TABLE IF NOT EXISTS lab_sendout_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 sendout_id bigint NOT NULL REFERENCES lab_sendouts(id),
 revision integer NOT NULL,
 state text NOT NULL CHECK (state IN ('pending_dispatch','dispatched','result_received')),
 actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (sendout_id, revision)
);
CREATE OR REPLACE TRIGGER immutable_lab_sendout_events BEFORE UPDATE OR DELETE ON lab_sendout_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE TABLE IF NOT EXISTS critical_result_acks (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 lab_order_id bigint NOT NULL REFERENCES lab_orders(id),
 recorded_by uuid NOT NULL REFERENCES staff_accounts(id),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 acknowledged_by uuid REFERENCES staff_accounts(id),
 acknowledged_at timestamptz,
 CHECK ((acknowledged_by IS NULL) = (acknowledged_at IS NULL)),
 CHECK (acknowledged_by IS NULL OR acknowledged_by <> recorded_by)
);
