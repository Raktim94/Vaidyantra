"use client";

import { useEffect, useState } from "react";
import { AbsenceList } from "./absence-list";
import { ProviderSelect } from "./provider-select";
import { PersonSelect, useDirectory } from "./directory";
import { useResource } from "../front-desk/api";

type Intent = { actor: string; instance: string; key: string; path: "queue-policy" | "message-templates" | "cancellation-review-policy" | "provider-absences" | "task-due-policies"; body: { allowExpedited: boolean; reason: string } | { purpose: string; body: string } | { provider: string; date: string; reason: string } | { dueMinutes: number; reason: string; escalationStaffId?: string } | { kind: string; minutes: number } };
const recoveryKey = "vaidyantra.staff.policy.pending.v1";

export function PolicyAdmin({ actor, csrf, instance, onExpired }: { actor: string; csrf: string; instance: string; onExpired: () => void }) {
  const [pending, setPending] = useState<Intent | null>(null);
  const [ready, setReady] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [rejected, setRejected] = useState(false);
  const [taskPolicyRevision, setTaskPolicyRevision] = useState(0);
  const taskPolicies = useResource<{ kind: string; minutes: number }[]>("task-due-policies", taskPolicyRevision);
  const [taskKind, setTaskKind] = useState("callback");
  const [taskMinutes, setTaskMinutes] = useState("");
  const [reason, setReason] = useState("");
  const [expedited, setExpedited] = useState(false);
  const [reviewMinutes, setReviewMinutes] = useState("");
  const [reviewReason, setReviewReason] = useState("");
  const [escalationStaffId, setEscalationStaffId] = useState("");
  const { people } = useDirectory();
  const [purpose, setPurpose] = useState("delay");
  const [body, setBody] = useState("");
  const [absenceProvider, setAbsenceProvider] = useState("");
  const [absenceDate, setAbsenceDate] = useState("");
  const [absenceReason, setAbsenceReason] = useState("sick");
  useEffect(() => { try { const raw = sessionStorage.getItem(recoveryKey); if (raw) { const item = JSON.parse(raw) as Intent; if (!item.actor || !item.instance || !item.key || !item.body || !["queue-policy", "message-templates", "cancellation-review-policy", "provider-absences", "task-due-policies"].includes(item.path)) throw new Error(); setPending(item); } setReady(true); } catch { setError("Saved policy recovery is unreadable. Keep this tab and contact support."); } }, []);
  async function send(item: Intent) {
    if (item.actor !== actor) { setError("Sign in as the staff member who started this action."); return; }
    setBusy(true); setError(""); setMessage(""); setRejected(false);
    try {
      const response = await fetch(`/api/${item.path}`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": item.instance, "Idempotency-Key": item.key }, body: JSON.stringify(item.body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) { if (response.status >= 400 && response.status < 500) setRejected(true); const issue = await response.json().catch(() => null); throw new Error(issue?.error ?? "The result could not be confirmed. Retry the original request."); }
      sessionStorage.removeItem(recoveryKey); setPending(null); if (item.path === "task-due-policies") setTaskPolicyRevision(value => value + 1); setMessage("Published. Refresh the relevant workspace to use the new version.");
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Retry the original request."); }
    finally { setBusy(false); }
  }
  async function start(path: Intent["path"], data: Intent["body"]) {
    if (!ready || pending || busy) return;
    setBusy(true); setError("");
    try {
      if (!instance) throw new Error("The current database could not be identified.");
      const item: Intent = { actor, instance, key: crypto.randomUUID(), path, body: data };
      sessionStorage.setItem(recoveryKey, JSON.stringify(item)); setPending(item); await send(item);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Could not save the request. No action was sent."); }
    finally { setBusy(false); }
  }
  return <section aria-labelledby="policy-heading"><h2 id="policy-heading">Reception policy administration</h2>
    {error && <p role="alert">{error}</p>}{message && <p className="success" role="status">{message}</p>}
    {pending && <div role="region" aria-label="Unconfirmed policy action"><p>Retry the original request to confirm its result. Keep this tab open.</p><button disabled={busy} onClick={() => void send(pending)}>Retry policy action</button>{rejected && <><p>Check the <a href={`/api/${pending.path}`} target="_blank" rel="noreferrer">published records</a> before clearing this request; an earlier attempt may have succeeded.</p><button disabled={busy} onClick={() => { if (!window.confirm("Have you checked the published records and want to clear this request?")) return; try { sessionStorage.removeItem(recoveryKey); setPending(null); setRejected(false); } catch { setError("Could not clear saved recovery information."); } }}>Clear checked policy request</button></>}</div>}
    <div className="policy-grid">
    <section aria-labelledby="task-due-policy"><h3 id="task-due-policy">Task deadlines</h3>
    <p>Set a default deadline for new tasks without an explicit due time. Existing tasks keep their deadlines.</p>
    {taskPolicies.loading && <p role="status">Loading current deadlines…</p>}
    {taskPolicies.error && <p role="alert">Current deadlines could not be loaded. <button type="button" onClick={() => setTaskPolicyRevision(value => value + 1)}>Retry</button></p>}
    {taskPolicies.data && <ul>{taskPolicies.data.map(policy => <li key={policy.kind}>{policy.kind.replaceAll("_", " ")}: {policy.minutes} minutes</li>)}</ul>}
    <label>Task type <select value={taskKind} onChange={(event) => setTaskKind(event.target.value)}><option value="callback">Callback</option><option value="handoff">Handoff</option><option value="follow_up">Follow-up</option><option value="other">Other</option></select></label>
    <label>Default deadline in minutes <input type="number" min={1} max={10080} step={1} required value={taskMinutes} onChange={(event) => setTaskMinutes(event.target.value)} /></label>
    <button disabled={!ready || busy || Boolean(pending) || !taskMinutes || !Number.isInteger(Number(taskMinutes)) || Number(taskMinutes) < 1 || Number(taskMinutes) > 10080} onClick={() => void start("task-due-policies", { kind: taskKind, minutes: Number(taskMinutes) })}>Publish task deadline</button></section>
    <section aria-labelledby="queue-policy"><h3 id="queue-policy">Outpatient queue policy</h3><label className="checkbox-row"><input type="checkbox" checked={expedited} onChange={(event) => setExpedited(event.target.checked)} /> Permit expedited ordering</label>
    <label>Policy reason <input value={reason} maxLength={200} onChange={(event) => setReason(event.target.value)} /></label>
    <button disabled={!ready || busy || Boolean(pending) || !reason.trim()} onClick={() => void start("queue-policy", { allowExpedited: expedited, reason: reason.trim() })}>Publish queue policy</button>
    </section>
    <section aria-labelledby="response-target"><h3 id="response-target">Cancellation review response target</h3>
    <p>Applies to newly opened reviews. Existing reviews retain their original target, if any. This does not send an escalation.</p>
    <label>Response target in minutes <input type="number" min={1} max={10080} step={1} value={reviewMinutes} onChange={(event) => setReviewMinutes(event.target.value)} /></label>
    <PersonSelect label="Escalation contact (optional)" value={escalationStaffId} onChange={setEscalationStaffId} people={people} emptyLabel="No escalation contact" />
    <label>Response target reason <input value={reviewReason} maxLength={200} onChange={(event) => setReviewReason(event.target.value)} /></label>
    <button disabled={!ready || busy || Boolean(pending) || !reviewReason.trim() || !Number.isInteger(Number(reviewMinutes)) || Number(reviewMinutes) < 1 || Number(reviewMinutes) > 10080} onClick={() => void start("cancellation-review-policy", { dueMinutes: Number(reviewMinutes), reason: reviewReason.trim(), ...(escalationStaffId.trim() ? { escalationStaffId: escalationStaffId.trim() } : {}) })}>Publish response target</button>
    </section>
    <section aria-labelledby="clinician-absence"><h3 id="clinician-absence">Clinician absence</h3>
    <p>Records that a provider cannot see patients on a date and marks their bookings as affected. It does not cancel, move or notify anyone.</p>
    <label>Facility date <input type="date" value={absenceDate} onChange={(event) => { setAbsenceDate(event.target.value); setAbsenceProvider(""); }} /></label>
    <ProviderSelect date={absenceDate} label="Provider" value={absenceProvider} onChange={setAbsenceProvider} disabled={busy} />
    <label>Reason <select value={absenceReason} onChange={(event) => setAbsenceReason(event.target.value)}><option value="sick">Sick</option><option value="leave">Leave</option><option value="training">Training</option><option value="other">Other</option></select></label>
    <button disabled={!ready || busy || Boolean(pending) || !absenceProvider.trim() || !absenceDate} onClick={() => void start("provider-absences", { provider: absenceProvider.trim(), date: absenceDate, reason: absenceReason })}>Declare absence</button>
    <AbsenceList actor={actor} csrf={csrf} instance={instance} onExpired={onExpired} />
    </section>
    <section aria-labelledby="message-template"><h3 id="message-template">Message template</h3><label>Purpose <select value={purpose} onChange={(event) => setPurpose(event.target.value)}><option value="delay">Delay</option><option value="preparation">Preparation</option><option value="absence">Clinician absence</option></select></label>
    <label>Template text <textarea value={body} maxLength={1000} onChange={(event) => setBody(event.target.value)} /></label><p>Delay templates require the placeholder {"{{delay}}"}. Preparation text must be approved by the facility.</p>
    <button disabled={!ready || busy || Boolean(pending) || !body.trim()} onClick={() => void start("message-templates", { purpose, body: body.trim() })}>Publish template</button>
    </section>
    </div>
  </section>;
}
