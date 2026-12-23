-- Authoritative, LAST reset of the audit action list. Add every new audit action here.
-- Earlier resets in other schema files stay NOT VALID so reapplying them cannot reject newer rows.
ALTER TABLE staff_reception_audit DROP CONSTRAINT IF EXISTS staff_reception_audit_action_check,
 ADD CONSTRAINT staff_reception_audit_action_check CHECK (action IN (
  'patient.register', 'patient.amend_birth_date', 'patient.add_contact', 'patient.retire_contact',
  'patient.reconcile', 'appointment.book', 'appointment.hold', 'appointment.checked_in',
  'appointment.handed_off', 'appointment.cancelled', 'appointment.late', 'appointment.no_show',
  'appointment.sensitivity', 'proxy.grant', 'proxy.change', 'proxy.issue_access',
  'task.create', 'task.change', 'notification.record', 'inventory.item.create',
  'inventory.receipt.create', 'inventory.item.approve', 'inventory.receipt.inspect', 'inventory.transfer.dispatch',
  'inventory.transfer.receive', 'inventory.discrepancy.claim', 'inventory.discrepancy.reclaim', 'inventory.discrepancy.resolve',
  'inventory.writeoff.request', 'inventory.writeoff.approve',
  'inventory.quarantine.recall', 'inventory.quarantine.cold_chain_exception', 'inventory.quarantine.released', 'visit_note.signed',
  'inventory.catalogue_import', 'patient.registration_review', 'lab.order', 'lab.collect',
  'lab.result', 'lab.reject', 'lab.resolve', 'lab.takeover',
  'emergency.create', 'emergency.change', 'emergency.intervals',
  'sendout.create', 'sendout.dispatch', 'sendout.receive', 'lab.acknowledge',
  'equipment.create', 'equipment.change', 'outage.report', 'outage.resolve',
  'incident.create', 'incident.change', 'nursing.observation', 'nursing.handoff', 'nursing.ack',
  'procurement.request.create', 'procurement.request.approve', 'procurement.request.reject', 'procurement.request.order'
 )) NOT VALID;
