CREATE TABLE IF NOT EXISTS batch_quarantine_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 receipt_id bigint NOT NULL,
 facility_id uuid NOT NULL REFERENCES staff_facility(id),
 instance_id uuid NOT NULL,
 actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 kind text NOT NULL CHECK (kind IN ('recall','cold_chain_exception','released')),
 note text NOT NULL CHECK (length(btrim(note)) BETWEEN 1 AND 300 AND octet_length(note) <= 300),
 request_key text NOT NULL UNIQUE CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY (receipt_id, facility_id) REFERENCES inventory_receipts(id, facility_id)
);
CREATE INDEX IF NOT EXISTS batch_quarantine_events_latest ON batch_quarantine_events(receipt_id, id DESC);
CREATE OR REPLACE TRIGGER immutable_batch_quarantine_events BEFORE UPDATE OR DELETE ON batch_quarantine_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
