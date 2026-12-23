CREATE TABLE IF NOT EXISTS service_requests (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id uuid NOT NULL, kind text NOT NULL CHECK (kind IN ('diet','linen','transport')),
 subject text NOT NULL CHECK (length(subject) BETWEEN 1 AND 100),
 priority text NOT NULL CHECK (priority IN ('routine','urgent')),
 note text NOT NULL DEFAULT '' CHECK (length(note) <= 200),
 contaminated boolean NOT NULL DEFAULT false CHECK (kind = 'linen' OR NOT contaminated),
 state text NOT NULL, owner_staff_id uuid NOT NULL, created_by uuid NOT NULL,
 revision integer NOT NULL DEFAULT 1 CHECK (revision > 0), request_key text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(), updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,created_by,request_key),
 CHECK ((kind='diet' AND state IN ('ordered','prepared','delivered')) OR
        (kind='linen' AND state IN ('soiled_collected','at_laundry','clean_returned')) OR
        (kind='transport' AND state IN ('requested','accepted','picked_up','delivered','cancelled')))
);
CREATE TABLE IF NOT EXISTS service_request_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 request_id bigint NOT NULL REFERENCES service_requests(id), revision integer NOT NULL,
 state text NOT NULL, actor_staff_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(request_id,revision)
);
CREATE OR REPLACE TRIGGER immutable_service_request_events BEFORE UPDATE OR DELETE ON service_request_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE TABLE IF NOT EXISTS service_request_audit (
 request_id uuid PRIMARY KEY DEFAULT gen_random_uuid(), staff_id uuid NOT NULL,
 facility_id uuid NOT NULL, instance_id uuid NOT NULL, grant_id uuid NOT NULL,
 action text NOT NULL CHECK (action IN ('service_request.create','service_request.change')),
 record_id bigint NOT NULL REFERENCES service_requests(id), recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE TRIGGER immutable_service_request_audit BEFORE UPDATE OR DELETE ON service_request_audit
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
