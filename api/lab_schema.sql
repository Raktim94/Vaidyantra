-- Lab results are visible only to doctors and laboratory staff.
ALTER TABLE staff_grants DROP CONSTRAINT IF EXISTS staff_grants_role_check,
 ADD CONSTRAINT staff_grants_role_check CHECK (role IN ('receptionist','reception_viewer','scheduling_admin','identity_steward','stores_manager','stores_viewer','doctor','facility_admin','lab_technician')) NOT VALID;

CREATE TABLE IF NOT EXISTS lab_orders (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 appointment_id integer NOT NULL REFERENCES appointments(id),
 test_code text NOT NULL CHECK (test_code IN ('cbc','glucose','urinalysis')),
 status text NOT NULL DEFAULT 'ordered' CHECK (status IN ('ordered','collected','resulted')),
 result text,
 ordered_by uuid NOT NULL REFERENCES staff_accounts(id),
 ordered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 collected_by uuid REFERENCES staff_accounts(id), collected_at timestamptz,
 resulted_by uuid REFERENCES staff_accounts(id), resulted_at timestamptz,
 CHECK ((status='ordered' AND collected_by IS NULL AND collected_at IS NULL AND resulted_by IS NULL AND resulted_at IS NULL AND result IS NULL)
  OR (status='collected' AND collected_by IS NOT NULL AND collected_at IS NOT NULL AND resulted_by IS NULL AND resulted_at IS NULL AND result IS NULL)
  OR (status='resulted' AND collected_by IS NOT NULL AND collected_at IS NOT NULL AND resulted_by IS NOT NULL AND resulted_at IS NOT NULL AND result IS NOT NULL AND length(btrim(result)) BETWEEN 1 AND 2000 AND octet_length(result) <= 2000))
);

-- Older orders remain unassigned and are visible to unassigned laboratory staff.
ALTER TABLE lab_orders ADD COLUMN IF NOT EXISTS lab_department_id bigint REFERENCES facility_departments(id);
CREATE INDEX IF NOT EXISTS lab_orders_department_status ON lab_orders(lab_department_id, status, ordered_at);

ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.retire_contact', 'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show',
  'appointment.sensitivity', 'proxy.grant', 'proxy.change', 'proxy.issue_access',
  'task.create', 'task.change', 'notification.record', 'inventory.item.create', 'inventory.receipt.create', 'inventory.item.approve', 'inventory.receipt.inspect', 'inventory.transfer.dispatch', 'inventory.transfer.receive', 'inventory.discrepancy.claim', 'inventory.discrepancy.reclaim', 'inventory.discrepancy.resolve',
  'visit_note.signed', 'inventory.catalogue_import', 'patient.registration_review', 'lab.order', 'lab.collect', 'lab.result', 'lab.reject', 'lab.resolve', 'lab.takeover'
 )) NOT VALID;
