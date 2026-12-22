"use client";

import { patientLabel, services, type Service } from "../front-desk/model";
import { useT } from "../i18n";
import { useEffect, useState } from "react";
import { useSite } from "../site";

type QueueItem = { appointment: { id: number; instance: string; alias: string; fullName?: string; service: string; status: string }; action: { id: number; ticket: string; entryKind: string; priority: string; reason: string } };
type Policy = { version: number; allowExpedited: boolean; reason?: string };

function isVisit(value: unknown): value is Visit {
  if (!value || typeof value !== "object") return false;
  const visit = value as Record<string, unknown>;
  return Number.isSafeInteger(visit.id) && (visit.id as number) > 0 &&
    typeof visit.instance === "string" && visit.instance.length > 0 &&
    typeof visit.alias === "string" && visit.alias.length > 0 &&
    typeof visit.service === "string" && typeof visit.status === "string";
}

function isQueueItem(value: unknown): value is QueueItem {
  if (!value || typeof value !== "object") return false;
  const item = value as Record<string, unknown>;
  if (!isVisit(item.appointment) || !item.action || typeof item.action !== "object") return false;
  const action = item.action as Record<string, unknown>;
  return Number.isSafeInteger(action.id) && (action.id as number) > 0 &&
    typeof action.ticket === "string" && action.ticket.length > 0 &&
    (action.entryKind === "scheduled" || action.entryKind === "walk_in") &&
    (action.priority === "routine" || action.priority === "expedited") && typeof action.reason === "string";
}

type Visit = { id: number; instance: string; alias: string; service: string; status: string };
type Intent = { id: number; instance: string; actor: string; key: string; body: { policyVersion: number; entryKind: string; priority: string; reason: string; expectedId: number } };
function isIntent(value: unknown): value is Intent {
  if (!value || typeof value !== "object") return false;
  const item = value as Record<string, unknown>;
  if (!item.body || typeof item.body !== "object") return false;
  const body = item.body as Record<string, unknown>;
  return Number.isSafeInteger(item.id) && (item.id as number) > 0 &&
    typeof item.instance === "string" && item.instance.length > 0 &&
    typeof item.actor === "string" && item.actor.length > 0 &&
    typeof item.key === "string" && item.key.length > 0 &&
    Number.isSafeInteger(body.policyVersion) && (body.policyVersion as number) > 0 &&
    (body.entryKind === "scheduled" || body.entryKind === "walk_in") &&
    (body.priority === "routine" || body.priority === "expedited") &&
    typeof body.reason === "string" && body.reason.trim().length > 0 &&
    new TextEncoder().encode(body.reason.trim()).length <= 200 &&
    Number.isSafeInteger(body.expectedId) && (body.expectedId as number) >= 0;
}
const recoveryKey = "vaidyantra.staff.queue.pending.v1";
export function QueueWorkspace({ actor, role, csrf, onExpired }: { actor: string; role: string; csrf: string; onExpired: () => void }) {
  const { demo } = useSite();
  const { t } = useT();
  const [slip, setSlip] = useState<{ ticket: string; service: string; date: string } | null>(null);
  const [facilityDate, setFacilityDate] = useState("");
  const [department, setDepartment] = useState("");
  const [departments, setDepartments] = useState<{ id: number; name: string }[]>([]);
  useEffect(() => { void fetch("/api/departments", { cache: "no-store" }).then((response) => response.ok ? response.json() : []).then(setDepartments).catch(() => setDepartments([])); }, []);
  useEffect(() => {
    if (!slip) return;
    document.body.classList.add("printing-queue-ticket");
    try { window.print(); } finally { document.body.classList.remove("printing-queue-ticket"); setSlip(null); }
  }, [slip]);
  const [visits, setVisits] = useState<Visit[]>([]);
  const [reason, setReason] = useState("");
  const reasonBytes = new TextEncoder().encode(reason.trim()).length;
  const validReason = reasonBytes > 0 && reasonBytes <= 200;
  const [kind, setKind] = useState("scheduled");
  const [priority, setPriority] = useState("routine");
  const [pending, setPending] = useState<Intent | null>(null);
  const [ready, setReady] = useState(false);
  const [recoveryError, setRecoveryError] = useState("");
  const [rejected, setRejected] = useState(false);
  useEffect(() => { try { const raw = sessionStorage.getItem(recoveryKey); if (raw) { const item: unknown = JSON.parse(raw); if (!isIntent(item)) throw new Error(); setPending(item); } setReady(true); } catch { setRecoveryError("Saved queue recovery is unreadable. Keep this tab and contact support."); } }, []);
  const [items, setItems] = useState<QueueItem[]>([]);
  const [policy, setPolicy] = useState<Policy | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  async function refresh(selectedDepartment = department) {
    setBusy(true); setError(""); setItems([]); setVisits([]); setPolicy(null);
    try {
      const responses = await Promise.all([fetch("/api/queue-policy", { cache: "no-store" }), fetch(`/api/outpatient-queue${selectedDepartment ? `?department=${encodeURIComponent(selectedDepartment)}` : ""}`, { cache: "no-store" })]);
      if (responses.some((response) => response.status === 401)) { onExpired(); return; }
      if (responses.some((response) => !response.ok)) throw new Error("Queue information is unavailable for this session.");
      const [current, queue] = await Promise.all(responses.map((response) => response.json()));
      const schedule = await fetch("/api/scheduling-policy", { cache: "no-store" });
      if (schedule.status === 401) { onExpired(); return; }
      if (!schedule.ok) throw new Error("Facility date is unavailable.");
      const { today } = await schedule.json();
      if (typeof today !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(today)) throw new Error("Facility date is unavailable.");
      const list = await fetch(`/api/appointments?date=${encodeURIComponent(today)}${selectedDepartment ? `&department=${encodeURIComponent(selectedDepartment)}` : ""}`, { cache: "no-store" });
      if (list.status === 401) { onExpired(); return; }
      if (!list.ok) throw new Error("Today's appointments are unavailable.");
      const appointments: unknown = await list.json();
      if (!current || !Number.isSafeInteger(current.version) || current.version < 0 || typeof current.allowExpedited !== "boolean" ||
          !Array.isArray(queue) || !queue.every(isQueueItem) || !Array.isArray(appointments) || !appointments.every(isVisit) || typeof today !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(today)) {
        throw new Error("Queue information is incomplete. Retry loading the queue.");
      }
      // Publish the policy and lists together only after every response has
      // been read. A failed appointments response must not look like an empty queue.
      setFacilityDate(today); setPolicy(current); if (!current.allowExpedited) setPriority("routine"); setItems(queue); setVisits(appointments);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Queue information is unavailable."); }
    finally { setBusy(false); }
  }
  async function send(item: Intent) {
    if (item.actor !== actor) { setError("Sign in as the staff member who started this action."); return; }
    setBusy(true); setError(""); setRejected(false);
    try {
      const response = await fetch(`/api/appointments/${item.id}/queue`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": item.instance, "Idempotency-Key": item.key }, body: JSON.stringify(item.body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) { if (response.status >= 400 && response.status < 500) setRejected(true); const issue = await response.json().catch(() => null); throw new Error(issue?.error ?? "Queue action could not be confirmed. Retry the original request."); }
      sessionStorage.removeItem(recoveryKey); setPending(null); setReason(""); await refresh();
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Retry the original request."); }
    finally { setBusy(false); }
  }
  function start(visit: Visit, entryKind: string, nextPriority: string, expectedId: number) {
    if (!policy?.version || !ready || pending || busy || (role !== "receptionist" && role !== "identity_steward") || !validReason) return;
    const item: Intent = { id: visit.id, instance: visit.instance, actor, key: crypto.randomUUID(), body: { policyVersion: policy.version, entryKind, priority: nextPriority, reason: reason.trim(), expectedId } };
    try { sessionStorage.setItem(recoveryKey, JSON.stringify(item)); setPending(item); void send(item); } catch { setError("Could not save recovery information. No action was sent."); }
  }
  return <section aria-labelledby="outpatient-heading">
    {slip && <div className="queue-ticket-print"><h1>{t("Queue ticket")}</h1><p>{t("Ticket number")}</p><strong>{slip.ticket}</strong><p>{t("Facility date")}: {slip.date}</p><p>{t("Service")}: {t(services[slip.service as Service] ?? slip.service)}</p>{demo && <p>{t("Synthetic demo only")}</p>}</div>}
    <h2 id="outpatient-heading">{t("Outpatient queue")}</h2>
    {departments.length > 0 && <label>{t("Show department")}<select value={department} disabled={busy} onChange={(event) => { const value = event.target.value; setDepartment(value); if (policy) void refresh(value); }}><option value="">{t("All departments")}</option><option value="none">{t("No department")}</option>{departments.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>}
    <button disabled={busy} onClick={() => void refresh()}>{t("Load outpatient queue")}</button>
    {busy && <p role="status">Loading or updating the outpatient queue…</p>}
    {error && <p role="alert">{error}</p>}
    {recoveryError && <p role="alert">{recoveryError}</p>}
    {pending && <div role="region" aria-label={t("Unconfirmed queue action")}><p>{t("Retry the original action to confirm its result. Keep this tab open.")}</p><button disabled={busy} onClick={() => void send(pending)}>{t("Retry queue action")}</button>{rejected && <><p>{t("Refresh the queue and check the current entry before clearing this request; an earlier attempt may have succeeded.")}</p><button disabled={busy} onClick={() => { if (!window.confirm(t("Have you checked the queue and want to clear this request?"))) return; try { sessionStorage.removeItem(recoveryKey); setPending(null); setRejected(false); } catch { setError("Could not clear saved recovery information."); } }}>{t("Clear checked queue request")}</button></>}</div>}
    {policy && <><p>{policy.version ? `${t("Policy")} ${policy.version} · ${policy.allowExpedited ? t("Expedited and routine") : t("Routine only")}` : t("No outpatient queue policy has been published.")}</p>
      {policy.version > 0 && <p>Queue priority follows the published staff policy. Payment does not determine priority.</p>}
      {(role === "receptionist" || role === "identity_steward") && policy.version > 0 && <><label>{t("Queue action reason")} <input value={reason} maxLength={200} aria-describedby="queue-reason-help" aria-invalid={reasonBytes > 200} onChange={(event) => setReason(event.target.value)} /></label><p id="queue-reason-help">{reasonBytes > 200 ? "Reason is too long. Use at most 200 UTF-8 bytes." : "Required; maximum 200 UTF-8 bytes."}</p><label>{t("Visit kind")} <select value={kind} onChange={(event) => setKind(event.target.value)}><option value="scheduled">{t("Scheduled")}</option><option value="walk_in">{t("Walk-in")}</option></select></label><label>{t("Queue priority")} <select value={priority} onChange={(event) => setPriority(event.target.value)}><option value="routine">{t("Routine")}</option>{policy.allowExpedited && <option value="expedited">{t("Expedited")}</option>}</select></label><h3>{t("Today's appointments")}</h3><p>Admitting a scheduled visit also checks the patient in.</p>{visits.some((visit) => ["scheduled", "checked_in", "late"].includes(visit.status) && !items.some((item) => item.appointment.id === visit.id)) ? <ul>{visits.filter((visit) => ["scheduled", "checked_in", "late"].includes(visit.status) && !items.some((item) => item.appointment.id === visit.id)).map((visit) => <li key={visit.id}>{patientLabel(visit)} · {visit.service} · {visit.status}<button aria-label={`Admit ${patientLabel(visit)} to queue`} disabled={busy || !ready || Boolean(pending) || !validReason} onClick={() => start(visit, kind, priority, 0)}>{t("Admit to queue")}</button></li>)}</ul> : <p>No visits are waiting for queue admission.</p>}</>}
      {items.length ? <ol>{items.map((item) => <li key={item.appointment.id}><strong>{patientLabel(item.appointment)}</strong> · {item.appointment.service} · {item.action.entryKind.replaceAll("_", " ")} · {t(item.action.priority)} · {t("ticket")} {item.action.ticket}<button aria-label={`Print queue ticket for ${patientLabel(item.appointment)}`} className="secondary" disabled={busy} onClick={() => setSlip({ ticket: item.action.ticket, service: item.appointment.service, date: facilityDate })}>{t("Print queue ticket")}</button>{(role === "receptionist" || role === "identity_steward") && <><button aria-label={`Set ${patientLabel(item.appointment)} to routine priority`} disabled={busy || !ready || Boolean(pending) || !validReason} onClick={() => start(item.appointment, item.action.entryKind, "routine", item.action.id)}>{t("Set routine")}</button>{policy.allowExpedited && <button aria-label={`Set ${patientLabel(item.appointment)} to expedited priority`} disabled={busy || !ready || Boolean(pending) || !validReason} onClick={() => start(item.appointment, item.action.entryKind, "expedited", item.action.id)}>{t("Set expedited")}</button>}</>}</li>)}</ol> : <p>{t("No active admitted visits.")}</p>}</>}
  </section>;
}
