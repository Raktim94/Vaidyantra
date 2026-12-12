"use client";

import { useRef, useState, type FormEvent } from "react";
import { useResource } from "../front-desk/api";
import { facilityClock, patientLabel, services, type Appointment, type SchedulingPolicy } from "../front-desk/model";
import { PersonSelect, useDirectory } from "./directory";

type Task = { id: number; kind: string; title: string; appointmentId: number | null; ownerStaffId: string; pendingOwnerId: string | null; escalationStaffId: string | null; status: string; dueAt: string; overdue: boolean; escalatedAt: string | null; evidence: string | null; version: number };
type Intent = { id: number; taskId: number; purpose: string; state: string; attempts: number; reviewCycle: number };

const words = (value: string) => value.replaceAll("_", " ");

// Shared work with explicit ownership. An offer moves nothing until the receiver
// accepts, and notification intents are shown as intents: nothing is delivered.
export function Tasks({ staffId, instance, csrf, onExpired }: { staffId: string; instance: string; csrf: string; onExpired: () => void }) {
  const keys = useRef(new Map<string, string>());
  const [status, setStatus] = useState("open");
  const [mine, setMine] = useState(true);
  const [tasks, setTasks] = useState<Task[] | null>(null);
  const [inbox, setInbox] = useState<Intent[]>([]);
  const [review, setReview] = useState<Intent[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [kind, setKind] = useState("callback");
  const [title, setTitle] = useState("");
  const [due, setDue] = useState("");
  const [appointmentId, setAppointmentId] = useState("");
  const [visitDate, setVisitDate] = useState("");
  const [visitPickerOpen, setVisitPickerOpen] = useState(false);
  const policy = useResource<SchedulingPolicy>(visitPickerOpen ? "scheduling-policy" : null, 0);
  const date = visitDate || policy.data?.today;
  const visits = useResource<Appointment[]>(visitPickerOpen && date ? "appointments?date=" + date : null, 0);
  const options = visits.data?.filter(visit => visit.instance === instance) ?? [];
  const chosenVisit = options.find(visit => String(visit.id) === appointmentId);
  const clock = policy.data && facilityClock(policy.data.timeZone);
  const [escalation, setEscalation] = useState("");
  const { people, error: directoryError, nameOf } = useDirectory();
  const [receiver, setReceiver] = useState("");
  const [note, setNote] = useState("");

  async function read<T>(path: string): Promise<T> {
    const response = await fetch(path, { cache: "no-store" });
    if (response.status === 401) { onExpired(); throw new Error("Your staff session expired."); }
    if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "Could not load tasks.");
    return response.json();
  }
  async function load() {
    setBusy(true); setError("");
    try {
      const [list, mineIntents, reviewIntents] = await Promise.all([
        read<Task[]>(`/api/tasks?status=${status}${mine ? "&mine=1" : ""}`), read<Intent[]>("/api/task-notifications"), read<Intent[]>("/api/task-notification-review"),
      ]);
      setTasks(list); setInbox(mineIntents); setReview(reviewIntents);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Could not load tasks."); }
    finally { setBusy(false); }
  }
  // A retried identical request reuses its key and so cannot apply twice.
  async function send(path: string, body: object | null, success: string, reset: () => void, keyed = true) {
    if (busy) return;
    const signature = `${path} ${JSON.stringify(body)}`;
    const key = keys.current.get(signature) ?? crypto.randomUUID();
    keys.current.set(signature, key);
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch(path, { method: "POST", headers: { ...(body ? { "Content-Type": "application/json" } : {}), "X-CSRF-Token": csrf, "Demo-Instance": instance, ...(keyed ? { "Idempotency-Key": key } : {}) }, ...(body ? { body: JSON.stringify(body) } : {}) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        if (response.status >= 400 && response.status < 500) keys.current.delete(signature);
        throw new Error((await response.json().catch(() => null))?.error ?? "The result is unknown. Submit the same request again to confirm it.");
      }
      keys.current.delete(signature); reset(); setMessage(success);
      const [list, mineIntents, reviewIntents] = await Promise.all([
        read<Task[]>(`/api/tasks?status=${status}${mine ? "&mine=1" : ""}`), read<Intent[]>("/api/task-notifications"), read<Intent[]>("/api/task-notification-review"),
      ]);
      setTasks(list); setInbox(mineIntents); setReview(reviewIntents);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Submit the same request again."); }
    finally { setBusy(false); }
  }
  const act = (task: Task, action: string, success: string, extra: object = {}) =>
    void send(`/api/tasks/${task.id}/actions`, { action, note: note.trim(), expectedVersion: task.version, ...extra }, success, () => { setNote(""); setReceiver(""); });
  function create(event: FormEvent) {
    event.preventDefault();
    if (appointmentId && !chosenVisit) return;
    void send("/api/tasks", { kind, title: title.trim(), dueAt: new Date(due).toISOString(), ...(appointmentId ? { appointmentId: Number(appointmentId) } : {}), ...(escalation.trim() ? { escalationStaffId: escalation.trim() } : {}) },
      "Task created.", () => { setTitle(""); setDue(""); setAppointmentId(""); setEscalation(""); });
  }

  return <section aria-labelledby="tasks-heading"><h2 id="tasks-heading">Shared tasks</h2>
    <p>Signed in as {nameOf(staffId)}. Notification intents are recorded but never sent.</p>{directoryError && <p role="alert">{directoryError}</p>}
    <form onSubmit={create}>
      <label>Task type <select value={kind} onChange={(event) => setKind(event.target.value)}>{["callback", "handoff", "follow_up", "other"].map((item) => <option key={item} value={item}>{words(item)}</option>)}</select></label>
      <label>Title <input value={title} maxLength={200} onChange={(event) => setTitle(event.target.value)} required /></label>
      <label>Due <input type="datetime-local" value={due} onChange={(event) => setDue(event.target.value)} required /></label>
      <details onToggle={(event) => { if (event.currentTarget.open) setVisitPickerOpen(true); }}>
        <summary>{chosenVisit ? "Visit: " + patientLabel(chosenVisit) : "Attach an appointment (optional)"}</summary>
        <label>Visit date <input type="date" value={date ?? ""} onChange={(event) => { setVisitDate(event.target.value); setAppointmentId(""); }} /></label>
        <div className="field"><label htmlFor="task-appointment">Appointment</label><select id="task-appointment" value={appointmentId} disabled={!visits.ready} onChange={(event) => setAppointmentId(event.target.value)}>
          <option value="">No appointment</option>
          {options.map(visit => <option key={visit.id} value={visit.id}>{patientLabel(visit)} · {clock?.time(new Date(visit.startsAt))} · {services[visit.service]}</option>)}
        </select></div>
        {(policy.error || visits.error) && <p role="alert">Appointments could not load. Choose another date or refresh the workspace.</p>}
        {visits.ready && !options.length && <p>No appointments for this date.</p>}
      </details>
      <PersonSelect label="Escalation contact (optional)" value={escalation} onChange={setEscalation} people={people} exclude={staffId} emptyLabel="No escalation contact" />
      <button disabled={busy || !title.trim() || !due || Boolean(appointmentId && !chosenVisit)}>Create task</button>
    </form>
    <form onSubmit={(event) => { event.preventDefault(); void load(); }}>
      <label>Show <select value={status} onChange={(event) => setStatus(event.target.value)}><option value="open">Open</option><option value="completed">Completed</option><option value="cancelled">Cancelled</option></select></label>
      <label><input type="checkbox" checked={mine} onChange={(event) => setMine(event.target.checked)} /> Only tasks involving me</label>
      <button disabled={busy}>Load tasks</button>
    </form>
    {error && <p role="alert">{error}</p>}{message && <p role="status">{message}</p>}
    {tasks && <>
      <label>Note (required to complete or cancel) <input value={note} maxLength={500} onChange={(event) => setNote(event.target.value)} /></label>
      <PersonSelect label="Colleague for handoff or escalation" value={receiver} onChange={setReceiver} people={people} exclude={staffId} emptyLabel="Choose a colleague" />
      {tasks.length === 0 ? <p>No tasks.</p> : <ul>{tasks.map((task) => {
        const owner = task.ownerStaffId === staffId, offered = task.pendingOwnerId === staffId, open = task.status === "open";
        return <li key={task.id}><strong>{task.title}</strong> · {words(task.kind)} · {task.status} · due {new Date(task.dueAt).toLocaleString()}{task.overdue ? " (overdue)" : ""}
          {" "}· owner {owner ? "you" : nameOf(task.ownerStaffId)} · escalation contact {task.escalationStaffId ? nameOf(task.escalationStaffId) : "none"}{task.pendingOwnerId && <> · offered to {offered ? "you" : nameOf(task.pendingOwnerId)}</>}{task.escalatedAt && <> · escalated</>}{task.evidence && <> · {task.evidence}</>}
          {open && <>
            {owner && !task.pendingOwnerId && <button className="secondary" disabled={busy || !receiver.trim()} onClick={() => act(task, "handoff", "Handoff offered. You stay accountable until it is accepted.", { targetStaffId: receiver.trim() })}>Offer handoff</button>}
            {owner && task.pendingOwnerId && <button className="secondary" disabled={busy} onClick={() => act(task, "withdraw", "Offer withdrawn.")}>Withdraw offer</button>}
            {offered && <><button disabled={busy} onClick={() => act(task, "accept", "Task accepted. You are now accountable.")}>Accept</button><button className="secondary" disabled={busy} onClick={() => act(task, "decline", "Offer declined.")}>Decline</button></>}
            {owner && <button className="secondary" disabled={busy || !receiver.trim() || receiver === task.escalationStaffId} onClick={() => act(task, "change_escalation", "Escalation contact changed. Escalate again when needed.", { targetStaffId: receiver.trim() })}>Set escalation contact to selected colleague</button>}
            {owner && (task.overdue || task.pendingOwnerId) && task.escalationStaffId && !task.escalatedAt && <button className="secondary" disabled={busy} onClick={() => act(task, "escalate", "Escalation recorded for the contact.")}>Escalate</button>}
            {owner && <button disabled={busy || !note.trim()} onClick={() => act(task, "complete", "Task completed.")}>Complete</button>}
            <button className="secondary" disabled={busy || !note.trim()} onClick={() => { if (window.confirm(`Cancel "${task.title}"?`)) act(task, "cancel", "Task cancelled."); }}>Cancel task</button>
          </>}
        </li>; })}</ul>}
      <h3>Notification intents for you</h3>
      {inbox.length === 0 ? <p>None waiting.</p> : <ul>{inbox.map((item) => <li key={item.id}>Task {item.taskId} · {words(item.purpose)} · {item.state}
        <button className="secondary" disabled={busy || item.state === "review"} onClick={() => void send(`/api/task-notifications/${item.id}/acknowledge`, null, "Acknowledged.", () => {}, false)}>Acknowledge</button></li>)}</ul>}
      <h3>Notifications waiting for your review</h3>
      {review.length === 0 ? <p>None waiting.</p> : <ul>{review.map((item) => <li key={item.id}>Task {item.taskId} · {words(item.purpose)} · {item.attempts} failed attempts
        <button disabled={busy} onClick={() => void send(`/api/task-notifications/${item.id}/requeue`, { reviewCycle: item.reviewCycle }, "Requeued for a fresh run of attempts.", () => {})}>Requeue</button></li>)}</ul>}
    </>}
  </section>;
}
