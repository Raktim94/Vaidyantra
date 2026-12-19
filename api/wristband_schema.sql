-- Patient wristbands for outpatient visits (issue #31). A band carries only an opaque,
-- random instance code printed as a barcode. The code identifies a band, never a person to
-- the system: it cannot sign anyone in, and a scan alone never passes a check. Every
-- verification also needs two identifiers read from the patient or chart in hand.
CREATE TABLE IF NOT EXISTS wristbands (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    code text NOT NULL UNIQUE CHECK (code ~ '^[0-9a-f]{32}$'),
    appointment_id integer NOT NULL REFERENCES appointments(id),
    patient_id integer NOT NULL REFERENCES patients(id),
    status text NOT NULL DEFAULT 'issued' CHECK (status IN ('issued', 'applied', 'invalid')),
    invalid_reason text CHECK (invalid_reason IN ('lost', 'damaged', 'print_failed', 'wrong_patient', 'visit_ended')),
    request_key text NOT NULL UNIQUE CHECK (length(request_key) BETWEEN 1 AND 128),
    replaces_id bigint REFERENCES wristbands(id),
    issued_by uuid REFERENCES staff_accounts(id),
    issued_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    applied_at timestamptz,
    invalidated_at timestamptz,
    CHECK ((status = 'invalid') = (invalid_reason IS NOT NULL)),
    CHECK ((status = 'invalid') = (invalidated_at IS NOT NULL))
);
-- A visit has at most one usable band; a reprint invalidates the old one in the same transaction.
CREATE UNIQUE INDEX IF NOT EXISTS wristband_one_usable_per_visit
    ON wristbands(appointment_id) WHERE status <> 'invalid';

CREATE TABLE IF NOT EXISTS wristband_scans (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    wristband_id bigint REFERENCES wristbands(id),
    appointment_id integer REFERENCES appointments(id),
    method text NOT NULL CHECK (method IN ('scan', 'manual')),
    purpose text NOT NULL CHECK (purpose IN ('apply', 'care')),
    outcome text NOT NULL CHECK (outcome IN ('verified', 'identifier_mismatch', 'invalid_band',
        'unknown_band', 'insufficient_identifiers')),
    reason text CHECK (reason IS NULL OR length(reason) BETWEEN 1 AND 200),
    staff_id uuid REFERENCES staff_accounts(id),
    scanned_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CHECK (method <> 'manual' OR reason IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS wristband_scans_by_band ON wristband_scans(wristband_id, id);
CREATE INDEX IF NOT EXISTS wristband_scans_by_visit ON wristband_scans(appointment_id, id);

CREATE OR REPLACE FUNCTION reject_wristband_scan_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Wristband scan history cannot be changed';
END;
$$;
CREATE OR REPLACE TRIGGER wristband_scans_are_immutable
    BEFORE UPDATE OR DELETE ON wristband_scans
    FOR EACH ROW EXECUTE FUNCTION reject_wristband_scan_change();

-- A band never outlives its visit: once a visit is cancelled or missed, its band is invalid.
CREATE OR REPLACE FUNCTION invalidate_wristband_with_visit() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    UPDATE wristbands SET status = 'invalid', invalid_reason = 'visit_ended', invalidated_at = clock_timestamp()
    WHERE appointment_id = NEW.id AND status <> 'invalid';
    RETURN NULL;
END;
$$;
CREATE OR REPLACE TRIGGER wristband_ends_with_visit
    AFTER UPDATE OF status ON appointments
    FOR EACH ROW WHEN (NEW.status IN ('cancelled', 'no_show') AND OLD.status IS DISTINCT FROM NEW.status)
    EXECUTE FUNCTION invalidate_wristband_with_visit();
