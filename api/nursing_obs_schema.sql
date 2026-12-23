CREATE TABLE IF NOT EXISTS nursing_observations (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, instance_id uuid NOT NULL,
 admission_id integer NOT NULL REFERENCES admissions(id), bed_id integer NOT NULL REFERENCES beds(id),
 pulse integer NOT NULL CHECK (pulse BETWEEN 1 AND 300), systolic integer NOT NULL CHECK (systolic BETWEEN 1 AND 300),
 diastolic integer NOT NULL CHECK (diastolic BETWEEN 1 AND 200 AND diastolic <= systolic),
 temperature_tenths integer NOT NULL CHECK (temperature_tenths BETWEEN 250 AND 450),
 spo2 integer NOT NULL CHECK (spo2 BETWEEN 1 AND 100), respiratory_rate integer NOT NULL CHECK (respiratory_rate BETWEEN 1 AND 100),
 note text NOT NULL DEFAULT '' CHECK (length(note) <= 200), corrects_id bigint REFERENCES nursing_observations(id),
 recorded_by uuid NOT NULL REFERENCES staff_accounts(id), recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), request_key text NOT NULL,
 UNIQUE(instance_id,recorded_by,request_key)
);
CREATE OR REPLACE TRIGGER immutable_nursing_observations BEFORE UPDATE OR DELETE ON nursing_observations FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE TABLE IF NOT EXISTS nursing_shift_handoffs (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, instance_id uuid NOT NULL, ward_id integer NOT NULL REFERENCES wards(id),
 bed_set text NOT NULL CHECK (length(btrim(bed_set)) BETWEEN 1 AND 200), note text NOT NULL CHECK (length(btrim(note)) BETWEEN 1 AND 500),
 recorded_by uuid NOT NULL REFERENCES staff_accounts(id), recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(), request_key text NOT NULL,
 UNIQUE(instance_id,recorded_by,request_key)
);
CREATE OR REPLACE TRIGGER immutable_nursing_shift_handoffs BEFORE UPDATE OR DELETE ON nursing_shift_handoffs FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE TABLE IF NOT EXISTS nursing_shift_acknowledgements (
 handoff_id bigint PRIMARY KEY REFERENCES nursing_shift_handoffs(id), acknowledged_by uuid NOT NULL REFERENCES staff_accounts(id), acknowledged_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE TRIGGER immutable_nursing_shift_acknowledgements BEFORE UPDATE OR DELETE ON nursing_shift_acknowledgements FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
