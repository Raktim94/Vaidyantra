CREATE TABLE IF NOT EXISTS patient_attachments (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 facility_id uuid NOT NULL REFERENCES staff_facility(id),
 patient_id integer NOT NULL REFERENCES patients(id),
 title text NOT NULL CHECK (length(title) BETWEEN 1 AND 200),
 content_type text NOT NULL CHECK (content_type IN ('application/pdf','image/png','image/jpeg')),
 size_bytes bigint NOT NULL CHECK (size_bytes BETWEEN 1 AND 10485760),
 sha256 bytea NOT NULL CHECK (octet_length(sha256)=32),
 storage_path text NOT NULL, current_version integer NOT NULL DEFAULT 1,
 created_by uuid NOT NULL REFERENCES staff_accounts(id), created_at timestamptz NOT NULL DEFAULT clock_timestamp(), revoked_at timestamptz
);
CREATE TABLE IF NOT EXISTS attachment_versions (
 attachment_id bigint NOT NULL REFERENCES patient_attachments(id), version integer NOT NULL,
 content_type text NOT NULL, size_bytes bigint NOT NULL, sha256 bytea NOT NULL, storage_path text NOT NULL,
 created_by uuid NOT NULL REFERENCES staff_accounts(id), created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY (attachment_id, version)
);
CREATE TABLE IF NOT EXISTS attachment_grants (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, attachment_id bigint NOT NULL REFERENCES patient_attachments(id),
 token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash)=32), expires_at timestamptz NOT NULL,
 revoked_at timestamptz, created_by uuid NOT NULL REFERENCES staff_accounts(id)
);
CREATE TABLE IF NOT EXISTS attachment_access_log (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, attachment_id bigint, patient_id integer,
 facility_id uuid, staff_id uuid, action text NOT NULL, allowed boolean NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE OR REPLACE TRIGGER immutable_attachment_access_log BEFORE UPDATE OR DELETE ON attachment_access_log
 FOR EACH ROW EXECUTE FUNCTION reject_queue_record_change();
