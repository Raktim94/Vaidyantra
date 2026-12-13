-- An identity steward resolves identity and authority decisions a receptionist cannot.
ALTER TABLE staff_grants DROP CONSTRAINT IF EXISTS staff_grants_role_check,
 ADD CONSTRAINT staff_grants_role_check CHECK (role IN ('receptionist','reception_viewer','scheduling_admin','identity_steward','stores_manager','stores_viewer','doctor','facility_admin')) NOT VALID;
