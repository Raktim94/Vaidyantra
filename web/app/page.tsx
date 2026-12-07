"use client";

import { useEffect, useState, type FormEvent } from "react";

type Patient = { id: number; alias: string };
type Appointment = { id: number; alias: string; service: keyof typeof services; startsAt: string; status: keyof typeof statuses };

const services = { general: "General outpatient", "follow-up": "Follow-up" };
const statuses = { scheduled: "Scheduled", checked_in: "Checked in", handed_off: "Handed off", cancelled: "Cancelled" };
const zone = "Asia/Kolkata";
const dateFormat = new Intl.DateTimeFormat("sv-SE", { timeZone: zone, dateStyle: "short" });
const timeFormat = new Intl.DateTimeFormat("en-IN", { timeZone: zone, hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
const slots = Array.from({ length: 20 }, (_, i) => String(8 + Math.floor(i / 2)).padStart(2, "0") + (i % 2 ? ":30" : ":00"));

async function api<T>(path: string, signal?: AbortSignal, change?: { method: string; data: object }): Promise<T> {
  const response = await fetch("/api/" + path, {
    signal,
    ...(change ? { method: change.method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(change.data) } : {}),
  });
  if (!response.ok) {
    const issue = await response.json().catch(() => null);
    throw new Error(issue?.error ?? "The front desk service is unavailable.");
  }
  return response.json();
}

export default function FrontDesk() {
  const [date, setDate] = useState("");
  const [revision, setRevision] = useState(0);
  const [code, setCode] = useState("");
  const [patientCode, setPatientCode] = useState("");
  const [patients, setPatients] = useState<Patient[]>([]);
  const [selected, setSelected] = useState("");
  const [queue, setQueue] = useState<Appointment[]>([]);
  const [loadedDate, setLoadedDate] = useState("");
  const [busy, setBusy] = useState(false);
  const [notice, setNotice] = useState("");
  const [failure, setFailure] = useState("");
  const [patientError, setPatientError] = useState("");
  const [queueError, setQueueError] = useState("");

  useEffect(() => { setDate(dateFormat.format(new Date())); }, []);
  useEffect(() => {
    const request = new AbortController();
    api<Patient[]>("patients?code=" + encodeURIComponent(patientCode), request.signal)
      .then((rows) => { setPatients(rows); setPatientError(""); })
      .catch(() => { if (!request.signal.aborted) setPatientError("Could not load the patient register."); });
    return () => request.abort();
  }, [revision, patientCode]);
  useEffect(() => {
    if (!date) return;
    const request = new AbortController();
    api<Appointment[]>("appointments?date=" + encodeURIComponent(date), request.signal)
      .then((rows) => { setQueue(rows); setLoadedDate(date); setQueueError(""); })
      .catch(() => { if (!request.signal.aborted) setQueueError("Could not load the appointment queue."); });
    return () => request.abort();
  }, [revision, date]);

  async function change(action: () => Promise<void>, message: string) {
    setBusy(true);
    setNotice("");
    setFailure("");
    try {
      await action();
      setRevision((current) => current + 1);
      setNotice(message);
    } catch (error) {
      setFailure(error instanceof Error ? error.message : "The request failed.");
    } finally {
      setBusy(false);
    }
  }

  function register(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    void change(async () => {
      const patient = await api<Patient>("patients", undefined, { method: "POST", data: { code } });
      setPatientCode("");
      setSelected(String(patient.id));
      setCode("");
    }, "Patient registered.");
  }

  function book(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = new FormData(event.currentTarget);
    void change(async () => {
      await api("appointments", undefined, { method: "POST", data: {
        patientId: Number(selected), service: form.get("service"), localTime: date + "T" + form.get("slot"),
      } });
    }, "Appointment booked.");
  }

  function update(id: number, alias: string, status: keyof typeof statuses) {
    if (status === "cancelled" && !window.confirm("Cancel the appointment for " + alias + "?")) return;
    void change(async () => {
      await api("appointments/" + id, undefined, { method: "PATCH", data: { status } });
    }, "Appointment marked " + statuses[status].toLowerCase() + ".");
  }

  return (
    <main>
      <header><p>HOSPITAL OPERATIONS</p><h1>Front desk</h1><span>Synthetic data demo · India Standard Time</span></header>
      <div className="controls">
        <section>
          <h2>Patient register</h2>
          <form onSubmit={register}>
            <label>New demo patient code<input value={code} onChange={(event) => setCode(event.target.value)} pattern="[0-9]{4}" inputMode="numeric" maxLength={4} placeholder="0042" required /></label>
            <button disabled={busy}>Register patient</button>
          </form>
          <form onSubmit={(event) => { event.preventDefault(); setSelected(""); setPatientCode(String(new FormData(event.currentTarget).get("patientCode"))); }}>
            <label>Find by patient code<input name="patientCode" pattern="[0-9]{4}" inputMode="numeric" maxLength={4} placeholder="All patients" /></label>
            <button className="secondary">Find patients</button>
          </form>
          {patientError && <p role="alert">{patientError}</p>}
        </section>
        <section>
          <h2>Book an appointment</h2>
          <form onSubmit={book}>
            <div className="field"><label htmlFor="booking-patient">Patient</label><select id="booking-patient" value={selected} onChange={(event) => setSelected(event.target.value)} required>
              <option value="">Select a demo patient</option>
              {patients.map((p) => <option key={p.id} value={p.id}>{p.alias}</option>)}
            </select></div>
            <label>Service<select name="service">{Object.entries(services).map(([id, label]) => <option key={id} value={id}>{label}</option>)}</select></label>
            <label>Time<select name="slot">{slots.map((slot) => <option key={slot}>{slot}</option>)}</select></label>
            <button disabled={busy || !date || !selected || Boolean(patientError)}>Book appointment</button>
          </form>
        </section>
      </div>
      <p role="status">{notice}</p>
      {failure && <p role="alert" className="error">{failure}</p>}
      <section>
        <div className="queue-heading">
          <h2>Appointment queue</h2>
          <label>Booking and queue date<input type="date" value={date} onChange={(event) => setDate(event.target.value)} /></label>
          <button className="secondary" onClick={() => setRevision((value) => value + 1)}>Refresh</button>
        </div>
        {queueError ? <p role="alert">{queueError}</p> : !date ? <p>Select a date.</p> : loadedDate !== date ? <p>Loading appointments…</p> : queue.length === 0 ? <p>No appointments for this date.</p> :
          <div className="scroll"><table>
            <thead><tr><th>Time</th><th>Patient</th><th>Service</th><th>Status</th><th>Actions</th></tr></thead>
            <tbody>{queue.map((item) => <tr key={item.id}>
              <td>{timeFormat.format(new Date(item.startsAt))}</td><td>{item.alias}</td><td>{services[item.service]}</td><td>{statuses[item.status]}</td>
              <td>{item.status === "scheduled" && <>
                <button disabled={busy} onClick={() => update(item.id, item.alias, "checked_in")}>Check in</button>{" "}
                <button className="secondary" disabled={busy} onClick={() => update(item.id, item.alias, "cancelled")}>Cancel</button>
              </>}{item.status === "checked_in" && <button disabled={busy} onClick={() => update(item.id, item.alias, "handed_off")}>Hand off</button>}</td>
            </tr>)}</tbody>
          </table></div>}
      </section>
    </main>
  );
}
