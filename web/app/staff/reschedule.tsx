"use client";

import { useT } from "../i18n";
import { useState, type FormEvent } from "react";

import { patientLabel } from "../front-desk/model";

type Slot = { localTime: string; policyVersion: number; available: boolean; reason?: string };
type Appointment = { id: number; instance: string; alias: string; fullName?: string; service: string; status: string };

// Selection is advisory: the server rechecks policy and capacity when moving.
export function Reschedule({ startOpen, appointment, onMove, onExpired, disabled }: { startOpen?: boolean; appointment: Appointment; onMove: (target: { localTime: string; policyVersion: number }) => void; onExpired: () => void; disabled: boolean }) {
  const { t } = useT();
  const [date, setDate] = useState("");
  const [slots, setSlots] = useState<Slot[] | null>(null);
  const [selection, setSelection] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  async function find(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setLoading(true); setError(""); setSlots(null); setSelection("");
    try {
      const response = await fetch(`/api/availability?date=${encodeURIComponent(date)}&service=${encodeURIComponent(appointment.service)}`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error(t("Availability is unavailable. Check the session and date, then retry."));
      setSlots(await response.json());
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Availability is unavailable."); }
    finally { setLoading(false); }
  }
  const chosen = slots?.find((slot) => slot.localTime === selection && slot.available);
  return <details open={startOpen || undefined}><summary>{t("Find a replacement time for {patient}", { patient: patientLabel(appointment) })}</summary>
    <form onSubmit={(event) => void find(event)}><label>{t("Replacement date")} <input type="date" disabled={loading || disabled} value={date} onChange={(event) => { setDate(event.target.value); setSlots(null); setSelection(""); setError(""); }} required /></label><button disabled={loading || disabled}>{t("Find times")}</button></form>
    {loading && <p role="status">{t("Finding replacement times…")}</p>}
    {error && <p role="alert">{error}</p>}
    {slots !== null && !slots.some((slot) => slot.available) && <p role="status">{t("No replacement times are available for this date. Choose another date.")}</p>}
    {slots !== null && slots.length > 0 && <><label>{t("Replacement time")} <select value={selection} onChange={(event) => setSelection(event.target.value)}><option value="">{t("Choose a time")}</option>{slots.map((slot) => <option key={slot.localTime} value={slot.localTime} disabled={!slot.available}>{slot.localTime}{slot.reason ? ` · ${t(slot.reason)}` : ""}</option>)}</select></label><button disabled={!chosen || loading || disabled} onClick={() => { if (chosen && window.confirm(t("Move {patient} to {date} at {time}?", { patient: patientLabel(appointment), date, time: chosen.localTime }))) onMove({ localTime: `${date}T${chosen.localTime}`, policyVersion: chosen.policyVersion }); }}>{t("Move appointment")}</button></>}
  </details>;
}
