CREATE TABLE IF NOT EXISTS emergency_cases (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, instance_id uuid NOT NULL,
 subject text NOT NULL CHECK (length(subject) BETWEEN 1 AND 100), arrival_note text NOT NULL DEFAULT '' CHECK (length(arrival_note) <= 200),
 triage_level integer NOT NULL CHECK (triage_level BETWEEN 1 AND 5),
 state text NOT NULL CHECK (state IN ('waiting','in_assessment','reassessment_due','referral_pending','referred_out','admitted_to_ward','discharged')),
 destination text NOT NULL DEFAULT '' CHECK (length(destination) <= 100),
 next_reassessment_at timestamptz NOT NULL, revision integer NOT NULL DEFAULT 1 CHECK (revision > 0),
 created_by uuid NOT NULL, request_key text NOT NULL, created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,created_by,request_key)
);
CREATE TABLE IF NOT EXISTS emergency_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, case_id bigint NOT NULL REFERENCES emergency_cases(id),
 revision integer NOT NULL, event text NOT NULL, triage_level integer NOT NULL CHECK (triage_level BETWEEN 1 AND 5),
 actor_staff_id uuid NOT NULL, recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), UNIQUE(case_id,revision)
);
CREATE OR REPLACE TRIGGER immutable_emergency_events BEFORE UPDATE OR DELETE ON emergency_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- The installation has a single staff_facility. Seeded values have no staff actor.
CREATE TABLE IF NOT EXISTS emergency_triage_intervals (
 level integer PRIMARY KEY CHECK (level BETWEEN 1 AND 5),
 minutes integer NOT NULL CHECK (minutes BETWEEN 1 AND 480),
 updated_by uuid,
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
INSERT INTO emergency_triage_intervals(level, minutes)
 VALUES (1,5),(2,15),(3,30),(4,60),(5,120)
 ON CONFLICT DO NOTHING;

CREATE TABLE IF NOT EXISTS emergency_triage_interval_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 level integer NOT NULL CHECK (level BETWEEN 1 AND 5),
 old_minutes integer NOT NULL CHECK (old_minutes BETWEEN 1 AND 480),
 new_minutes integer NOT NULL CHECK (new_minutes BETWEEN 1 AND 480),
 actor_staff_id uuid NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE TRIGGER immutable_emergency_triage_interval_events
 BEFORE UPDATE OR DELETE ON emergency_triage_interval_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
