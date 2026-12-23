-- Purchase requests remain separate from physical receipts and invoices.
CREATE TABLE IF NOT EXISTS purchase_requests (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 requester_staff_id uuid NOT NULL,
 facility_id uuid NOT NULL REFERENCES staff_facility(id),
 instance_id uuid NOT NULL,
 supplier_name text NOT NULL CHECK (length(supplier_name) BETWEEN 1 AND 120),
 state text NOT NULL DEFAULT 'requested' CHECK (state IN ('requested','approved','rejected','ordered','received_linked')),
 revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
 idempotency_key text NOT NULL CHECK (length(idempotency_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (requester_staff_id, idempotency_key),
 UNIQUE (id, facility_id)
);

CREATE TABLE IF NOT EXISTS purchase_request_lines (
 request_id bigint NOT NULL,
 item_id bigint NOT NULL,
 facility_id uuid NOT NULL REFERENCES staff_facility(id),
 quantity integer NOT NULL CHECK (quantity > 0),
 PRIMARY KEY (request_id, item_id),
 FOREIGN KEY (request_id, facility_id) REFERENCES purchase_requests(id, facility_id),
 FOREIGN KEY (item_id, facility_id) REFERENCES inventory_items(id, facility_id)
);

CREATE TABLE IF NOT EXISTS purchase_request_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 request_id bigint NOT NULL,
 facility_id uuid NOT NULL REFERENCES staff_facility(id),
 actor_staff_id uuid NOT NULL,
 action text NOT NULL CHECK (action IN ('requested','approved','rejected','ordered','received_linked')),
 note text NOT NULL DEFAULT '' CHECK (length(note) <= 300),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY (request_id, facility_id) REFERENCES purchase_requests(id, facility_id)
);
CREATE OR REPLACE TRIGGER immutable_purchase_request_events BEFORE UPDATE OR DELETE ON purchase_request_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- Final audit action reset; earlier resets must remain NOT VALID on reapplication.
ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.retire_contact', 'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show',
  'appointment.sensitivity', 'proxy.grant', 'proxy.change', 'proxy.issue_access',
  'task.create', 'task.change', 'notification.record', 'inventory.item.create', 'inventory.receipt.create', 'inventory.item.approve', 'inventory.receipt.inspect', 'inventory.transfer.dispatch', 'inventory.transfer.receive', 'inventory.discrepancy.claim', 'inventory.discrepancy.reclaim', 'inventory.discrepancy.resolve',
  'visit_note.signed', 'inventory.catalogue_import', 'patient.registration_review', 'lab.order', 'lab.collect', 'lab.result', 'lab.reject', 'lab.resolve', 'lab.takeover', 'procurement.request.create', 'procurement.request.approve', 'procurement.request.reject', 'procurement.request.order'
 )) NOT VALID;
