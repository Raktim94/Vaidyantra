"use client";

import { useRef, useState, type FormEvent } from "react";
import { useResource } from "../front-desk/api";
import { facilityClock, patientLabel, services, type Appointment, type SchedulingPolicy } from "../front-desk/model";
import { PersonSelect, useDirectory } from "./directory";
import { useT } from "../i18n";

type Task = { id: number; kind: string; title: string; appointmentId: number | null; ownerStaffId: string; pendingOwnerId: string | null; escalationStaffId: string | null; status: string; dueAt: string; overdue: boolean; escalatedAt: string | null; evidence: string | null; version: number; visit?: { alias: string; fullName?: string; service: string; startsAt: string; status: string } };
type Intent = { id: number; taskId: number; purpose: string; state: string; attempts: number; reviewCycle: number };
type TaskEvent = { id: number; action: string; actorId: string; targetId: string | null; note: string; recordedAt: string };

const words = (value: string) => value.replaceAll("_", " ");

// Shared work with explicit ownership. An offer moves nothing until the receiver
// accepts, and notification intents are shown as intents: nothing is delivered.
export function Tasks({ staffId, instance, csrf, onExpired }: { staffId: string; instance: string; csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const keys = useRef(new Map<string, string>());
  const [status, setStatus] = useState("open");
  const [mine, setMine] = useState(true);
  const [overdue, setOverdue] = useState(false);
  const [search, setSearch] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");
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
  const policy = useResource<SchedulingPolicy>("scheduling-policy", 0);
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
        read<Task[]>(`/api/tasks?status=${status}${mine ? "&mine=1" : ""}${overdue ? "&overdue=1" : ""}${search.trim() ? `&title=${encodeURIComponent(search.trim())}` : ""}`), read<Intent[]>("/api/task-notifications"), read<Intent[]>("/api/task-notification-review"),
      ]);
      setTasks(list); setInbox(mineIntents); setReview(reviewIntents); setAppliedSearch(search.trim());
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Could not load tasks."); }
    finally { setBusy(false); }
  }
  async function openNotificationTask(taskId: number) {
    setBusy(true); setError(""); setMessage("");
    try {
      const list = await read<Task[]>(`/api/tasks?taskId=${taskId}`);
      if (!list.length) throw new Error("This task is no longer available.");
      setStatus(list[0].status); setMine(false); setOverdue(false); setSearch(""); setAppliedSearch(""); setTasks(list);
      setMessage("Showing the task linked to the notification. Load tasks to return to the worklist.");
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
        read<Task[]>(`/api/tasks?status=${status}${mine ? "&mine=1" : ""}${overdue ? "&overdue=1" : ""}${appliedSearch ? `&title=${encodeURIComponent(appliedSearch)}` : ""}`), read<Intent[]>("/api/task-notifications"), read<Intent[]>("/api/task-notification-review"),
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

  return <section aria-labelledby="tasks-heading"><h2 id="tasks-heading">{t("Shared tasks")}</h2>
    <p>{t("Signed in as {name}. Notification intents are recorded but never sent.", { name: nameOf(staffId) })}</p>{directoryError && <p role="alert">{directoryError}</p>}
    <form onSubmit={create}>
      <label>{t("Task type")} <select value={kind} onChange={(event) => setKind(event.target.value)}>{["callback", "handoff", "follow_up", "other"].map((item) => <option key={item} value={item}>{t(words(item))}</option>)}</select></label>
      <label>{t("Title")} <input value={title} maxLength={200} onChange={(event) => setTitle(event.target.value)} required /></label>
      <label>{t("Due")} <input type="datetime-local" value={due} onChange={(event) => setDue(event.target.value)} required /></label>
      <details onToggle={(event) => { if (event.currentTarget.open) setVisitPickerOpen(true); }}>
        <summary>{chosenVisit ? t("Visit") + ": " + patientLabel(chosenVisit) : t("Attach an appointment (optional)")}</summary>
        <label>{t("Visit date")} <input type="date" value={date ?? ""} onChange={(event) => { setVisitDate(event.target.value); setAppointmentId(""); }} /></label>
        <div className="field"><label htmlFor="task-appointment">{t("Appointment")}</label><select id="task-appointment" value={appointmentId} disabled={!visits.ready} onChange={(event) => setAppointmentId(event.target.value)}>
          <option value="">{t("No appointment")}</option>
          {options.map(visit => <option key={visit.id} value={visit.id}>{patientLabel(visit)} · {clock?.time(new Date(visit.startsAt))} · {services[visit.service]}</option>)}
        </select></div>
        {(policy.error || visits.error) && <p role="alert">{t("Appointments could not load. Choose another date or refresh the workspace.")}</p>}
        {visits.ready && !options.length && <p>{t("No appointments for this date.")}</p>}
      </details>
      <PersonSelect label={t("Escalation contact (optional)")} value={escalation} onChange={setEscalation} people={people} exclude={staffId} emptyLabel={t("No escalation contact")} />
      <button disabled={busy || !title.trim() || !due || Boolean(appointmentId && !chosenVisit)}>{t("Create task")}</button>
    </form>
    <form onSubmit={(event) => { event.preventDefault(); void load(); }}>
      <label>{t("Show")} <select value={status} onChange={(event) => { setStatus(event.target.value); setOverdue(false); }}><option value="open">{t("open")}</option><option value="completed">{t("completed")}</option><option value="cancelled">{t("cancelled")}</option></select></label>
      <label><input type="checkbox" checked={mine} onChange={(event) => setMine(event.target.checked)} /> {t("Only tasks involving me")}</label>
      <label><input type="checkbox" checked={overdue} disabled={status !== "open"} onChange={(event) => setOverdue(event.target.checked)} /> {t("Only overdue tasks")}</label>
      <label>{t("Search task titles")} <input value={search} maxLength={200} onChange={(event) => setSearch(event.target.value)} /></label>
      <button disabled={busy}>{t("Load tasks")}</button>
    </form>
    {busy && <p role="status">{t("Loading or saving tasks…")}</p>}
    {error && <p role="alert">{t(error)}</p>}{message && <p role="status">{t(message)}</p>}
    {tasks && <>
      <label>{t("Note (required to complete or cancel)")} <input value={note} maxLength={500} onChange={(event) => setNote(event.target.value)} /></label>
      <PersonSelect label={t("Colleague for handoff or escalation")} value={receiver} onChange={setReceiver} people={people} exclude={staffId} emptyLabel={t("Choose a colleague")} />
      {tasks.length === 0 ? <p>{t("No tasks.")}</p> : <ul>{tasks.map((task) => {
        const owner = task.ownerStaffId === staffId, offered = task.pendingOwnerId === staffId, open = task.status === "open";
        return <li key={task.id}><strong>{task.title}</strong> · {t(words(task.kind))} · {t(task.status)} · {t("due")} {new Date(task.dueAt).toLocaleString()}{task.overdue ? " (" + t("overdue") + ")" : ""}
          {task.visit && <span> · {t("Visit")}: {patientLabel(task.visit)} · {t(services[task.visit.service as keyof typeof services] ?? task.visit.service)} · {clock ? clock.event(new Date(task.visit.startsAt)) : new Date(task.visit.startsAt).toISOString()} · {t(words(task.visit.status))}</span>}
          {" "}· {t("owner")} {owner ? t("you") : nameOf(task.ownerStaffId)} · {t("escalation contact")} {task.escalationStaffId ? nameOf(task.escalationStaffId) : t("none")}{task.pendingOwnerId && <> · {t("offered to")} {offered ? t("you") : nameOf(task.pendingOwnerId)}</>}{task.escalatedAt && <> · {t("escalated")}</>}{task.evidence && <> · {task.evidence}</>}
          <TaskHistory taskId={task.id} nameOf={nameOf} onExpired={onExpired} />
          {open && <>
            {owner && !task.pendingOwnerId && <button className="secondary" disabled={busy || !receiver.trim()} onClick={() => act(task, "handoff", "Handoff offered. You stay accountable until it is accepted.", { targetStaffId: receiver.trim() })}>{t("Offer handoff")}</button>}
            {owner && task.pendingOwnerId && <button className="secondary" disabled={busy} onClick={() => act(task, "withdraw", "Offer withdrawn.")}>{t("Withdraw offer")}</button>}
            {offered && <><button disabled={busy} onClick={() => act(task, "accept", "Task accepted. You are now accountable.")}>{t("Accept")}</button><button className="secondary" disabled={busy} onClick={() => act(task, "decline", "Offer declined.")}>{t("Decline")}</button></>}
            {owner && <button className="secondary" disabled={busy || !receiver.trim() || receiver === task.escalationStaffId} onClick={() => act(task, "change_escalation", "Escalation contact changed. Escalate again when needed.", { targetStaffId: receiver.trim() })}>{t("Set escalation contact to selected colleague")}</button>}
            {owner && (task.overdue || task.pendingOwnerId) && task.escalationStaffId && !task.escalatedAt && <button className="secondary" disabled={busy} onClick={() => act(task, "escalate", "Escalation recorded for the contact.")}>{t("Escalate")}</button>}
            {owner && <button disabled={busy || !note.trim()} onClick={() => act(task, "complete", "Task completed.")}>{t("Complete")}</button>}
            <button className="secondary" disabled={busy || !note.trim()} onClick={() => { if (window.confirm(t("Cancel \"{title}\"?", { title: task.title }))) act(task, "cancel", "Task cancelled."); }}>{t("Cancel task")}</button>
          </>}
        </li>; })}</ul>}
      <h3>{t("Notification intents for you")}</h3>
      {inbox.length === 0 ? <p>{t("None waiting.")}</p> : <ul>{inbox.map((item) => <li key={item.id}>{t("Task")} {item.taskId} · {t(words(item.purpose))} · {t(item.state)}
        <button type="button" className="secondary" disabled={busy} onClick={() => void openNotificationTask(item.taskId)}>{t("Show task")}</button>
        <button className="secondary" disabled={busy || item.state === "review"} onClick={() => void send(`/api/task-notifications/${item.id}/acknowledge`, null, "Acknowledged.", () => {}, false)}>{t("Acknowledge")}</button></li>)}</ul>}
      <h3>{t("Notifications waiting for your review")}</h3>
      {review.length === 0 ? <p>{t("None waiting.")}</p> : <ul>{review.map((item) => <li key={item.id}>{t("Task")} {item.taskId} · {t(words(item.purpose))} · {t("{n} failed attempts", { n: item.attempts })}
        <button type="button" className="secondary" disabled={busy} onClick={() => void openNotificationTask(item.taskId)}>{t("Show task")}</button>
        <button disabled={busy} onClick={() => void send(`/api/task-notifications/${item.id}/requeue`, { reviewCycle: item.reviewCycle }, "Requeued for a fresh run of attempts.", () => {})}>{t("Requeue")}</button></li>)}</ul>}
    </>}
  </section>;
}

function TaskHistory({ taskId, nameOf, onExpired }: { taskId: number; nameOf: (id: string) => string; onExpired: () => void }) {
  const { t } = useT();
  const [events, setEvents] = useState<TaskEvent[] | null>(null);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(false);
  async function load() {
    setLoading(true); setError("");
    try {
      const response = await fetch(`/api/tasks/${taskId}/events`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error("Task history could not be loaded.");
      setEvents(await response.json() as TaskEvent[]);
    } catch { setError("Task history could not be loaded."); }
    finally { setLoading(false); }
  }
  return <details onToggle={(event) => { if (event.currentTarget.open) void load(); }}>
    <summary>{t("Task history")}</summary>
    {loading && <p role="status">{t("Loading task history…")}</p>}
    {error && <p role="alert">{t(error)} <button type="button" onClick={() => void load()}>{t("Retry")}</button></p>}
    {events && <><p className="help"><button type="button" onClick={() => void load()} disabled={loading}>{t("Refresh")}</button></p>
      <ol>{events.map((event) => <li key={event.id}>{t(words(event.action))} · {nameOf(event.actorId)}{event.targetId && <> → {nameOf(event.targetId)}</>} · {new Date(event.recordedAt).toLocaleString()}{event.note && <> · {event.note}</>}</li>)}</ol></>}
  </details>;
}
