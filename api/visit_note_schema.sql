-- A signed outpatient visit note. A doctor signs one note for a visit that reception
-- has handed off. A signed note is never edited or deleted, and reception cannot read it.
CREATE TABLE IF NOT EXISTS visit_notes (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 appointment_id integer NOT NULL UNIQUE REFERENCES appointments(id),
 body text NOT NULL CHECK (length(btrim(body)) BETWEEN 1 AND 4000 AND octet_length(body) <= 4000),
 author_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 signed_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, author_staff_id, request_key)
);

CREATE OR REPLACE FUNCTION reject_visit_note_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'A signed visit note cannot be changed';
END;
$$;
CREATE OR REPLACE TRIGGER immutable_visit_notes BEFORE UPDATE OR DELETE ON visit_notes
 FOR EACH ROW EXECUTE FUNCTION reject_visit_note_change();

ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.retire_contact', 'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show',
  'appointment.sensitivity', 'proxy.grant', 'proxy.change', 'proxy.issue_access',
  'task.create', 'task.change', 'notification.record', 'inventory.item.create', 'inventory.receipt.create', 'inventory.item.approve', 'inventory.receipt.inspect', 'inventory.transfer.dispatch', 'inventory.transfer.receive', 'inventory.discrepancy.claim', 'inventory.discrepancy.reclaim', 'inventory.discrepancy.resolve',
  'inventory.quarantine.recall', 'inventory.quarantine.cold_chain_exception', 'inventory.quarantine.released', 'visit_note.signed', 'inventory.catalogue_import', 'patient.registration_review', 'lab.order', 'lab.collect', 'lab.result', 'lab.reject', 'lab.resolve', 'lab.takeover'
 )) NOT VALID;
