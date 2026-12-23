export const roleNames: Record<string, string> = {
  facility_admin: "Administrator", receptionist: "Receptionist", reception_viewer: "Reception viewer", identity_steward: "Identity steward",
  scheduling_admin: "Scheduling administrator", doctor: "Doctor", nurse: "Nurse", lab_technician: "Laboratory technician", pharmacist: "Pharmacist", stores_manager: "Stores manager", stores_viewer: "Stores viewer", bed_manager: "Bed manager", housekeeping: "Housekeeping",
};

// Department matching is currently enforced for these selected assignments only.
export function departmentScopeHint(role: string, assigned: boolean): string {
  if (role === "housekeeping") return assigned ? "Cleaning tasks are limited to the selected inpatient department." : "Select an inpatient department to work on cleaning tasks.";
  if (role === "nurse") return assigned
    ? "This assignment can access visits in the selected department. Beds need an inpatient department."
    : "Without a department, this assignment can access only unassigned visits. Beds need an inpatient department.";
  if (role === "doctor") return assigned
    ? "This assignment can access visits in the selected department, subject to its role."
    : "Without a department, this assignment can access only unassigned visits, subject to its role.";
  if (role === "lab_technician") return assigned
    ? "This assignment can work on laboratory orders in the selected department."
    : "Without a department, this assignment can work only on unassigned laboratory orders.";
  return "Department selection does not limit this role's other permissions in the current version.";
}

export function canRecordEquipment(role: string) {
  return ["facility_admin", "doctor", "nurse", "lab_technician", "housekeeping"].includes(role);
}
