"use client";

import { useState, type FormEvent } from "react";

import { patientLabel } from "../front-desk/model";

type Slot = { localTime: string; policyVersion: number; available: boolean; reason?: string };
type Appointment = { id: number; instance: string; alias: string; fullName?: string; service: string; status: string };

// Selection is advisory: the server rechecks policy and capacity when moving.
export function Reschedule({ appointment, onMove, onExpired, disabled }: { appointment: Appointment; onMove: (target: { localTime: string; policyVersion: number }) => void; onExpired: () => void; disabled: boolean }) {
  const [date, setDate] = useState("");
  const [slots, setSlots] = useState<Slot[]>([]);
  const [selection, setSelection] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  async function find(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setLoading(true); setError(""); setSlots([]); setSelection("");
    try {
      const response = await fetch(`/api/availability?date=${encodeURIComponent(date)}&service=${encodeURIComponent(appointment.service)}`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error("Availability is unavailable. Check the session and date, then retry.");
      setSlots(await response.json());
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Availability is unavailable."); }
    finally { setLoading(false); }
  }
  const chosen = slots.find((slot) => slot.localTime === selection && slot.available);
  return <details><summary>Find a replacement time for {patientLabel(appointment)}</summary>
    <form onSubmit={(event) => void find(event)}><label>Replacement date <input type="date" disabled={loading || disabled} value={date} onChange={(event) => { setDate(event.target.value); setSlots([]); setSelection(""); }} required /></label><button disabled={loading || disabled}>Find times</button></form>
    {error && <p role="alert">{error}</p>}
    {slots.length > 0 && <><label>Replacement time <select value={selection} onChange={(event) => setSelection(event.target.value)}><option value="">Choose a time</option>{slots.map((slot) => <option key={slot.localTime} value={slot.localTime} disabled={!slot.available}>{slot.localTime}{slot.reason ? ` · ${slot.reason}` : ""}</option>)}</select></label><button disabled={!chosen || loading || disabled} onClick={() => { if (chosen && window.confirm(`Move ${patientLabel(appointment)} to ${date} at ${chosen.localTime}?`)) onMove({ localTime: `${date}T${chosen.localTime}`, policyVersion: chosen.policyVersion }); }}>Move appointment</button></>}
  </details>;
}
