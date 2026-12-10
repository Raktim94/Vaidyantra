-- A declared clinician absence is the durable reason behind an affected-bookings
-- worklist. It records who declared it and why; it never cancels or moves a booking.
CREATE TABLE IF NOT EXISTS provider_absences (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 provider text NOT NULL CHECK (provider ~ '^[a-zA-Z0-9_-]{1,128}$'),
 absence_date date NOT NULL,
 reason text NOT NULL CHECK (reason IN ('sick','leave','training','other')),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 declared_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key),
 UNIQUE(instance_id,provider,absence_date)
);
CREATE OR REPLACE TRIGGER immutable_provider_absences BEFORE UPDATE OR DELETE ON provider_absences
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
ALTER TABLE reception_message_templates DROP CONSTRAINT IF EXISTS reception_message_templates_purpose_check,
 ADD CONSTRAINT reception_message_templates_purpose_check CHECK (purpose IN ('preparation','delay','absence'));
ALTER TABLE reception_message_drafts ADD COLUMN IF NOT EXISTS absence_id bigint REFERENCES provider_absences(id);
