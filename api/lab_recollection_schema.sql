-- Reported sample problems and their recollection follow-up are append-only.
CREATE TABLE IF NOT EXISTS lab_sample_rejections (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 order_id bigint NOT NULL REFERENCES lab_orders(id),
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 owner_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 owner_grant_id uuid NOT NULL,
 previous_status text NOT NULL CHECK (previous_status IN ('ordered','collected')),
 previous_collected_by uuid REFERENCES staff_accounts(id),
 previous_collected_at timestamptz,
 CHECK ((previous_status='ordered' AND previous_collected_by IS NULL AND previous_collected_at IS NULL) OR (previous_status='collected' AND previous_collected_by IS NOT NULL AND previous_collected_at IS NOT NULL)),
 reason text NOT NULL CHECK (reason IN ('wrong_label','wrong_container','insufficient_volume','delayed_transport','other')),
 note text NOT NULL CHECK (length(btrim(note)) BETWEEN 1 AND 500 AND octet_length(note) <= 500),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (instance_id, owner_staff_id, request_key)
);
CREATE INDEX IF NOT EXISTS lab_sample_rejections_order ON lab_sample_rejections(order_id,id DESC);
CREATE TABLE IF NOT EXISTS lab_recollection_resolutions (
 rejection_id bigint PRIMARY KEY REFERENCES lab_sample_rejections(id),
 actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 actor_grant_id uuid NOT NULL,
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 note text NOT NULL CHECK (length(btrim(note)) BETWEEN 1 AND 500 AND octet_length(note) <= 500),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (instance_id, actor_staff_id, request_key)
);
CREATE TABLE IF NOT EXISTS lab_recollection_takeovers (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 rejection_id bigint NOT NULL REFERENCES lab_sample_rejections(id),
 actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 actor_grant_id uuid NOT NULL,
 previous_owner_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 note text NOT NULL CHECK (length(btrim(note)) BETWEEN 1 AND 500 AND octet_length(note) <= 500),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (instance_id, actor_staff_id, request_key)
);
CREATE INDEX IF NOT EXISTS lab_recollection_takeovers_rejection ON lab_recollection_takeovers(rejection_id,id DESC);
CREATE OR REPLACE FUNCTION reject_lab_recollection_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Laboratory rejection and recollection history is immutable'; END;
$$;
CREATE OR REPLACE TRIGGER immutable_lab_sample_rejections BEFORE UPDATE OR DELETE ON lab_sample_rejections FOR EACH ROW EXECUTE FUNCTION reject_lab_recollection_change();
CREATE OR REPLACE TRIGGER immutable_lab_recollection_resolutions BEFORE UPDATE OR DELETE ON lab_recollection_resolutions FOR EACH ROW EXECUTE FUNCTION reject_lab_recollection_change();
CREATE OR REPLACE TRIGGER immutable_lab_recollection_takeovers BEFORE UPDATE OR DELETE ON lab_recollection_takeovers FOR EACH ROW EXECUTE FUNCTION reject_lab_recollection_change();
