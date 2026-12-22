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

-- Legacy unplaced admissions remain unassigned until a manager selects a review department.
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS review_department_id bigint REFERENCES facility_departments(id);

-- Existing admissions deliberately start unverified; migration cannot infer clinical review.
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS requirements_verified_by uuid REFERENCES staff_accounts(id);
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS requirements_verified_assignment uuid;
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS requirements_verified_at timestamptz;
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS verified_capabilities text[];
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS requirements_revision bigint NOT NULL DEFAULT 0 CHECK (requirements_revision >= 0);
-- Keep the original request for idempotent replay even when a clinician changes the needs.
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS requested_capabilities text[];
UPDATE admissions SET requested_capabilities=required_capabilities WHERE requested_capabilities IS NULL;
ALTER TABLE admissions ALTER COLUMN requested_capabilities SET NOT NULL;
DO $$ BEGIN
    IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='admissions'::regclass AND conname='admission_verification_consistent') THEN
        ALTER TABLE admissions ADD CONSTRAINT admission_verification_consistent CHECK (
            (requirements_verified_by IS NULL AND requirements_verified_assignment IS NULL AND requirements_verified_at IS NULL AND verified_capabilities IS NULL)
            OR (requirements_verified_by IS NOT NULL AND requirements_verified_assignment IS NOT NULL AND requirements_verified_at IS NOT NULL AND verified_capabilities IS NOT NULL AND verified_capabilities = required_capabilities)
        );
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS bed_requirement_reviews (
    admission_id integer NOT NULL REFERENCES admissions(id),
    revision bigint NOT NULL CHECK (revision >= 0),
    capabilities text[] NOT NULL,
    reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 300),
    staff_id uuid NOT NULL REFERENCES staff_accounts(id),
    assignment_id uuid NOT NULL,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (admission_id, revision)
);
-- Preserve any reviews recorded before this history table was introduced.
INSERT INTO bed_requirement_reviews(admission_id,revision,capabilities,reason,staff_id,assignment_id,recorded_at)
 SELECT id,requirements_revision,verified_capabilities,'Existing review',requirements_verified_by,requirements_verified_assignment,requirements_verified_at
 FROM admissions WHERE requirements_verified_at IS NOT NULL
 ON CONFLICT (admission_id,revision) DO NOTHING;
CREATE OR REPLACE FUNCTION reject_bed_requirement_review_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Bed requirement review history cannot be changed'; END $$;
CREATE OR REPLACE TRIGGER bed_requirement_reviews_immutable BEFORE UPDATE OR DELETE ON bed_requirement_reviews
    FOR EACH ROW EXECUTE FUNCTION reject_bed_requirement_review_change();

-- Responsibility acknowledgement is separate from physical arrival and from a clinical note.
CREATE TABLE IF NOT EXISTS bed_handoff_acknowledgements (
    admission_id integer NOT NULL REFERENCES admissions(id),
    bed_id integer NOT NULL REFERENCES beds(id),
    placed_at timestamptz NOT NULL,
    staff_id uuid NOT NULL REFERENCES staff_accounts(id),
    assignment_id uuid NOT NULL,
    acknowledged_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    PRIMARY KEY (admission_id, placed_at)
);
CREATE OR REPLACE FUNCTION reject_bed_handoff_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'Handoff acknowledgements cannot be changed'; END $$;
CREATE OR REPLACE TRIGGER bed_handoff_acknowledgements_immutable BEFORE UPDATE OR DELETE ON bed_handoff_acknowledgements
    FOR EACH ROW EXECUTE FUNCTION reject_bed_handoff_change();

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

CREATE TABLE IF NOT EXISTS bed_transfers (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    admission_id integer NOT NULL REFERENCES admissions(id),
    destination_bed_id integer NOT NULL REFERENCES beds(id),
    status text NOT NULL DEFAULT 'reserved' CHECK (status IN ('reserved','accepted','completed','cancelled')),
    accepted_by uuid REFERENCES staff_accounts(id),
    accepted_at timestamptz,
    CHECK (status <> 'accepted' OR accepted_at IS NOT NULL)
);
CREATE UNIQUE INDEX IF NOT EXISTS bed_transfer_one_open_admission ON bed_transfers(admission_id) WHERE status IN ('reserved','accepted');
CREATE UNIQUE INDEX IF NOT EXISTS bed_transfer_one_open_destination ON bed_transfers(destination_bed_id) WHERE status IN ('reserved','accepted');

-- Existing wards remain unmapped until a manager explicitly assigns their inpatient department.
ALTER TABLE wards ADD COLUMN IF NOT EXISTS department_id bigint REFERENCES facility_departments(id);

-- One shared claim namespace covers both an admission's bed and a transfer destination.
CREATE TABLE IF NOT EXISTS bed_claims (
 bed_id integer PRIMARY KEY REFERENCES beds(id),
 admission_id integer NOT NULL REFERENCES admissions(id),
 transfer_id integer REFERENCES bed_transfers(id),
 UNIQUE (transfer_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS bed_claims_admission_location ON bed_claims(admission_id) WHERE transfer_id IS NULL;

-- Backfill is idempotent, but incompatible legacy data fails closed below.
INSERT INTO bed_claims(bed_id,admission_id)
 SELECT bed_id,id FROM admissions WHERE status IN ('bed_reserved','accepted','placed')
 ON CONFLICT DO NOTHING;
INSERT INTO bed_claims(bed_id,admission_id,transfer_id)
 SELECT destination_bed_id,admission_id,id FROM bed_transfers WHERE status IN ('reserved','accepted')
 ON CONFLICT DO NOTHING;
DO $$ BEGIN
 IF EXISTS (SELECT 1 FROM admissions a WHERE a.status IN ('bed_reserved','accepted','placed') AND NOT EXISTS (SELECT 1 FROM bed_claims c WHERE c.bed_id=a.bed_id AND c.admission_id=a.id AND c.transfer_id IS NULL))
 OR EXISTS (SELECT 1 FROM bed_transfers t WHERE t.status IN ('reserved','accepted') AND NOT EXISTS (SELECT 1 FROM bed_claims c WHERE c.bed_id=t.destination_bed_id AND c.admission_id=t.admission_id AND c.transfer_id=t.id))
 OR EXISTS (SELECT 1 FROM bed_claims c WHERE (c.transfer_id IS NULL AND NOT EXISTS (SELECT 1 FROM admissions a WHERE a.id=c.admission_id AND a.bed_id=c.bed_id AND a.status IN ('bed_reserved','accepted','placed'))) OR (c.transfer_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM bed_transfers t WHERE t.id=c.transfer_id AND t.admission_id=c.admission_id AND t.destination_bed_id=c.bed_id AND t.status IN ('reserved','accepted'))))
 THEN RAISE EXCEPTION 'Bed claim migration found conflicting or stale reservations'; END IF;
END $$;

CREATE OR REPLACE FUNCTION sync_admission_bed_claim() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP <> 'INSERT' THEN DELETE FROM bed_claims WHERE admission_id=OLD.id AND transfer_id IS NULL; END IF;
 IF TG_OP <> 'DELETE' AND NEW.status IN ('bed_reserved','accepted','placed') THEN
  INSERT INTO bed_claims(bed_id,admission_id) VALUES(NEW.bed_id,NEW.id);
 END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER admission_bed_claim AFTER INSERT OR UPDATE ON admissions FOR EACH ROW EXECUTE FUNCTION sync_admission_bed_claim();
CREATE OR REPLACE TRIGGER admission_bed_claim_delete BEFORE DELETE ON admissions FOR EACH ROW EXECUTE FUNCTION sync_admission_bed_claim();

CREATE OR REPLACE FUNCTION sync_transfer_bed_claim() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP <> 'INSERT' THEN DELETE FROM bed_claims WHERE transfer_id=OLD.id; END IF;
 IF TG_OP <> 'DELETE' AND NEW.status IN ('reserved','accepted') THEN
  INSERT INTO bed_claims(bed_id,admission_id,transfer_id) VALUES(NEW.destination_bed_id,NEW.admission_id,NEW.id);
 END IF;
 IF TG_OP='DELETE' THEN RETURN OLD; END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER transfer_bed_claim AFTER INSERT OR UPDATE ON bed_transfers FOR EACH ROW EXECUTE FUNCTION sync_transfer_bed_claim();
CREATE OR REPLACE TRIGGER transfer_bed_claim_delete BEFORE DELETE ON bed_transfers FOR EACH ROW EXECUTE FUNCTION sync_transfer_bed_claim();

-- Bind ward decisions to the reservation actually displayed to staff.
ALTER TABLE admissions ADD COLUMN IF NOT EXISTS reservation_version bigint NOT NULL DEFAULT 0 CHECK (reservation_version >= 0);

ALTER TABLE beds ADD COLUMN IF NOT EXISTS version bigint NOT NULL DEFAULT 0 CHECK (version >= 0);
ALTER TABLE wards ADD COLUMN IF NOT EXISTS version bigint NOT NULL DEFAULT 0 CHECK (version >= 0);
CREATE OR REPLACE FUNCTION advance_bed_object_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 NEW.version := OLD.version + 1;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER advance_bed_version BEFORE UPDATE ON beds FOR EACH ROW EXECUTE FUNCTION advance_bed_object_version();
CREATE OR REPLACE TRIGGER advance_ward_version BEFORE UPDATE ON wards FOR EACH ROW EXECUTE FUNCTION advance_bed_object_version();
