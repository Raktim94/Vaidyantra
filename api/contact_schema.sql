-- A contact row is never edited. Removing or replacing a number appends one
-- immutable event; the number and who recorded it stay on record. Only a number
-- with no event is current, so lookup and the screen ignore retired numbers.
CREATE TABLE IF NOT EXISTS patient_contact_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 contact_id bigint NOT NULL UNIQUE REFERENCES patient_contacts(id),
 kind text NOT NULL CHECK (kind IN ('removed','replaced')),
 replacement_contact_id bigint REFERENCES patient_contacts(id),
 reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 500),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key),
 CHECK ((kind='replaced') = (replacement_contact_id IS NOT NULL))
);
CREATE OR REPLACE TRIGGER immutable_patient_contact_events BEFORE UPDATE OR DELETE ON patient_contact_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
-- The same number can be recorded again after it was retired, but a patient has
-- at most one current row per number.
ALTER TABLE patient_contacts DROP CONSTRAINT IF EXISTS patient_contacts_patient_id_kind_value_key;
CREATE OR REPLACE FUNCTION reject_second_current_contact() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('contact:' || NEW.patient_id::text || ':' || NEW.kind || ':' || NEW.value));
    IF EXISTS (SELECT 1 FROM patient_contacts c WHERE c.patient_id=NEW.patient_id AND c.kind=NEW.kind AND c.value=NEW.value
        AND NOT EXISTS (SELECT 1 FROM patient_contact_events e WHERE e.contact_id=c.id)) THEN
        RAISE EXCEPTION 'This patient already has that number' USING ERRCODE='unique_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE OR REPLACE TRIGGER one_current_contact BEFORE INSERT ON patient_contacts
 FOR EACH ROW EXECUTE FUNCTION reject_second_current_contact();

ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.retire_contact', 'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show',
  'appointment.sensitivity', 'proxy.grant', 'proxy.change', 'proxy.issue_access',
  'task.create', 'task.change', 'notification.record', 'inventory.item.create', 'inventory.receipt.create', 'inventory.item.approve', 'inventory.receipt.inspect', 'inventory.transfer.dispatch', 'inventory.transfer.receive', 'inventory.discrepancy.claim', 'inventory.discrepancy.reclaim', 'inventory.discrepancy.resolve'
 )) NOT VALID;
