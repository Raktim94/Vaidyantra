-- Patient accounts, dependents and online booking requests. Used only while the facility
-- has switched its public listing on. A booking request is not an appointment: reception
-- confirms or declines it, and capacity is still enforced by the normal booking path.
CREATE TABLE IF NOT EXISTS customer_accounts (
  id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
  email text NOT NULL CHECK (email = lower(email) AND length(email) BETWEEN 5 AND 254),
  display_name text NOT NULL CHECK (length(display_name) BETWEEN 2 AND 80),
  phone text CHECK (phone IS NULL OR length(phone) BETWEEN 6 AND 24),
  password_hash text NOT NULL,
  failed_logins integer NOT NULL DEFAULT 0,
  locked_until timestamptz,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX IF NOT EXISTS customer_accounts_email_idx ON customer_accounts(email);
CREATE TABLE IF NOT EXISTS customer_sessions (
  token_hash bytea PRIMARY KEY,
  account_id uuid NOT NULL REFERENCES customer_accounts(id) ON DELETE CASCADE,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  expires_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS customer_sessions_account_idx ON customer_sessions(account_id);
CREATE TABLE IF NOT EXISTS customer_dependents (
  id bigserial PRIMARY KEY,
  account_id uuid NOT NULL REFERENCES customer_accounts(id) ON DELETE CASCADE,
  full_name text NOT NULL CHECK (length(full_name) BETWEEN 2 AND 80),
  birth_date date NOT NULL,
  relationship text NOT NULL CHECK (relationship IN ('child','spouse','parent','other')),
  created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
  retired_at timestamptz
);
CREATE INDEX IF NOT EXISTS customer_dependents_account_idx ON customer_dependents(account_id) WHERE retired_at IS NULL;
CREATE TABLE IF NOT EXISTS online_booking_requests (
  id bigserial PRIMARY KEY,
  account_id uuid NOT NULL REFERENCES customer_accounts(id) ON DELETE CASCADE,
  dependent_id bigint REFERENCES customer_dependents(id),
  department_id bigint REFERENCES facility_departments(id),
  preferred_date date NOT NULL,
  preferred_window text NOT NULL CHECK (preferred_window IN ('morning','afternoon','any')),
  reason text NOT NULL CHECK (length(reason) BETWEEN 3 AND 300),
  contact_phone text CHECK (contact_phone IS NULL OR length(contact_phone) BETWEEN 6 AND 24),
  status text NOT NULL DEFAULT 'requested' CHECK (status IN ('requested','confirmed','declined','cancelled')),
  response_note text CHECK (response_note IS NULL OR length(response_note) BETWEEN 3 AND 300),
  decided_by uuid,
  decided_at timestamptz,
  version integer NOT NULL DEFAULT 1,
  created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX IF NOT EXISTS online_booking_requests_open_idx ON online_booking_requests(created_at) WHERE status='requested';
CREATE INDEX IF NOT EXISTS online_booking_requests_account_idx ON online_booking_requests(account_id, created_at DESC);
