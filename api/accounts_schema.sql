-- Real installations: named facility, password accounts, first-run setup.
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS name text CHECK (name IS NULL OR length(btrim(name)) BETWEEN 1 AND 120);
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS setup_completed_at timestamptz;

ALTER TABLE staff_accounts ADD COLUMN IF NOT EXISTS username text CHECK (username IS NULL OR username ~ '^[a-z0-9._-]{3,40}$');
ALTER TABLE staff_accounts ADD COLUMN IF NOT EXISTS password_hash text;
ALTER TABLE staff_accounts ADD COLUMN IF NOT EXISTS must_change_password boolean NOT NULL DEFAULT false;
ALTER TABLE staff_accounts ADD COLUMN IF NOT EXISTS failed_logins integer NOT NULL DEFAULT 0;
ALTER TABLE staff_accounts ADD COLUMN IF NOT EXISTS locked_until timestamptz;
CREATE UNIQUE INDEX IF NOT EXISTS staff_accounts_username_key ON staff_accounts (username) WHERE username IS NOT NULL;

-- Chart numbers are issued by the server in real installations ("Patient 0042").
ALTER TABLE patients DROP CONSTRAINT IF EXISTS patients_alias_check;
ALTER TABLE patients ADD CONSTRAINT patients_alias_check CHECK (alias ~ '^(Demo )?Patient [0-9]{4,9}$');

CREATE TABLE IF NOT EXISTS staff_admin_audit (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
    target_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
    action text NOT NULL CHECK (action IN ('account.created', 'account.role_changed', 'account.disabled', 'account.enabled', 'account.password_reset')),
    detail text,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- A real caregiver is a named person, not a "Demo Caregiver 0000" placeholder.
ALTER TABLE proxy_grants DROP CONSTRAINT IF EXISTS proxy_grants_caregiver_ref_check;
ALTER TABLE proxy_grants ADD CONSTRAINT proxy_grants_caregiver_ref_check CHECK (caregiver_ref ~ '^Demo Caregiver [0-9]{4}$' OR (length(btrim(caregiver_ref)) BETWEEN 2 AND 80 AND caregiver_ref !~ '[[:cntrl:]]'));
