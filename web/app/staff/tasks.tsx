"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useResource } from "../front-desk/api";
import { facilityClock, patientLabel, services, type Appointment, type SchedulingPolicy } from "../front-desk/model";
import { PersonSelect, useDirectory } from "./directory";
import { useT } from "../i18n";

type Task = { id: number; kind: string; title: string; appointmentId: number | null; originStaffId: string; ownerStaffId: string; pendingOwnerId: string | null; escalationStaffId: string | null; status: string; dueAt: string; overdue: boolean; escalatedAt: string | null; evidence: string | null; version: number; visit?: { alias: string; fullName?: string; service: string; startsAt: string; status: string } };
type Intent = { id: number; taskId: number; purpose: string; state: string; attempts: number; reviewCycle: number };
type TaskEvent = { id: number; action: string; actorId: string | null; targetId: string | null; note: string; recordedAt: string };

const words = (value: string) => value.replaceAll("_", " ");

// Shared work with explicit ownership. An offer moves nothing until the receiver
// accepts. Notifications are delivered to the recipient's in-app inbox.
export function Tasks({ staffId, instance, csrf, onExpired }: { staffId: string; instance: string; csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const keys = useRef(new Map<string, string>());
  const refreshGeneration = useRef(0);
  const [status, setStatus] = useState("open");
  const [mine, setMine] = useState(true);
  const [overdue, setOverdue] = useState(false);
  const [search, setSearch] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");
  const [tasks, setTasks] = useState<Task[] | null>(null);
  const [tasksStale, setTasksStale] = useState(false);
  const [inbox, setInbox] = useState<Intent[]>([]);
  const [review, setReview] = useState<Intent[]>([]);
  const [inboxError, setInboxError] = useState(false);
  const [reviewError, setReviewError] = useState(false);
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
  async function refreshNotifications(generation: number, isActive: () => boolean = () => true) {
    const [inboxResult, reviewResult] = await Promise.allSettled([
      read<Intent[]>("/api/task-notifications"), read<Intent[]>("/api/task-notification-review"),
    ]);
    if (!isActive() || generation !== refreshGeneration.current) return;
    if (inboxResult.status === "fulfilled") { setInbox(inboxResult.value); setInboxError(false); }
    else setInboxError(true);
    if (reviewResult.status === "fulfilled") { setReview(reviewResult.value); setReviewError(false); }
    else setReviewError(true);
  }
  async function load() {
    const generation = ++refreshGeneration.current;
    setBusy(true); setError("");
    try {
      const [list] = await Promise.allSettled([
        read<Task[]>(`/api/tasks?status=${status}${mine ? "&mine=1" : ""}${overdue ? "&overdue=1" : ""}${search.trim() ? `&title=${encodeURIComponent(search.trim())}` : ""}`),
        refreshNotifications(generation),
      ]);
      if (list.status === "rejected") throw list.reason;
      setTasks(list.value); setTasksStale(false); setAppliedSearch(search.trim());
    } catch (failure) { setTasksStale(true); setError(failure instanceof Error ? failure.message : "Could not load tasks."); }
    finally { setBusy(false); }
  }
  // Delivery and review can change asynchronously after the worklist is opened.
  useEffect(() => {
    if (tasks === null || busy) return;
    let active = true;
    let refreshing = false;
    const timer = window.setInterval(() => {
      if (refreshing) return;
      refreshing = true;
      void refreshNotifications(refreshGeneration.current, () => active).finally(() => { refreshing = false; });
    }, 2000);
    return () => { active = false; window.clearInterval(timer); };
  }, [tasks === null, onExpired, busy]);

  async function openNotificationTask(taskId: number) {
    refreshGeneration.current++;
    setBusy(true); setError(""); setMessage("");
    try {
      const list = await read<Task[]>(`/api/tasks?taskId=${taskId}`);
      if (!list.length) throw new Error("This task is no longer available.");
      setStatus(list[0].status); setMine(false); setOverdue(false); setSearch(""); setAppliedSearch(""); setTasks(list); setTasksStale(false);
      setMessage("Showing the task linked to the notification. Load tasks to return to the worklist.");
    } catch (failure) { setTasksStale(true); setError(failure instanceof Error ? failure.message : "Could not load tasks."); }
    finally { setBusy(false); }
  }
  // A retried identical request reuses its key and so cannot apply twice.
  async function send(path: string, body: object | null, success: string, reset: () => void, keyed = true) {
    if (busy) return;
    refreshGeneration.current++;
    const signature = `${path} ${JSON.stringify(body)}`;
    const key = keys.current.get(signature) ?? crypto.randomUUID();
    keys.current.set(signature, key);
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch(path, { method: "POST", headers: { ...(body ? { "Content-Type": "application/json" } : {}), "X-CSRF-Token": csrf, "Demo-Instance": instance, ...(keyed ? { "Idempotency-Key": key } : {}) }, ...(body ? { body: JSON.stringify(body) } : {}) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        if (response.status >= 400 && response.status < 500) keys.current.delete(signature);
        // A conflict may mean another staff member changed ownership or the
        // task version. Keep the last known accountability visible, but do
        // not offer further task actions until the worklist is refreshed.
        if (response.status === 409 && /^\/api\/tasks\/\d+\/actions$/.test(path)) setTasksStale(true);
        throw new Error((await response.json().catch(() => null))?.error ?? "The result is unknown. Submit the same request again to confirm it.");
      }
      keys.current.delete(signature); reset(); setMessage(success);
      try {
        const [list] = await Promise.allSettled([
          read<Task[]>(`/api/tasks?status=${status}${mine ? "&mine=1" : ""}${overdue ? "&overdue=1" : ""}${appliedSearch ? `&title=${encodeURIComponent(appliedSearch)}` : ""}`),
          refreshNotifications(refreshGeneration.current),
        ]);
        if (list.status === "rejected") throw list.reason;
        setTasks(list.value); setTasksStale(false);
      } catch {
        setTasksStale(true);
        setError("The action succeeded, but the task list could not be refreshed. Load tasks to see the latest state.");
      }
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Submit the same request again."); }
    finally { setBusy(false); }
  }
  const act = (task: Task, action: string, success: string, extra: object = {}) =>
    void send(`/api/tasks/${task.id}/actions`, { action, note: note.trim(), expectedVersion: task.version, ...extra }, success, () => { setNote(""); setReceiver(""); });
  function create(event: FormEvent) {
    event.preventDefault();
    if (appointmentId && !chosenVisit) return;
    void send("/api/tasks", { kind, title: title.trim(), ...(due ? { dueAt: new Date(due).toISOString() } : {}), ...(appointmentId ? { appointmentId: Number(appointmentId) } : {}), ...(escalation.trim() ? { escalationStaffId: escalation.trim() } : {}) },
      "Task created.", () => { setTitle(""); setDue(""); setAppointmentId(""); setEscalation(""); });
  }

  return <section aria-labelledby="tasks-heading"><h2 id="tasks-heading">{t("Shared tasks")}</h2>
    <p>Signed in as {nameOf(staffId)}. Notifications appear in the recipient&apos;s in-app inbox; no email or SMS is sent.</p>{directoryError && <p role="alert">{directoryError}</p>}
    <form onSubmit={create}>
      <label>{t("Task type")} <select value={kind} onChange={(event) => setKind(event.target.value)}>{["callback", "handoff", "follow_up", "other"].map((item) => <option key={item} value={item}>{t(words(item))}</option>)}</select></label>
      <label>{t("Title")} <input value={title} maxLength={200} onChange={(event) => setTitle(event.target.value)} required /></label>
      <label>{t("Due")} <input type="datetime-local" value={due} onChange={(event) => setDue(event.target.value)} /></label>
      <p className="help">If omitted, the current deadline policy for this task type applies. Overdue tasks with an escalation contact are escalated automatically.</p>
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
      <button disabled={busy || !title.trim() || Boolean(appointmentId && !chosenVisit)}>{t("Create task")}</button>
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
    {!tasks && !busy && <p>Choose filters and select Load tasks to view your work and notifications.</p>}
    {tasks && <>
      {tasksStale && <p role="status">The task list may be out of date. Load tasks to restore task actions.</p>}
      <p className="help">The selected colleague and note apply to the task action you choose below. Results show up to 200 tasks.</p>
      <label>{t("Note (required to complete or cancel)")} <input value={note} maxLength={500} onChange={(event) => setNote(event.target.value)} /></label>
      <PersonSelect label={t("Colleague for handoff or escalation")} value={receiver} onChange={setReceiver} people={people} exclude={staffId} emptyLabel={t("Choose a colleague")} />
      {tasks.length === 0 ? <p>{t("No tasks.")}</p> : <ul>{tasks.map((task) => {
        const owner = task.ownerStaffId === staffId, offered = task.pendingOwnerId === staffId, open = task.status === "open";
        return <li key={task.id}><strong>{task.title}</strong> · {t(words(task.kind))} · {t(task.status)} · {t("due")} {new Date(task.dueAt).toLocaleString()}{task.overdue ? " (" + t("overdue") + ")" : ""}
          {task.visit && <span> · {t("Visit")}: {patientLabel(task.visit)} · {t(services[task.visit.service as keyof typeof services] ?? task.visit.service)} · {clock ? clock.event(new Date(task.visit.startsAt)) : new Date(task.visit.startsAt).toISOString()} · {t(words(task.visit.status))}</span>}
          {" "}· {t("owner")} {owner ? t("you") : nameOf(task.ownerStaffId)} · {t("escalation contact")} {task.escalationStaffId ? nameOf(task.escalationStaffId) : t("none")}{task.pendingOwnerId && <> · {t("offered to")} {offered ? t("you") : nameOf(task.pendingOwnerId)}</>}{task.escalatedAt && <> · {t("escalated")}</>}{task.evidence && <> · {task.evidence}</>}
          <TaskHistory taskId={task.id} nameOf={nameOf} onExpired={onExpired} />
          <TaskEvidence taskId={task.id} canUpload={owner && open && !tasksStale && !busy} instance={instance} csrf={csrf} onExpired={onExpired} />
          {open && <fieldset disabled={tasksStale} aria-label={`Actions for ${task.title}`}>
            {owner && !task.pendingOwnerId && <button className="secondary" disabled={busy || !receiver.trim()} onClick={() => act(task, "handoff", "Handoff offered. You stay accountable until it is accepted.", { targetStaffId: receiver.trim() })}>{t("Offer handoff")}</button>}
            {owner && task.pendingOwnerId && <button className="secondary" disabled={busy} onClick={() => act(task, "withdraw", "Offer withdrawn.")}>{t("Withdraw offer")}</button>}
            {offered && <><button disabled={busy} onClick={() => act(task, "accept", "Task accepted. You are now accountable.")}>{t("Accept")}</button><button className="secondary" disabled={busy} onClick={() => act(task, "decline", "Offer declined.")}>{t("Decline")}</button></>}
            {owner && <button className="secondary" disabled={busy || !receiver.trim() || receiver === task.escalationStaffId} onClick={() => act(task, "change_escalation", "Escalation contact changed. Escalate again when needed.", { targetStaffId: receiver.trim() })}>{t("Set escalation contact to selected colleague")}</button>}
            {owner && (task.overdue || task.pendingOwnerId) && task.escalationStaffId && !task.escalatedAt && <button className="secondary" disabled={busy} onClick={() => act(task, "escalate", "Escalation recorded for the contact.")}>{t("Escalate")}</button>}
            {owner && <button aria-label={`Complete task: ${task.title}`} disabled={busy || !note.trim()} onClick={() => act(task, "complete", "Task completed.")}>{t("Complete")}</button>}
            {(owner || task.originStaffId === staffId) && <button aria-label={`Cancel task: ${task.title}`} className="secondary" disabled={busy || !note.trim()} onClick={() => { if (window.confirm(t("Cancel \"{title}\"?", { title: task.title }))) act(task, "cancel", "Task cancelled."); }}>{t("Cancel task")}</button>}
          </fieldset>}
        </li>; })}</ul>}
      <h3>{t("Notification intents for you")}</h3>
      {inboxError && <p role="status">Notifications could not be refreshed. This list may be out of date; select Load tasks to retry.</p>}
      {inbox.length === 0 ? <p>{inboxError ? "Notification status is unavailable." : t("None waiting.")}</p> : <ul>{inbox.map((item) => <li key={item.id}>{t("Task")} {item.taskId} · {t(words(item.purpose))} · {t(item.state)}
        <button type="button" className="secondary" disabled={busy} onClick={() => void openNotificationTask(item.taskId)}>{t("Show task")}</button>
        <button className="secondary" disabled={busy || inboxError || item.state !== "delivered"} onClick={() => void send(`/api/task-notifications/${item.id}/acknowledge`, null, "Acknowledged.", () => {}, false)}>{item.state === "acknowledged" ? "Acknowledged" : t("Acknowledge")}</button></li>)}</ul>}
      <h3>{t("Notifications waiting for your review")}</h3>
      {reviewError && <p role="status">Notification review could not be refreshed. This list may be out of date; select Load tasks to retry.</p>}
      {review.length === 0 ? <p>{reviewError ? "Review status is unavailable." : t("None waiting.")}</p> : <ul>{review.map((item) => <li key={item.id}>{t("Task")} {item.taskId} · {t(words(item.purpose))} · {t("{n} failed attempts", { n: item.attempts })}
        <button type="button" className="secondary" disabled={busy} onClick={() => void openNotificationTask(item.taskId)}>{t("Show task")}</button>
        <button disabled={busy || reviewError} onClick={() => void send(`/api/task-notifications/${item.id}/requeue`, { reviewCycle: item.reviewCycle }, "Requeued for a fresh run of attempts.", () => {})}>{t("Requeue")}</button></li>)}</ul>}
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
      <ol>{events.map((event) => <li key={event.id}>{t(words(event.action))} · {event.actorId ? nameOf(event.actorId) : "System"}{event.targetId && <> → {nameOf(event.targetId)}</>} · {new Date(event.recordedAt).toLocaleString()}{event.note && <> · {event.note}</>}</li>)}</ol></>}
  </details>;
}

type EvidenceItem = { id: number; title: string; contentType: string; size: number; createdAt: string };

function TaskEvidence({ taskId, canUpload, instance, csrf, onExpired }: { taskId: number; canUpload: boolean; instance: string; csrf: string; onExpired: () => void }) {
  const [items, setItems] = useState<EvidenceItem[] | null>(null);
  const [title, setTitle] = useState("");
  const [file, setFile] = useState<File | null>(null);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const requestKey = useRef<{ file: File; title: string; key: string } | null>(null);
  const path = `/api/tasks/${taskId}/evidence`;
  async function load() {
    setBusy(true); setError("");
    try {
      const response = await fetch(path, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error("Evidence could not be loaded.");
      setItems(await response.json() as EvidenceItem[]);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Evidence could not be loaded."); }
    finally { setBusy(false); }
  }
  async function upload(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!file || busy) return;
    if (file.size === 0 || file.size > 1048576) { setError("Choose a file between 1 byte and 1 MiB."); return; }
    const form = event.currentTarget;
    const cleanTitle = title.trim();
    if (!requestKey.current || requestKey.current.file !== file || requestKey.current.title !== cleanTitle) requestKey.current = { file, title: cleanTitle, key: crypto.randomUUID() };
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch(path, { method: "POST", headers: { "Content-Type": file.type, "X-Attachment-Title": encodeURIComponent(cleanTitle), "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": requestKey.current.key }, body: file });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        if (response.status >= 400 && response.status < 500) requestKey.current = null;
        throw new Error((await response.json().catch(() => null))?.error ?? "Upload failed; retry the same file to confirm its result.");
      }
      requestKey.current = null; setTitle(""); setFile(null); form.reset(); setMessage("Evidence attached.");
      const refreshed = await fetch(path, { cache: "no-store" });
      if (!refreshed.ok) throw new Error("Evidence was attached, but the list could not be refreshed.");
      setItems(await refreshed.json() as EvidenceItem[]);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Upload failed. Retry the same file."); }
    finally { setBusy(false); }
  }
  return <details onToggle={event => { if (event.currentTarget.open && items === null) void load(); }}>
    <summary>Evidence attachments</summary>
    {busy && <p role="status">Loading or saving evidence…</p>}
    {error && <p role="alert">{error} <button type="button" disabled={busy} onClick={() => void load()}>Refresh list</button></p>}
    {message && <p role="status">{message}</p>}
    {items && (items.length === 0 ? <p>No attachments yet.</p> : <ul>{items.map(item => <li key={item.id}><a href={`${path}/${item.id}`}>{item.title}</a> · {item.contentType} · {item.size.toLocaleString()} bytes · {new Date(item.createdAt).toLocaleString()}</li>)}</ul>)}
    {canUpload && <form onSubmit={upload}>
      <label>Evidence title <input required maxLength={200} value={title} onChange={event => setTitle(event.target.value)} /></label>
      <label>Evidence file <input required type="file" accept="application/pdf,image/png,image/jpeg" onChange={event => setFile(event.target.files?.[0] ?? null)} /></label>
      <p className="help">PDF, PNG or JPEG, up to 1 MiB each and 20 per task. Attachments are retained with the task.</p>
      <button disabled={busy || !file || !title.trim()}>Attach evidence</button>
    </form>}
  </details>;
}
