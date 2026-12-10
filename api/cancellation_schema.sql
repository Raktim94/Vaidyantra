CREATE TABLE IF NOT EXISTS cancellation_reviews (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 appointment_id integer NOT NULL REFERENCES appointments(id),
 original_status text NOT NULL CHECK (original_status IN ('checked_in','late','handed_off')),
 reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 500),
 requester_id uuid NOT NULL,
 owner_id uuid NOT NULL,
 receiver_id uuid,
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','accepted','resolved')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,requester_id,request_key)
);
CREATE UNIQUE INDEX IF NOT EXISTS one_unresolved_cancellation_review
 ON cancellation_reviews(appointment_id) WHERE status <> 'resolved';
CREATE TABLE IF NOT EXISTS cancellation_review_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 review_id bigint NOT NULL REFERENCES cancellation_reviews(id),
 action text NOT NULL CHECK (action IN ('opened','offered','declined','unavailable','accepted','resolved','escalation_noted')),
 actor_id uuid NOT NULL,
 receiver_id uuid,
 detail text NOT NULL CHECK (length(detail) BETWEEN 1 AND 500),
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 instance_id uuid NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,actor_id,request_key)
);
CREATE OR REPLACE TRIGGER immutable_cancellation_review_events BEFORE UPDATE OR DELETE ON cancellation_review_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();

-- Existing reviews start at revision 1; old events retain a NULL precondition for replay.
ALTER TABLE cancellation_reviews ADD COLUMN IF NOT EXISTS revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0);
ALTER TABLE cancellation_review_events ADD COLUMN IF NOT EXISTS expected_revision bigint CHECK (expected_revision > 0);
-- Keep the affected offer separate from the request payload used for replay.
-- Historical events remain NULL when the receiver was not recorded.
ALTER TABLE cancellation_review_events ADD COLUMN IF NOT EXISTS affected_receiver_id uuid;

-- Widen the existing action constraint without changing historical events.
DO $$ BEGIN
 IF EXISTS (SELECT FROM pg_constraint WHERE conrelid='cancellation_review_events'::regclass
   AND conname='cancellation_review_events_action_check'
   AND position('escalation_noted' in pg_get_constraintdef(oid)) = 0) THEN
  ALTER TABLE cancellation_review_events DROP CONSTRAINT cancellation_review_events_action_check;
  ALTER TABLE cancellation_review_events ADD CONSTRAINT cancellation_review_events_action_check
   CHECK (action IN ('opened','offered','declined','unavailable','accepted','resolved','escalation_noted'));
 END IF;
END $$;

-- A published response target applies only to reviews opened afterwards.
CREATE TABLE IF NOT EXISTS cancellation_review_policies (
 version integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 due_minutes integer NOT NULL CHECK (due_minutes BETWEEN 1 AND 10080),
 reason text NOT NULL CHECK (length(reason) BETWEEN 1 AND 200),
 staff_id uuid NOT NULL,
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 published_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key)
);
CREATE OR REPLACE TRIGGER immutable_cancellation_review_policies BEFORE UPDATE OR DELETE ON cancellation_review_policies
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
ALTER TABLE cancellation_reviews ADD COLUMN IF NOT EXISTS policy_version integer REFERENCES cancellation_review_policies(version);

-- Older policies have no configured escalation contact.
ALTER TABLE cancellation_review_policies ADD COLUMN IF NOT EXISTS escalation_staff_id uuid REFERENCES staff_accounts(id);

-- One durable escalation work item per review with a configured contact. Its
-- availability is derived from the recorded deadline; it does not send a message.
CREATE TABLE IF NOT EXISTS cancellation_escalation_work (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 review_id bigint NOT NULL UNIQUE REFERENCES cancellation_reviews(id),
 contact_id uuid NOT NULL REFERENCES staff_accounts(id),
 due_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- Backfill reviews created before this work item existed, including resolved
-- reviews, so the historical policy and deadline remain traceable.
INSERT INTO cancellation_escalation_work(review_id,contact_id,due_at)
 SELECT c.id,p.escalation_staff_id,c.created_at + p.due_minutes * interval '1 minute'
 FROM cancellation_reviews c JOIN cancellation_review_policies p ON p.version=c.policy_version
 WHERE p.escalation_staff_id IS NOT NULL
 ON CONFLICT(review_id) DO NOTHING;

-- Acknowledgment records contact awareness, not delivery or review completion.
DO $$ BEGIN
 IF EXISTS (SELECT FROM pg_constraint WHERE conrelid='cancellation_review_events'::regclass
   AND conname='cancellation_review_events_action_check'
   AND position('escalation_acknowledged' in pg_get_constraintdef(oid)) = 0) THEN
  ALTER TABLE cancellation_review_events DROP CONSTRAINT cancellation_review_events_action_check;
  ALTER TABLE cancellation_review_events ADD CONSTRAINT cancellation_review_events_action_check
   CHECK (action IN ('opened','offered','declined','unavailable','accepted','resolved','escalation_noted','escalation_acknowledged'));
 END IF;
END $$;

-- Delivery is not implemented. The intent is a durable internal record only.
CREATE TABLE IF NOT EXISTS notification_intents (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 escalation_work_id bigint NOT NULL UNIQUE REFERENCES cancellation_escalation_work(id),
 recipient_id uuid NOT NULL REFERENCES staff_accounts(id),
 due_at timestamptz NOT NULL,
 status text NOT NULL CHECK (status IN ('queued','cancelled')),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
-- Preserve old work without leaving obsolete notifications queued.
INSERT INTO notification_intents(escalation_work_id,recipient_id,due_at,status)
 SELECT ew.id,ew.contact_id,ew.due_at,
 CASE WHEN c.status='resolved' OR EXISTS(SELECT FROM cancellation_review_events e WHERE e.review_id=c.id AND e.action='escalation_acknowledged') THEN 'cancelled' ELSE 'queued' END
 FROM cancellation_escalation_work ew JOIN cancellation_reviews c ON c.id=ew.review_id
 ON CONFLICT(escalation_work_id) DO NOTHING;
