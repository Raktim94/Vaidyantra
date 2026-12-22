-- Earlier role checks are NOT VALID so they can be reapplied to an installation
-- that already has newer roles. This final check validates the complete list.
ALTER TABLE staff_grants DROP CONSTRAINT IF EXISTS staff_grants_role_check,
 ADD CONSTRAINT staff_grants_role_check CHECK (role IN ('receptionist','reception_viewer','scheduling_admin','identity_steward','stores_manager','stores_viewer','doctor','nurse','facility_admin','lab_technician','pharmacist','bed_manager','housekeeping'));
