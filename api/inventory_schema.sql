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

-- A delivery line is physical intake, not approval or available stock.
CREATE TABLE IF NOT EXISTS inventory_receipts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 item_id bigint NOT NULL REFERENCES inventory_items(id),
 supplier text NOT NULL CHECK (length(supplier) BETWEEN 1 AND 120),
 delivery_ref text NOT NULL CHECK (length(delivery_ref) BETWEEN 1 AND 120),
 lot text NOT NULL CHECK (length(lot) BETWEEN 1 AND 120),
 expiry date NOT NULL,
 quantity bigint NOT NULL CHECK (quantity BETWEEN 1 AND 1000000000),
 condition text NOT NULL CHECK (condition IN ('intact','damaged','unknown')),
 actor_staff_id uuid NOT NULL,
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, actor_staff_id, request_key),
 UNIQUE(instance_id, supplier, delivery_ref, item_id, lot)
);
CREATE OR REPLACE TRIGGER immutable_inventory_receipts BEFORE UPDATE OR DELETE ON inventory_receipts
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- The intake ledger records base units in inspection; it cannot make them usable.
CREATE TABLE IF NOT EXISTS inventory_movements (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 receipt_id bigint NOT NULL UNIQUE REFERENCES inventory_receipts(id),
 quantity bigint NOT NULL CHECK (quantity BETWEEN 1 AND 1000000000),
 bucket text NOT NULL CHECK (bucket = 'inspection'),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE TRIGGER immutable_inventory_movements BEFORE UPDATE OR DELETE ON inventory_movements
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
