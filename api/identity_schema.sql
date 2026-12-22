ALTER TABLE patients ADD COLUMN IF NOT EXISTS birth_date date;
CREATE TABLE IF NOT EXISTS patient_amendments (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 patient_id integer NOT NULL REFERENCES patients(id),
 field text NOT NULL CHECK (field IN ('birth_date')),
 prior_value text,
 new_value text NOT NULL CHECK (length(new_value) BETWEEN 1 AND 64),
 reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key)
);
CREATE INDEX IF NOT EXISTS patient_amendments_by_patient ON patient_amendments(patient_id,id);
CREATE OR REPLACE TRIGGER immutable_patient_amendments BEFORE UPDATE OR DELETE ON patient_amendments
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show'
 )) NOT VALID;
ALTER TABLE patients ADD COLUMN IF NOT EXISTS full_name text CHECK (full_name IS NULL OR length(full_name) BETWEEN 1 AND 120);
CREATE INDEX IF NOT EXISTS patients_by_normalized_name ON patients ((lower(regexp_replace(btrim(full_name),'\s+',' ','g')))) WHERE full_name IS NOT NULL;
CREATE TABLE IF NOT EXISTS patient_contacts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 patient_id integer NOT NULL REFERENCES patients(id),
 kind text NOT NULL CHECK (kind IN ('phone')),
 value text NOT NULL CHECK (value ~ '^\+?[0-9]{7,15}$'),
 relationship text NOT NULL CHECK (relationship IN ('self','parent','guardian','spouse','child','other')),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key),
 UNIQUE(patient_id,kind,value)
);
CREATE INDEX IF NOT EXISTS patient_contacts_by_value ON patient_contacts(kind,value);
CREATE OR REPLACE TRIGGER immutable_patient_contacts BEFORE UPDATE OR DELETE ON patient_contacts
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
ALTER TABLE patients ADD COLUMN IF NOT EXISTS is_temporary boolean NOT NULL DEFAULT false;
-- Reconciliation links a temporary chart to the real one. No clinical or booking
-- record is rewritten, so history, capacity and overlap checks are untouched.
CREATE TABLE IF NOT EXISTS patient_reconciliations (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 temporary_patient_id integer NOT NULL UNIQUE REFERENCES patients(id),
 target_patient_id integer NOT NULL REFERENCES patients(id) CHECK (target_patient_id <> temporary_patient_id),
 reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key)
);
-- Historical links predate explicit steward attestation; NULL means unknown.
ALTER TABLE patient_reconciliations ADD COLUMN IF NOT EXISTS identity_reviewed_at timestamptz;
CREATE INDEX IF NOT EXISTS patient_reconciliations_by_target ON patient_reconciliations(target_patient_id);
CREATE OR REPLACE TRIGGER immutable_patient_reconciliations BEFORE UPDATE OR DELETE ON patient_reconciliations
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE OR REPLACE FUNCTION reject_superseded_patient_booking() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 -- Reconciliation takes an UPDATE lock on both patient rows. Acquire a
 -- conflicting lock before checking the link so that a concurrent booking
 -- cannot pass this check while reconciliation is committing.
 PERFORM 1 FROM patients WHERE id = NEW.patient_id FOR KEY SHARE;
 IF EXISTS (SELECT FROM patient_reconciliations WHERE temporary_patient_id = NEW.patient_id) THEN
  RAISE EXCEPTION USING ERRCODE = 'VH002', MESSAGE = 'Patient chart was reconciled';
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER a_reject_superseded_appointment BEFORE INSERT ON appointments
 FOR EACH ROW EXECUTE FUNCTION reject_superseded_patient_booking();
CREATE OR REPLACE TRIGGER a_reject_superseded_hold BEFORE INSERT ON booking_holds
 FOR EACH ROW EXECUTE FUNCTION reject_superseded_patient_booking();

-- Staff registration retries are bound to the actor and database instance.
CREATE TABLE IF NOT EXISTS patient_registration_requests (
 instance_id uuid NOT NULL,
 staff_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 payload_hash text NOT NULL,
 patient_id integer NOT NULL REFERENCES patients(id),
 PRIMARY KEY(instance_id,staff_id,request_key)
);
ALTER TABLE patient_registration_requests ADD COLUMN IF NOT EXISTS distinct_reason text
 CHECK (distinct_reason IS NULL OR length(btrim(distinct_reason)) BETWEEN 1 AND 500);
-- Null on older registrations: their reviewed candidates and time are unknown.
ALTER TABLE patient_registration_requests ADD COLUMN IF NOT EXISTS reviewed_patient_ids integer[];
ALTER TABLE patient_registration_requests ADD COLUMN IF NOT EXISTS reviewed_at timestamptz;
CREATE OR REPLACE TRIGGER immutable_patient_registration_requests BEFORE UPDATE OR DELETE ON patient_registration_requests
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- A steward's subsequent decision is separate from the registration attestation.
CREATE TABLE IF NOT EXISTS patient_registration_steward_reviews (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 patient_id integer NOT NULL UNIQUE REFERENCES patients(id),
 decision text NOT NULL CHECK (decision IN ('distinct', 'needs_investigation')),
 reason text NOT NULL CHECK (length(btrim(reason)) BETWEEN 1 AND 500 AND octet_length(reason) <= 500),
 staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id, staff_id, request_key)
);
CREATE OR REPLACE TRIGGER immutable_registration_steward_reviews BEFORE UPDATE OR DELETE ON patient_registration_steward_reviews
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
