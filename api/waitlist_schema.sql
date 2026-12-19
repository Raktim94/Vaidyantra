-- Appointment waitlist (issue #39). A patient waits for a facility day and service.
-- When capacity is released, reception offers one exact slot to the next person in
-- order. An offer does not hold capacity: it is only a time-limited invitation, and
-- accepting it books through the same capacity trigger as any other booking.
CREATE TABLE IF NOT EXISTS waitlist_entries (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    patient_id integer NOT NULL REFERENCES patients(id),
    service text NOT NULL CHECK (service IN ('general', 'follow-up')),
    day date NOT NULL,
    request_key text NOT NULL UNIQUE CHECK (length(request_key) BETWEEN 1 AND 128),
    status text NOT NULL DEFAULT 'waiting' CHECK (status IN ('waiting', 'offered', 'booked', 'removed')),
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- One open place per patient, service and day, so nobody can queue twice.
CREATE UNIQUE INDEX IF NOT EXISTS waitlist_one_open_entry
    ON waitlist_entries(patient_id, service, day) WHERE status IN ('waiting', 'offered');
CREATE INDEX IF NOT EXISTS waitlist_open_order
    ON waitlist_entries(day, service, created_at, id) WHERE status IN ('waiting', 'offered');

CREATE TABLE IF NOT EXISTS waitlist_offers (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id bigint NOT NULL REFERENCES waitlist_entries(id),
    request_key text NOT NULL UNIQUE CHECK (length(request_key) BETWEEN 1 AND 128),
    service text NOT NULL CHECK (service IN ('general', 'follow-up')),
    starts_at timestamptz NOT NULL,
    policy_version integer NOT NULL REFERENCES facility_scheduling_policies(version),
    status text NOT NULL DEFAULT 'offered'
        CHECK (status IN ('offered', 'accepted', 'declined', 'expired', 'unavailable', 'withdrawn')),
    offered_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    delivered_at timestamptz,
    closed_at timestamptz,
    appointment_id integer UNIQUE REFERENCES appointments(id),
    CHECK (expires_at > offered_at),
    CHECK ((status = 'accepted') = (appointment_id IS NOT NULL)),
    CHECK ((status = 'offered') = (closed_at IS NULL))
);
-- An entry has at most one live invitation, and a slot is offered to one person at a time.
CREATE UNIQUE INDEX IF NOT EXISTS waitlist_one_open_offer_per_entry
    ON waitlist_offers(entry_id) WHERE status = 'offered';
CREATE UNIQUE INDEX IF NOT EXISTS waitlist_one_open_offer_per_slot
    ON waitlist_offers(service, starts_at) WHERE status = 'offered';

CREATE TABLE IF NOT EXISTS waitlist_events (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    entry_id bigint NOT NULL REFERENCES waitlist_entries(id),
    offer_id bigint REFERENCES waitlist_offers(id),
    kind text NOT NULL CHECK (kind IN ('joined', 'offered', 'delivered', 'accepted', 'declined',
        'expired', 'unavailable', 'withdrawn', 'removed')),
    staff_id uuid REFERENCES staff_accounts(id),
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS waitlist_events_by_entry ON waitlist_events(entry_id, id);

CREATE OR REPLACE FUNCTION reject_waitlist_event_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Waitlist history cannot be changed';
END;
$$;
CREATE OR REPLACE TRIGGER waitlist_events_are_immutable
    BEFORE UPDATE OR DELETE ON waitlist_events
    FOR EACH ROW EXECUTE FUNCTION reject_waitlist_event_change();

-- Close every invitation whose time is up and return its person to their original place.
-- Called at the start of each waitlist transaction, so an expired invitation is never
-- treated as live. It returns the number of invitations closed.
CREATE OR REPLACE FUNCTION expire_waitlist_offers() RETURNS integer
LANGUAGE sql AS $$
WITH gone AS (
    UPDATE waitlist_offers SET status = 'expired', closed_at = clock_timestamp()
    WHERE status = 'offered' AND expires_at <= clock_timestamp()
    RETURNING id, entry_id
), back AS (
    UPDATE waitlist_entries SET status = 'waiting'
    WHERE status = 'offered' AND id IN (SELECT entry_id FROM gone)
    RETURNING id
), noted AS (
    INSERT INTO waitlist_events(entry_id, offer_id, kind) SELECT entry_id, id, 'expired' FROM gone
    RETURNING id
)
SELECT count(*)::int FROM gone
$$;
