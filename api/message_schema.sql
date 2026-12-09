CREATE TABLE IF NOT EXISTS reception_message_templates (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 purpose text NOT NULL CHECK (purpose IN ('preparation','delay')),
 body text NOT NULL CHECK (length(body) BETWEEN 1 AND 1000),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 published_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key)
);
CREATE TABLE IF NOT EXISTS reception_message_drafts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 appointment_id integer NOT NULL REFERENCES appointments(id),
 template_id bigint NOT NULL REFERENCES reception_message_templates(id),
 delay_id bigint REFERENCES appointment_delays(id),
 content text NOT NULL CHECK (length(content) BETWEEN 1 AND 2000),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key)
);
CREATE OR REPLACE TRIGGER immutable_reception_message_templates BEFORE UPDATE OR DELETE ON reception_message_templates
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE OR REPLACE TRIGGER immutable_reception_message_drafts BEFORE UPDATE OR DELETE ON reception_message_drafts
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
