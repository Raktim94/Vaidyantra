export type Patient = { id: number; alias: string; instance: string; fullName?: string };
export const services = { general: "General outpatient", "follow-up": "Follow-up" };
export const statuses = { scheduled: "Scheduled", checked_in: "Checked in", handed_off: "Handed off", cancelled: "Cancelled", late: "Arrived late", no_show: "No-show" };
export type Service = keyof typeof services;
export type Status = keyof typeof statuses;
export type Appointment = { id: number; instance: string; alias: string; fullName?: string; service: Service; startsAt: string; status: Status; waitingSince?: string };
export type Slot = { durationMinutes: number; remaining: number; localTime: string; policyVersion: number; available: boolean; reason?: string };
export type AppointmentEvent = { id: number; status: Status; recordedAt: string };
export type Booking = { patientId: number; service: Service; localTime: string; policyVersion?: number; departmentId?: number };
export type SchedulingPolicy = { opensMinute: number; closesMinute: number; slotMinutes: number; timeZone: string; today: string };

export function clockTime(minute: number) {
  return [Math.floor(minute / 60), minute % 60].map((part) => String(part).padStart(2, "0")).join(":");
}

export function facilityClock(timeZone: string) {
  const time = new Intl.DateTimeFormat("en-IN", { timeZone, hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZoneName: "short" });
  const event = new Intl.DateTimeFormat("en-IN", { timeZone, dateStyle: "medium", timeStyle: "long" });
  const long = new Intl.DateTimeFormat("en-IN", { timeZone, timeZoneName: "long" });
  const now = new Date();
  return {
    time: time.format,
    event: event.format,
    name: long.formatToParts(now).find((part) => part.type === "timeZoneName")?.value ?? timeZone,
  };
}

export function patientLabel(patient: { alias: string; fullName?: string }) {
  return patient.fullName ? `${patient.fullName} · ${patient.alias}` : patient.alias;
}

export function patientSearch(query: string) {
  return !query || /^\d{4}$/.test(query)
    ? { path: "patients?code=" + encodeURIComponent(query), query: undefined }
    : { path: "patients/search", query };
}
