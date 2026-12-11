-- Synthetic catalogue entries identify items; they do not create usable stock.
CREATE TABLE IF NOT EXISTS inventory_items (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 name text NOT NULL CHECK (length(name) BETWEEN 1 AND 160),
 form text NOT NULL CHECK (length(form) BETWEEN 1 AND 80),
 strength text NOT NULL CHECK (length(strength) BETWEEN 1 AND 80),
 base_unit text NOT NULL CHECK (length(base_unit) BETWEEN 1 AND 40),
 actor_staff_id uuid NOT NULL,
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (instance_id, actor_staff_id, request_key)
);
CREATE OR REPLACE TRIGGER immutable_inventory_items BEFORE UPDATE OR DELETE ON inventory_items
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
