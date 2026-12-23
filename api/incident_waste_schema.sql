ALTER TABLE incidents
 ADD COLUMN IF NOT EXISTS container_ref text CHECK (length(container_ref) <= 40),
 ADD COLUMN IF NOT EXISTS location text CHECK (length(location) <= 60),
 ADD COLUMN IF NOT EXISTS exposure boolean;

ALTER TABLE incidents DROP CONSTRAINT IF EXISTS incidents_kind_check,
 ADD CONSTRAINT incidents_kind_check CHECK (
   kind IN ('incident','complaint','waste','sharps')
   AND (kind IN ('waste','sharps') OR (container_ref IS NULL AND location IS NULL))
   AND (kind = 'sharps' OR exposure IS NULL)
   AND (exposure IS NOT TRUE OR severity = 'high')
 ) NOT VALID;
ALTER TABLE incidents VALIDATE CONSTRAINT incidents_kind_check;
