-- Shared work. A task has one accountable owner who changes only when a receiver
-- accepts. Notifications are intents written in the same transaction as the work
-- and tracked separately, so a failed or duplicate delivery never closes a task.
CREATE TABLE IF NOT EXISTS work_tasks (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 kind text NOT NULL CHECK (kind IN ('callback','handoff','follow_up','other')),
 title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
 appointment_id integer REFERENCES appointments(id),
 origin_staff_id uuid NOT NULL,
 owner_staff_id uuid NOT NULL,
 pending_owner_id uuid CHECK (pending_owner_id IS NULL OR pending_owner_id <> owner_staff_id),
 escalation_staff_id uuid,
 status text NOT NULL DEFAULT 'open' CHECK (status IN ('open','completed','cancelled')),
 due_at timestamptz NOT NULL,
 escalated_at timestamptz,
 evidence text CHECK (evidence IS NULL OR length(evidence) BETWEEN 1 AND 500),
 version integer NOT NULL DEFAULT 1,
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 closed_at timestamptz,
 UNIQUE(instance_id,origin_staff_id,request_key),
 CHECK ((status = 'open') = (closed_at IS NULL)),
 CHECK (status <> 'completed' OR evidence IS NOT NULL)
);
CREATE INDEX IF NOT EXISTS work_tasks_open_by_owner ON work_tasks(owner_staff_id) WHERE status = 'open';
-- Evidence is retained with the task and committed atomically in PostgreSQL.
CREATE TABLE IF NOT EXISTS task_evidence_attachments (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 task_id bigint NOT NULL REFERENCES work_tasks(id),
 instance_id uuid NOT NULL,
 actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
 content_type text NOT NULL CHECK (content_type IN ('application/pdf','image/png','image/jpeg')),
 content bytea NOT NULL CHECK (octet_length(content) BETWEEN 1 AND 1048576),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,actor_staff_id,request_key)
);
CREATE INDEX IF NOT EXISTS task_evidence_by_task ON task_evidence_attachments(task_id,id);
CREATE OR REPLACE TRIGGER immutable_task_evidence BEFORE UPDATE OR DELETE ON task_evidence_attachments
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE OR REPLACE FUNCTION guard_work_task_change() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'Tasks are retained'; END IF;
 IF OLD.status <> 'open' THEN RAISE EXCEPTION 'A closed task cannot change'; END IF;
 IF (OLD.id,OLD.kind,OLD.title,OLD.appointment_id,OLD.origin_staff_id,OLD.due_at,OLD.instance_id,OLD.request_key,OLD.created_at)
  IS DISTINCT FROM (NEW.id,NEW.kind,NEW.title,NEW.appointment_id,NEW.origin_staff_id,NEW.due_at,NEW.instance_id,NEW.request_key,NEW.created_at)
  OR NEW.version <> OLD.version + 1 THEN
  RAISE EXCEPTION 'Task origin is immutable and each change advances the version';
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER guard_work_tasks BEFORE UPDATE OR DELETE ON work_tasks
 FOR EACH ROW EXECUTE FUNCTION guard_work_task_change();
CREATE TABLE IF NOT EXISTS work_task_events (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 task_id bigint NOT NULL REFERENCES work_tasks(id),
 version integer NOT NULL,
 action text NOT NULL CHECK (action IN ('created','handoff_offered','handoff_accepted','handoff_declined','handoff_withdrawn','escalated','completed','cancelled')),
 actor_staff_id uuid NOT NULL,
 target_staff_id uuid,
 note text NOT NULL DEFAULT '' CHECK (length(note) <= 500),
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,actor_staff_id,request_key),
 UNIQUE(task_id,version)
);
-- New creation events retain the original request even if the task changes.
-- NULL denotes a legacy event whose original escalation contact is unknown.
ALTER TABLE work_task_events ADD COLUMN IF NOT EXISTS creation_request jsonb;
-- Timer events are system generated and must not impersonate a staff member.
ALTER TABLE work_task_events ALTER COLUMN actor_staff_id DROP NOT NULL;
ALTER TABLE work_task_events DROP CONSTRAINT IF EXISTS work_task_events_action_check;
ALTER TABLE work_task_events ADD CONSTRAINT work_task_events_action_check CHECK (action IN ('created','handoff_offered','handoff_accepted','handoff_declined','handoff_withdrawn','escalated','escalation_changed','automatically_escalated','completed','cancelled'));
ALTER TABLE work_task_events DROP CONSTRAINT IF EXISTS work_task_events_actor_check;
ALTER TABLE work_task_events ADD CONSTRAINT work_task_events_actor_check CHECK ((action='automatically_escalated') = (actor_staff_id IS NULL));
CREATE INDEX IF NOT EXISTS work_tasks_due_escalation ON work_tasks(due_at,id) WHERE status='open' AND escalated_at IS NULL AND escalation_staff_id IS NOT NULL;
CREATE OR REPLACE TRIGGER immutable_work_task_events BEFORE UPDATE OR DELETE ON work_task_events
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
-- Outbox. One intent per task version, recipient and purpose, so a repeat never duplicates it.
CREATE TABLE IF NOT EXISTS task_notifications (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 task_id bigint NOT NULL REFERENCES work_tasks(id),
 task_version integer NOT NULL,
 recipient_staff_id uuid NOT NULL,
 purpose text NOT NULL CHECK (purpose IN ('handoff_offered','escalated')),
 state text NOT NULL DEFAULT 'queued' CHECK (state IN ('queued','sent','delivered','acknowledged','actioned','review')),
 attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
 instance_id uuid NOT NULL,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 updated_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(task_id,task_version,recipient_staff_id,purpose)
);
ALTER TABLE task_notifications DROP CONSTRAINT IF EXISTS task_notifications_state_check;
ALTER TABLE task_notifications ADD CONSTRAINT task_notifications_state_check CHECK (state IN ('queued','sent','delivered','acknowledged','actioned','review','cancelled'));
ALTER TABLE task_notifications ADD COLUMN IF NOT EXISTS review_cycle integer NOT NULL DEFAULT 1 CHECK (review_cycle > 0);
CREATE INDEX IF NOT EXISTS task_notifications_by_recipient ON task_notifications(recipient_staff_id);
CREATE INDEX IF NOT EXISTS task_notifications_delivery_pending ON task_notifications(updated_at,id) WHERE state IN ('queued','sent');
-- The in-app channel commits its delivery and its attempt together. These
-- records have no staff actor: they are generated by the background worker.
CREATE TABLE IF NOT EXISTS task_inbox_delivery_attempts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 intent_id bigint NOT NULL REFERENCES task_notifications(id),
 review_cycle integer NOT NULL CHECK (review_cycle > 0),
 attempt integer NOT NULL CHECK (attempt BETWEEN 1 AND 3),
 outcome text NOT NULL CHECK (outcome IN ('delivered','unavailable')),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(intent_id,review_cycle,attempt)
);
CREATE OR REPLACE TRIGGER immutable_task_inbox_delivery_attempts BEFORE UPDATE OR DELETE ON task_inbox_delivery_attempts
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE OR REPLACE FUNCTION guard_task_notification() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE rank_old int; rank_new int;
BEGIN
 IF TG_OP = 'DELETE' THEN RAISE EXCEPTION 'Notification intents are retained'; END IF;
 IF (OLD.id,OLD.task_id,OLD.task_version,OLD.recipient_staff_id,OLD.purpose,OLD.instance_id)
  IS DISTINCT FROM (NEW.id,NEW.task_id,NEW.task_version,NEW.recipient_staff_id,NEW.purpose,NEW.instance_id) THEN
  RAISE EXCEPTION 'Notification intent identity is immutable';
 END IF;
 -- Cancellation retires an obsolete intent without claiming recipient action.
 IF OLD.state = 'cancelled' THEN
  IF NEW.state <> 'cancelled' THEN RAISE EXCEPTION 'Cancelled notification cannot be reopened'; END IF;
  RETURN NEW;
 END IF;
 IF NEW.state = 'cancelled' AND OLD.state <> 'actioned' THEN RETURN NEW; END IF;
 -- Progress only moves forward; a review item may be re-queued by its owner.
 IF OLD.state = 'review' AND ((NEW.state = 'queued' AND NEW.attempts = 0) OR NEW.state = 'actioned') THEN RETURN NEW; END IF;
 rank_old := array_position(ARRAY['queued','sent','delivered','acknowledged','actioned'], OLD.state);
 rank_new := array_position(ARRAY['queued','sent','delivered','acknowledged','actioned'], NEW.state);
 IF NEW.state <> 'review' AND (rank_old IS NULL OR rank_new IS NULL OR rank_new < rank_old) THEN
  RAISE EXCEPTION 'Notification state cannot move backwards';
 END IF;
 RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER guard_task_notifications BEFORE UPDATE OR DELETE ON task_notifications
 FOR EACH ROW EXECUTE FUNCTION guard_task_notification();
-- Retire pre-upgrade intents whose work is closed or whose offer is no longer current.
UPDATE task_notifications n SET state='cancelled',updated_at=clock_timestamp()
FROM work_tasks t WHERE t.id=n.task_id AND n.state NOT IN ('actioned','cancelled') AND (
 t.status <> 'open' OR (n.purpose='handoff_offered' AND (
 t.pending_owner_id IS DISTINCT FROM n.recipient_staff_id OR n.task_version IS DISTINCT FROM
 (SELECT max(e.version) FROM work_task_events e WHERE e.task_id=t.id AND e.action='handoff_offered')
 ))
);
CREATE TABLE IF NOT EXISTS task_notification_attempts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 intent_id bigint NOT NULL REFERENCES task_notifications(id),
 outcome text NOT NULL CHECK (outcome IN ('sent','delivered','failed')),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,staff_id,request_key)
);
ALTER TABLE task_notification_attempts ADD COLUMN IF NOT EXISTS review_cycle integer CHECK (review_cycle > 0);
ALTER TABLE task_notification_attempts ADD COLUMN IF NOT EXISTS result jsonb;
CREATE OR REPLACE TRIGGER immutable_task_notification_attempts BEFORE UPDATE OR DELETE ON task_notification_attempts
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
CREATE TABLE IF NOT EXISTS task_notification_requeues (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 intent_id bigint NOT NULL REFERENCES task_notifications(id),
 staff_id uuid NOT NULL, instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 review_cycle integer NOT NULL CHECK (review_cycle > 0),
 result jsonb NOT NULL,
 UNIQUE(instance_id,staff_id,request_key)
);
CREATE OR REPLACE TRIGGER immutable_task_notification_requeues BEFORE UPDATE OR DELETE ON task_notification_requeues
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show',
  'appointment.sensitivity', 'proxy.grant', 'proxy.change', 'proxy.issue_access',
  'task.create', 'task.change', 'notification.record'
 )) NOT VALID;

-- Policy changes apply only to subsequently created tasks. History is retained.
CREATE TABLE IF NOT EXISTS task_due_policies (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 instance_id uuid NOT NULL,
 kind text NOT NULL CHECK (kind IN ('callback','handoff','follow_up','other')),
 minutes integer NOT NULL CHECK (minutes BETWEEN 1 AND 10080),
 actor_staff_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE(instance_id,actor_staff_id,request_key)
);
CREATE INDEX IF NOT EXISTS task_due_policies_latest ON task_due_policies(instance_id,kind,id DESC);
CREATE OR REPLACE TRIGGER immutable_task_due_policies BEFORE UPDATE OR DELETE ON task_due_policies
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
