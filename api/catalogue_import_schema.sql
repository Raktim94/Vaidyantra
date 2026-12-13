-- Versioned catalogue import (issue #56, first adapter). Each batch records its profile,
-- the SHA-256 of the file as received and the outcome of every row. Batches and rows are
-- never edited or deleted. Rejected rows never reach inventory_items.
CREATE TABLE IF NOT EXISTS catalogue_import_batches (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 profile text NOT NULL CHECK (profile = 'catalogue-csv-v1'),
 source_sha256 text NOT NULL CHECK (source_sha256 ~ '^[0-9a-f]{64}$'),
 row_count integer NOT NULL CHECK (row_count >= 0),
 accepted_count integer NOT NULL CHECK (accepted_count >= 0),
 rejected_count integer NOT NULL CHECK (rejected_count >= 0),
 actor_staff_id uuid NOT NULL,
 instance_id uuid NOT NULL,
 request_key text NOT NULL CHECK (length(request_key) BETWEEN 1 AND 128),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 UNIQUE (instance_id, actor_staff_id, request_key)
);
CREATE TABLE IF NOT EXISTS catalogue_import_rows (
 batch_id bigint NOT NULL REFERENCES catalogue_import_batches(id),
 line_no integer NOT NULL CHECK (line_no > 1),
 status text NOT NULL CHECK (status IN ('accepted', 'rejected')),
 reason text NOT NULL,
 name text, form text, strength text, base_unit text,
 item_id bigint REFERENCES inventory_items(id),
 PRIMARY KEY (batch_id, line_no),
 CHECK ((status = 'accepted') = (item_id IS NOT NULL))
);
CREATE OR REPLACE FUNCTION reject_catalogue_import_change() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
    RAISE EXCEPTION 'Catalogue import history is immutable';
END;
$$;
CREATE OR REPLACE TRIGGER immutable_catalogue_import_batches BEFORE UPDATE OR DELETE ON catalogue_import_batches
 FOR EACH ROW EXECUTE FUNCTION reject_catalogue_import_change();
CREATE OR REPLACE TRIGGER immutable_catalogue_import_rows BEFORE UPDATE OR DELETE ON catalogue_import_rows
 FOR EACH ROW EXECUTE FUNCTION reject_catalogue_import_change();

-- The audit action list lives in visit_note_schema.sql, which applies last in the concatenated schema.
