-- Admission and bed assignment (issue #41). Capabilities, staffing, restriction, occupancy,
-- reservation, receiving-ward acceptance, physical arrival and cleaning are kept as separate facts.
CREATE TABLE IF NOT EXISTS wards (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE CHECK (length(name) BETWEEN 1 AND 80)
);

CREATE TABLE IF NOT EXISTS beds (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    ward_id integer NOT NULL REFERENCES wards(id),
    label text NOT NULL CHECK (length(label) BETWEEN 1 AND 40),
    capabilities text[] NOT NULL DEFAULT '{}' CHECK (capabilities <@ ARRAY['oxygen','monitored','isolation','bariatric']),
    staffed boolean NOT NULL DEFAULT false,
    blocked_reason text CHECK (blocked_reason IS NULL OR length(blocked_reason) BETWEEN 1 AND 200),
    status text NOT NULL DEFAULT 'ready' CHECK (status IN ('ready', 'reserved', 'occupied', 'cleaning')),
    UNIQUE (ward_id, label)
);

CREATE TABLE IF NOT EXISTS admissions (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    patient_id integer NOT NULL REFERENCES patients(id),
    status text NOT NULL DEFAULT 'awaiting_bed' CHECK (status IN ('awaiting_bed', 'bed_reserved', 'accepted', 'placed', 'discharged', 'cancelled')),
    required_capabilities text[] NOT NULL DEFAULT '{}' CHECK (required_capabilities <@ ARRAY['oxygen','monitored','isolation','bariatric']),
    note text CHECK (note IS NULL OR length(note) <= 300),
    bed_id integer REFERENCES beds(id),
    request_key text NOT NULL UNIQUE CHECK (length(request_key) BETWEEN 1 AND 128),
    created_by uuid REFERENCES staff_accounts(id),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    accepted_by uuid REFERENCES staff_accounts(id),
    accepted_at timestamptz,
    placed_by uuid REFERENCES staff_accounts(id),
    placed_at timestamptz,
    discharged_at timestamptz,
    -- A bed is held from reservation until physical discharge; before that it is only a plan.
    CHECK (status NOT IN ('bed_reserved', 'accepted', 'placed', 'discharged') OR bed_id IS NOT NULL),
    CHECK (status NOT IN ('awaiting_bed', 'cancelled') OR bed_id IS NULL),
    CHECK (status NOT IN ('accepted', 'placed') OR accepted_at IS NOT NULL),
    CHECK (status <> 'placed' OR placed_at IS NOT NULL)
);
CREATE UNIQUE INDEX IF NOT EXISTS admission_one_open_per_patient ON admissions(patient_id)
    WHERE status IN ('awaiting_bed', 'bed_reserved', 'accepted', 'placed');
-- Two admissions can never hold the same bed, whatever the application does.
CREATE UNIQUE INDEX IF NOT EXISTS admission_one_holder_per_bed ON admissions(bed_id)
    WHERE status IN ('bed_reserved', 'accepted', 'placed');

CREATE TABLE IF NOT EXISTS cleaning_tasks (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    bed_id integer NOT NULL REFERENCES beds(id),
    admission_id integer NOT NULL REFERENCES admissions(id),
    status text NOT NULL DEFAULT 'open' CHECK (status IN ('open', 'done')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    done_by uuid REFERENCES staff_accounts(id),
    done_at timestamptz,
    CHECK ((status = 'done') = (done_at IS NOT NULL))
);
CREATE UNIQUE INDEX IF NOT EXISTS cleaning_one_open_per_bed ON cleaning_tasks(bed_id) WHERE status = 'open';

CREATE TABLE IF NOT EXISTS bed_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    admission_id integer REFERENCES admissions(id),
    bed_id integer REFERENCES beds(id),
    kind text NOT NULL CHECK (kind IN ('admission_requested', 'bed_reserved', 'bed_released', 'accepted', 'placed', 'discharged', 'cancelled', 'cleaning_done', 'bed_changed')),
    note text CHECK (note IS NULL OR length(note) <= 200),
    staff_id uuid REFERENCES staff_accounts(id),
    at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS bed_events_by_admission ON bed_events(admission_id, id);

CREATE OR REPLACE FUNCTION reject_bed_event_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Bed history cannot be changed';
END;
$$;
CREATE OR REPLACE TRIGGER bed_events_are_immutable
    BEFORE UPDATE OR DELETE ON bed_events
    FOR EACH ROW EXECUTE FUNCTION reject_bed_event_change();

-- A bed becomes ready again only by release of an unused reservation or a finished cleaning task.
CREATE OR REPLACE FUNCTION guard_bed_ready() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status = 'ready' AND OLD.status <> 'ready' THEN
        IF OLD.status NOT IN ('cleaning', 'reserved') THEN
            RAISE EXCEPTION 'Only a cleaned or released bed can be made ready';
        END IF;
        IF EXISTS (SELECT 1 FROM cleaning_tasks WHERE bed_id = NEW.id AND status = 'open') THEN
            RAISE EXCEPTION 'The cleaning task for this bed is still open';
        END IF;
    END IF;
    IF NEW.status = 'reserved' AND OLD.status <> 'ready' THEN
        RAISE EXCEPTION 'Only a ready bed can be reserved';
    END IF;
    RETURN NEW;
END;
$$;
CREATE OR REPLACE TRIGGER beds_guard_ready
    BEFORE UPDATE OF status ON beds
    FOR EACH ROW EXECUTE FUNCTION guard_bed_ready();
