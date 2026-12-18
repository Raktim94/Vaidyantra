-- Hospital profile, departments, and department membership for one self-hosted facility.
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS facility_type text CHECK (facility_type IS NULL OR facility_type IN ('clinic','hospital','nursing_home','diagnostic_centre','other'));
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS address text CHECK (address IS NULL OR length(address) <= 300);
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS phone text CHECK (phone IS NULL OR length(phone) <= 40);
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS email text CHECK (email IS NULL OR length(email) <= 120);
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS registration_id text CHECK (registration_id IS NULL OR length(registration_id) <= 60);

-- Off by default: nothing about the facility is public until an administrator turns this on.
ALTER TABLE staff_facility ADD COLUMN IF NOT EXISTS public_listing boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS facility_departments (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    facility_id uuid NOT NULL REFERENCES staff_facility(id),
    name text NOT NULL CHECK (length(btrim(name)) BETWEEN 2 AND 60 AND name !~ '[[:cntrl:]]'),
    kind text NOT NULL CHECK (kind IN ('reception','outpatient','laboratory','pharmacy','billing','stores','inpatient','radiology','other')),
    active boolean NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE UNIQUE INDEX IF NOT EXISTS facility_departments_name_key ON facility_departments (facility_id, lower(btrim(name)));

-- A staff member belongs to at most one department at the facility; role still decides what they may do.
ALTER TABLE staff_grants ADD COLUMN IF NOT EXISTS department_id bigint REFERENCES facility_departments(id);

CREATE TABLE IF NOT EXISTS facility_audit (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    actor_staff_id uuid NOT NULL REFERENCES staff_accounts(id),
    action text NOT NULL CHECK (action IN ('facility.setup_completed','facility.profile_updated','department.created','department.updated','account.department_changed')),
    detail text,
    recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);

-- Which department a visit belongs to. Optional: bookings made without one are reported as "No department".
ALTER TABLE appointments ADD COLUMN IF NOT EXISTS department_id bigint REFERENCES facility_departments(id);
ALTER TABLE booking_holds ADD COLUMN IF NOT EXISTS department_id bigint REFERENCES facility_departments(id);
CREATE INDEX IF NOT EXISTS appointments_department_day ON appointments (department_id, starts_at);
