-- Caregiver (proxy) access. A grant is verified by staff against evidence and is
-- bound to one patient, relationship, scope list, expiry and version. A phone
-- number never creates or widens a grant.
ALTER TABLE appointments ADD COLUMN IF NOT EXISTS sensitive boolean NOT NULL DEFAULT false;
CREATE TABLE IF NOT EXISTS proxy_grants (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 patient_id integer NOT NULL REFERENCES patients(id),
 caregiver_ref text NOT NULL CHECK (caregiver_ref ~ '^Demo Caregiver [0-9]{4}$'),
 relationship text NOT NULL CHECK (relationship IN ('parent','guardian','spouse','adult_child','other_authorised')),
 scopes text[] NOT NULL CHECK (cardinality(scopes) BETWEEN 1 AND 2 AND scopes <@ ARRAY['appointments','appointment_events']::text[]),
 verification_method text NOT NULL CHECK (verification_method IN ('identity_document','court_order','signed_consent','facility_record')),
 verification_reference text NOT NULL CHECK (length(verification_reference) BETWEEN 1 AND 200),
 granted_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL,
 version integer NOT NULL DEFAULT 1,
 suspended boolean NOT NULL DEFAULT false,
 revoked_at timestamptz,
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 UNIQUE(instance_id,staff_id,request_key),
 CHECK (expires_at > granted_at)
);
CREATE UNIQUE INDEX IF NOT EXISTS proxy_grants_one_live ON proxy_grants(patient_id,caregiver_ref) WHERE revoked_at IS NULL;
-- Only suspension, revocation and the version counter may change; every change bumps the version.
CREATE OR REPLACE FUNCTION guard_proxy_grant_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'Proxy grants are retained'; END IF;
 IF OLD.revoked_at IS NOT NULL THEN RAISE EXCEPTION 'A revoked proxy grant cannot change'; END IF;
 IF (OLD.id,OLD.patient_id,OLD.caregiver_ref,OLD.relationship,OLD.scopes,OLD.verification_method,OLD.verification_reference,OLD.granted_at,OLD.expires_at,OLD.staff_id,OLD.instance_id,OLD.request_key)
  IS DISTINCT FROM (NEW.id,NEW.patient_id,NEW.caregiver_ref,NEW.relationship,NEW.scopes,NEW.verification_method,NEW.verification_reference,NEW.granted_at,NEW.expires_at,NEW.staff_id,NEW.instance_id,NEW.request_key)
  OR NEW.version <> OLD.version + 1 THEN
  RAISE EXCEPTION 'Proxy grant terms are immutable';
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER guard_proxy_grants BEFORE UPDATE OR DELETE ON proxy_grants
 FOR EACH ROW EXECUTE FUNCTION guard_proxy_grant_change();
CREATE TABLE IF NOT EXISTS proxy_grant_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 grant_id bigint NOT NULL REFERENCES proxy_grants(id),
 version integer NOT NULL,
 action text NOT NULL CHECK (action IN ('granted','suspended','reinstated','revoked')),
 reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key),
 UNIQUE(grant_id,version)
);
CREATE OR REPLACE TRIGGER immutable_proxy_grant_events BEFORE UPDATE OR DELETE ON proxy_grant_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
-- Short-lived bearer credentials bound to a grant version and one scope. Only a hash is stored.
CREATE TABLE IF NOT EXISTS proxy_access_tokens (
 token_hash bytea PRIMARY KEY CHECK (octet_length(token_hash) = 32),
 grant_id bigint NOT NULL REFERENCES proxy_grants(id),
 grant_version integer NOT NULL,
 scope text NOT NULL CHECK (scope IN ('appointments','appointment_events')),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 issued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz NOT NULL,
 CHECK (expires_at > issued_at)
);
CREATE INDEX IF NOT EXISTS proxy_access_tokens_by_grant ON proxy_access_tokens(grant_id);
ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show',
  'appointment.sensitivity', 'proxy.grant', 'proxy.change', 'proxy.issue_access',
  'task.create', 'task.change', 'notification.record'
 )) NOT VALID;
