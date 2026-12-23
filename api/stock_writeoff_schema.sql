CREATE TABLE IF NOT EXISTS stock_writeoff_requests (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 receipt_id bigint NOT NULL,
 facility_id uuid NOT NULL,
 instance_id uuid NOT NULL,
 quantity bigint NOT NULL CHECK (quantity > 0),
 reason text NOT NULL CHECK (reason IN ('expired','damaged','recalled','cold_chain','other')),
 note text NOT NULL CHECK (length(note) <= 300),
 requested_by uuid NOT NULL REFERENCES staff_accounts(id),
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY (receipt_id,facility_id) REFERENCES inventory_receipts(id,facility_id),
 UNIQUE (facility_id,instance_id,request_key),
 UNIQUE (id,facility_id,instance_id,receipt_id,quantity,reason,note,requested_by)
);
CREATE OR REPLACE TRIGGER immutable_stock_writeoff_requests BEFORE UPDATE OR DELETE ON stock_writeoff_requests
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

CREATE TABLE IF NOT EXISTS stock_writeoffs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 request_id bigint NOT NULL UNIQUE,
 receipt_id bigint NOT NULL,
 facility_id uuid NOT NULL,
 instance_id uuid NOT NULL,
 quantity bigint NOT NULL CHECK (quantity > 0),
 reason text NOT NULL CHECK (reason IN ('expired','damaged','recalled','cold_chain','other')),
 note text NOT NULL CHECK (length(note) <= 300),
 requested_by uuid NOT NULL REFERENCES staff_accounts(id),
 approved_by uuid NOT NULL REFERENCES staff_accounts(id) CHECK (approved_by <> requested_by),
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (facility_id,instance_id,request_key),
 FOREIGN KEY (request_id,facility_id,instance_id,receipt_id,quantity,reason,note,requested_by)
 REFERENCES stock_writeoff_requests(id,facility_id,instance_id,receipt_id,quantity,reason,note,requested_by)
);
CREATE INDEX IF NOT EXISTS stock_writeoffs_receipt ON stock_writeoffs(receipt_id);
CREATE OR REPLACE TRIGGER immutable_stock_writeoffs BEFORE UPDATE OR DELETE ON stock_writeoffs
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- Expiry and recall block transfers but do not remove units from central stores.
CREATE OR REPLACE VIEW inventory_batch_balances AS
 SELECT r.id AS receipt_id,r.facility_id,r.instance_id,
 COALESCE(i.accepted,0)-w.units-COALESCE((SELECT sum(d.quantity) FROM inventory_dispatches d WHERE d.receipt_id=r.id),0) AS central,
 r.quantity-COALESCE(i.rejected,0)-w.units-COALESCE((SELECT sum(d.quantity-t.quantity)
   FROM inventory_dispatches d JOIN inventory_transfer_receipts t ON t.dispatch_id=d.id WHERE d.receipt_id=r.id),0) AS physical,
 r.expiry < (clock_timestamp() AT TIME ZONE 'Asia/Kolkata')::date AS expired,
 COALESCE((SELECT q.kind <> 'released' FROM batch_quarantine_events q WHERE q.receipt_id=r.id ORDER BY q.id DESC LIMIT 1),false) AS quarantined
 FROM inventory_receipts r LEFT JOIN inventory_inspections i ON i.receipt_id=r.id
 CROSS JOIN LATERAL (SELECT COALESCE(sum(quantity),0) AS units FROM stock_writeoffs WHERE receipt_id=r.id) w;
