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

-- Catalogue approval is an operational stores decision, not clinical validation.
CREATE TABLE IF NOT EXISTS inventory_item_approvals (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 item_id bigint NOT NULL UNIQUE REFERENCES inventory_items(id),
 actor_staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, actor_staff_id, request_key)
);
CREATE OR REPLACE TRIGGER immutable_inventory_item_approvals BEFORE UPDATE OR DELETE ON inventory_item_approvals
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- One inspection accounts for every physically received base unit.
CREATE TABLE IF NOT EXISTS inventory_inspections (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 receipt_id bigint NOT NULL UNIQUE REFERENCES inventory_receipts(id),
 accepted bigint NOT NULL CHECK (accepted >= 0),
 quarantined bigint NOT NULL CHECK (quarantined >= 0),
 rejected bigint NOT NULL CHECK (rejected >= 0),
 note text NOT NULL CHECK (length(note) BETWEEN 1 AND 500),
 actor_staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, actor_staff_id, request_key)
);
CREATE OR REPLACE TRIGGER immutable_inventory_inspections BEFORE UPDATE OR DELETE ON inventory_inspections
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

CREATE OR REPLACE FUNCTION validate_inventory_inspection() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE receipt inventory_receipts%ROWTYPE;
BEGIN
 SELECT * INTO receipt FROM inventory_receipts WHERE id=NEW.receipt_id AND instance_id=NEW.instance_id;
 IF NOT FOUND OR NEW.accepted + NEW.quarantined + NEW.rejected <> receipt.quantity THEN
  RAISE EXCEPTION 'Inspection must account for the receipt' USING ERRCODE='23514';
 END IF;
 IF NEW.accepted > 0 AND (receipt.condition <> 'intact' OR receipt.expiry < (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date OR NOT EXISTS (SELECT 1 FROM inventory_item_approvals WHERE item_id=receipt.item_id AND instance_id=receipt.instance_id)) THEN
  RAISE EXCEPTION 'Receipt is not eligible for acceptance' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$;
CREATE OR REPLACE TRIGGER validate_inventory_inspection_insert BEFORE INSERT ON inventory_inspections
 FOR EACH ROW EXECUTE FUNCTION validate_inventory_inspection();

-- Each dispatch reserves inspected stock from central stores for one destination.
CREATE TABLE IF NOT EXISTS inventory_dispatches (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 receipt_id bigint NOT NULL REFERENCES inventory_receipts(id),
 destination text NOT NULL CHECK (length(destination) BETWEEN 1 AND 120),
 quantity bigint NOT NULL CHECK (quantity BETWEEN 1 AND 1000000000),
 actor_staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, actor_staff_id, request_key)
);
CREATE OR REPLACE TRIGGER immutable_inventory_dispatches BEFORE UPDATE OR DELETE ON inventory_dispatches
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE TABLE IF NOT EXISTS inventory_transfer_receipts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 dispatch_id bigint NOT NULL UNIQUE REFERENCES inventory_dispatches(id),
 quantity bigint NOT NULL CHECK (quantity BETWEEN 0 AND 1000000000),
 actor_staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, actor_staff_id, request_key)
);
CREATE OR REPLACE TRIGGER immutable_inventory_transfer_receipts BEFORE UPDATE OR DELETE ON inventory_transfer_receipts
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE TABLE IF NOT EXISTS inventory_discrepancies (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 transfer_receipt_id bigint NOT NULL UNIQUE REFERENCES inventory_transfer_receipts(id),
 missing_quantity bigint NOT NULL CHECK (missing_quantity > 0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE TRIGGER immutable_inventory_discrepancies BEFORE UPDATE OR DELETE ON inventory_discrepancies
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- Follow-up is an immutable, attributed claim and a separate documented closure.
-- A closure records an investigation outcome; it does not restore stock.
CREATE TABLE IF NOT EXISTS inventory_discrepancy_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 discrepancy_id bigint NOT NULL REFERENCES inventory_discrepancies(id),
 action text NOT NULL CHECK (action IN ('claim','resolve')),
 note text NOT NULL CHECK (length(note) BETWEEN 1 AND 500),
 actor_staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, actor_staff_id, request_key),
 UNIQUE(discrepancy_id, action)
);
CREATE OR REPLACE TRIGGER immutable_inventory_discrepancy_events BEFORE UPDATE OR DELETE ON inventory_discrepancy_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
