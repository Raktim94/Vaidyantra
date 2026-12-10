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

-- A declaration is never edited. A mistaken one is withdrawn, or the clinician's
-- early return is recorded, as one immutable event; the declaration stays on record.
CREATE TABLE IF NOT EXISTS provider_absence_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 absence_id bigint NOT NULL UNIQUE REFERENCES provider_absences(id),
 kind text NOT NULL CHECK (kind IN ('withdrawn','returned')),
 note text NOT NULL CHECK (length(btrim(note)) BETWEEN 1 AND 500),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key)
);
CREATE OR REPLACE TRIGGER immutable_provider_absence_events BEFORE UPDATE OR DELETE ON provider_absence_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
-- Only one declaration can be in effect per provider and date. A withdrawn or ended
-- declaration frees the slot so the correct one can be declared.
ALTER TABLE provider_absences DROP CONSTRAINT IF EXISTS provider_absences_instance_id_provider_absence_date_key;
CREATE OR REPLACE FUNCTION reject_second_active_absence() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    PERFORM pg_advisory_xact_lock(hashtext('absence:' || NEW.instance_id::text || ':' || NEW.provider || ':' || NEW.absence_date::text));
    IF EXISTS (SELECT 1 FROM provider_absences p WHERE p.instance_id=NEW.instance_id AND p.provider=NEW.provider
        AND p.absence_date=NEW.absence_date AND NOT EXISTS (SELECT 1 FROM provider_absence_events e WHERE e.absence_id=p.id)) THEN
        RAISE EXCEPTION 'An absence is already in effect for this provider and date' USING ERRCODE='unique_violation';
    END IF;
    RETURN NEW;
END;
$$;
CREATE OR REPLACE TRIGGER one_active_absence BEFORE INSERT ON provider_absences
 FOR EACH ROW EXECUTE FUNCTION reject_second_active_absence();
