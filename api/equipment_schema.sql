CREATE TABLE IF NOT EXISTS equipment (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id uuid NOT NULL, request_key text NOT NULL,
 asset_tag text NOT NULL UNIQUE CHECK (length(asset_tag) BETWEEN 1 AND 40),
 name text NOT NULL CHECK (length(name) BETWEEN 1 AND 100),
 location text NOT NULL CHECK (length(location) BETWEEN 1 AND 60),
 state text NOT NULL DEFAULT 'needs_check' CHECK (state IN ('ready','needs_check','out_of_service')),
 removed_by uuid, revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
 created_by uuid NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,created_by,request_key),
 CHECK (state <> 'ready' OR removed_by IS NULL),
 CHECK (state <> 'out_of_service' OR removed_by IS NOT NULL)
);
CREATE TABLE IF NOT EXISTS equipment_events (
 equipment_id bigint NOT NULL REFERENCES equipment(id), revision integer NOT NULL,
 action text NOT NULL CHECK (action IN ('check_passed','check_failed','taken_out_of_service','returned_to_service')),
 note text NOT NULL CHECK (length(note) <= 300),
 actor_staff_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(equipment_id,revision)
);
CREATE OR REPLACE TRIGGER immutable_equipment_events BEFORE UPDATE OR DELETE ON equipment_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

CREATE TABLE IF NOT EXISTS utility_outages (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id uuid NOT NULL, request_key text NOT NULL,
 utility text NOT NULL CHECK (utility IN ('power','water','oxygen','network','hvac')),
 location text NOT NULL CHECK (length(location) BETWEEN 1 AND 60),
 started_at timestamptz NOT NULL DEFAULT clock_timestamp(), ended_at timestamptz,
 impact text NOT NULL CHECK (length(impact) BETWEEN 1 AND 300),
 reported_by uuid NOT NULL, resolved_by uuid, revision integer NOT NULL DEFAULT 1,
 UNIQUE(instance_id,reported_by,request_key),
 CHECK ((ended_at IS NULL AND resolved_by IS NULL AND revision=1) OR
        (ended_at IS NOT NULL AND resolved_by IS NOT NULL AND revision=2))
);
CREATE UNIQUE INDEX IF NOT EXISTS one_open_utility_outage ON utility_outages(instance_id,utility,lower(location)) WHERE ended_at IS NULL;
CREATE TABLE IF NOT EXISTS utility_outage_events (
 outage_id bigint NOT NULL REFERENCES utility_outages(id), revision integer NOT NULL,
 action text NOT NULL CHECK (action IN ('reported','resolved')),
 note text NOT NULL CHECK (length(btrim(note)) > 0 AND length(note) <= 300),
 actor_staff_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(outage_id,revision)
);
CREATE OR REPLACE TRIGGER immutable_utility_outage_events BEFORE UPDATE OR DELETE ON utility_outage_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
