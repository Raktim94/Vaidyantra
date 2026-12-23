"use client";

import { useT } from "../i18n";
import { EmptyState, Feedback, InlineError, WorklistSection } from "./worklist-ui";

import { useEffect, useState } from "react";
import { AbsenceList } from "./absence-list";
import { ProviderSelect } from "./provider-select";
import { PersonSelect, useDirectory } from "./directory";
import { useResource } from "../front-desk/api";

type Intent = { actor: string; instance: string; key: string; path: "queue-policy" | "message-templates" | "cancellation-review-policy" | "provider-absences" | "task-due-policies" | "scheduling-policy/versions"; body: { effectiveFrom: string; opensMinute: number; closesMinute: number; slotMinutes: number; reason: string } | { allowExpedited: boolean; reason: string } | { purpose: string; body: string } | { provider: string; date: string; reason: string } | { dueMinutes: number; reason: string; escalationStaffId?: string } | { kind: string; minutes: number } };
const recoveryKey = "vaidyantra.staff.policy.pending.v1";

export function PolicyAdmin({ actor, csrf, instance, onExpired }: { actor: string; csrf: string; instance: string; onExpired: () => void }) {
  const [pending, setPending] = useState<Intent | null>(null);
  const [ready, setReady] = useState(false);
  const { t } = useT();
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
  const [hours, setHours] = useState({ from: "", opens: "08:00", closes: "18:00", slot: "30", reason: "" });
  useEffect(() => { void fetch("/api/scheduling-policy", { cache: "no-store" }).then((response) => response.ok ? response.json() : null).then((now) => {
    if (!now?.slotMinutes) return;
    const time = (value: number) => `${String(Math.floor(value / 60)).padStart(2, "0")}:${String(value % 60).padStart(2, "0")}`;
    setHours((current) => ({ ...current, opens: time(now.opensMinute), closes: time(now.closesMinute), slot: String(now.slotMinutes) }));
  }).catch(() => undefined); }, []);
  // Show the published choice, so publishing again with only a new reason keeps it.
  useEffect(() => { void fetch("/api/queue-policy", { cache: "no-store" }).then((response) => response.ok ? response.json() : null).then((now) => { if (now) setExpedited(Boolean(now.allowExpedited)); }).catch(() => undefined); }, []);
  const [versionRevision, setVersionRevision] = useState(0);
  const versions = useResource<{ version: number; effectiveFrom: string | null; opensMinute: number; closesMinute: number; slotMinutes: number }[]>("scheduling-policy/versions", versionRevision);
  const today = new Intl.DateTimeFormat("en-CA", { timeZone: "Asia/Kolkata" }).format(new Date());
  const upcoming = (versions.data ?? []).filter((item) => item.effectiveFrom && item.effectiveFrom > today).reverse();
  const clock = (value: number) => `${String(Math.floor(value / 60)).padStart(2, "0")}:${String(value % 60).padStart(2, "0")}`;
  const minutes = (value: string) => { const [h, m] = value.split(":").map(Number); return h * 60 + m; };
  const hoursValid = Boolean(hours.from && hours.reason.trim()) && minutes(hours.closes) > minutes(hours.opens) && Number(hours.slot) > 0 && (minutes(hours.closes) - minutes(hours.opens)) % Number(hours.slot) === 0;
  const [absenceProvider, setAbsenceProvider] = useState("");
  const [absenceDate, setAbsenceDate] = useState("");
  const [absenceReason, setAbsenceReason] = useState("sick");
  useEffect(() => { try { const raw = sessionStorage.getItem(recoveryKey); if (raw) { const item = JSON.parse(raw) as Intent; if (!item.actor || !item.instance || !item.key || !item.body || !["queue-policy", "message-templates", "scheduling-policy/versions", "cancellation-review-policy", "provider-absences", "task-due-policies"].includes(item.path)) throw new Error(); setPending(item); } setReady(true); } catch { setError("Saved policy recovery is unreadable. Keep this tab and contact support."); } }, []);
  async function send(item: Intent, first = false) {
    if (item.actor !== actor) { setError("Sign in as the staff member who started this action."); return; }
    setBusy(true); setError(""); setMessage(""); setRejected(false);
    try {
      const response = await fetch(`/api/${item.path}`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": item.instance, "Idempotency-Key": item.key }, body: JSON.stringify(item.body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) { if (response.status === 400 || response.status === 422 || (first && response.status === 409)) { sessionStorage.removeItem(recoveryKey); setPending(null); } else if (response.status >= 400 && response.status < 500) setRejected(true); const issue = await response.json().catch(() => null); throw new Error(issue?.error ?? "The result could not be confirmed. Retry the original request."); }
      sessionStorage.removeItem(recoveryKey); setPending(null); if (item.path === "task-due-policies") setTaskPolicyRevision(value => value + 1); if (item.path === "scheduling-policy/versions") setVersionRevision(value => value + 1); setMessage("Published. Refresh the relevant workspace to use the new version.");
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Retry the original request."); }
    finally { setBusy(false); }
  }
  async function start(path: Intent["path"], data: Intent["body"]) {
    if (!ready || pending || busy) return;
    setBusy(true); setError("");
    try {
      if (!instance) throw new Error("The current database could not be identified.");
      const item: Intent = { actor, instance, key: crypto.randomUUID(), path, body: data };
      sessionStorage.setItem(recoveryKey, JSON.stringify(item)); setPending(item); await send(item, true);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Could not save the request. No action was sent."); }
    finally { setBusy(false); }
  }
  return <WorklistSection labelledBy="policy-heading"><h2 id="policy-heading">{t("Reception policy administration")}</h2>
    {pending && <div role="region" aria-label={t("Unconfirmed policy action")}><p>{t("Retry the original request to confirm its result. Keep this tab open.")}</p><button disabled={busy} onClick={() => void send(pending)}>{t("Retry policy action")}</button>{rejected && <><p>{t("Check the")} <a href={`/api/${pending.path}`} target="_blank" rel="noreferrer">{t("published records")}</a> {t("before clearing this request; an earlier attempt may have succeeded.")}</p><button className="secondary" disabled={busy} onClick={() => { if (!window.confirm(t("Have you checked the published records and want to clear this request?"))) return; try { sessionStorage.removeItem(recoveryKey); setPending(null); setRejected(false); } catch { setError("Could not clear saved recovery information."); } }}>{t("Clear checked policy request")}</button></>}</div>}
    <div className="policy-grid">
    <section aria-labelledby="opening-hours"><h3 id="opening-hours">{t("Opening hours")}</h3>
    <p>{t("Applies from the chosen date. Dates that already have bookings cannot be changed.")}</p>
    <label>{t("Effective from")} <input type="date" value={hours.from} onChange={(event) => setHours({ ...hours, from: event.target.value })} /></label>
    <label>{t("Opens at")} <input type="time" value={hours.opens} onChange={(event) => setHours({ ...hours, opens: event.target.value })} /></label>
    <label>{t("Closes at")} <input type="time" value={hours.closes} onChange={(event) => setHours({ ...hours, closes: event.target.value })} /></label>
    <label>{t("Slot length")} <select value={hours.slot} onChange={(event) => setHours({ ...hours, slot: event.target.value })}>{["10", "15", "20", "30", "60"].map((item) => <option key={item} value={item}>{item} {t("minutes")}</option>)}</select></label>
    <label>{t("Reason for the change")} <input value={hours.reason} maxLength={500} onChange={(event) => setHours({ ...hours, reason: event.target.value })} /></label>
    <button disabled={!ready || busy || Boolean(pending) || !hoursValid} onClick={() => void start("scheduling-policy/versions", { effectiveFrom: hours.from, opensMinute: minutes(hours.opens), closesMinute: minutes(hours.closes), slotMinutes: Number(hours.slot), reason: hours.reason.trim() })}>{t("Publish opening hours")}</button>
    {(minutes(hours.closes) <= minutes(hours.opens) || (minutes(hours.closes) - minutes(hours.opens)) % Number(hours.slot) !== 0) && <p className="help">{t("Closing time must be after opening time, and the day must divide into whole slots.")}</p>}
    {upcoming.length > 0 && <><h4>{t("Scheduled changes")}</h4><ul>{upcoming.map((item) => <li key={item.version}>{t("From")} {item.effectiveFrom}: {clock(item.opensMinute)}–{clock(item.closesMinute)} · {item.slotMinutes} {t("minutes")}</li>)}</ul></>}
    </section>
    <section aria-labelledby="task-due-policy"><h3 id="task-due-policy">{t("Task deadlines")}</h3>
    <p>{t("Set a default deadline for new tasks without an explicit due time. Existing tasks keep their deadlines.")}</p>
    {taskPolicies.loading && <p role="status">{t("Loading current deadlines…")}</p>}
    {taskPolicies.error && <InlineError>{t("Current deadlines could not be loaded.")} <button type="button" onClick={() => setTaskPolicyRevision(value => value + 1)}>{t("Retry")}</button></InlineError>}
    {taskPolicies.data?.length === 0 && <EmptyState>{t("Publish a deadline to set a default for new tasks.")}</EmptyState>}
    {taskPolicies.data && <ul>{taskPolicies.data.map(policy => <li key={policy.kind}>{policy.kind.replaceAll("_", " ")}: {policy.minutes} {t("minutes")}</li>)}</ul>}
    <label>{t("Task type")} <select value={taskKind} onChange={(event) => setTaskKind(event.target.value)}><option value="callback">{t("Callback")}</option><option value="handoff">{t("Handoff")}</option><option value="follow_up">{t("Follow-up")}</option><option value="other">{t("Other")}</option></select></label>
    <label>{t("Default deadline in minutes")} <input type="number" inputMode="numeric" min={1} max={10080} step={1} required value={taskMinutes} onChange={(event) => setTaskMinutes(event.target.value)} /></label>
    <button disabled={!ready || busy || Boolean(pending) || !taskMinutes || !Number.isInteger(Number(taskMinutes)) || Number(taskMinutes) < 1 || Number(taskMinutes) > 10080} onClick={() => void start("task-due-policies", { kind: taskKind, minutes: Number(taskMinutes) })}>{t("Publish task deadline")}</button></section>
    <section aria-labelledby="queue-policy"><h3 id="queue-policy">{t("Outpatient queue policy")}</h3><label className="checkbox-row"><input type="checkbox" checked={expedited} onChange={(event) => setExpedited(event.target.checked)} /> {t("Permit expedited ordering")}</label>
    <label>{t("Policy reason")} <input value={reason} maxLength={200} onChange={(event) => setReason(event.target.value)} /></label>
    <button disabled={!ready || busy || Boolean(pending) || !reason.trim()} onClick={() => void start("queue-policy", { allowExpedited: expedited, reason: reason.trim() })}>{t("Publish queue policy")}</button>
    </section>
    <section aria-labelledby="response-target"><h3 id="response-target">{t("Cancellation review response target")}</h3>
    <p>{t("Applies to newly opened reviews. Existing reviews retain their original target, if any. This does not send an escalation.")}</p>
    <label>{t("Response target in minutes")} <input type="number" inputMode="numeric" min={1} max={10080} step={1} value={reviewMinutes} onChange={(event) => setReviewMinutes(event.target.value)} /></label>
    <PersonSelect label={t("Escalation contact (optional)")} value={escalationStaffId} onChange={setEscalationStaffId} people={people} emptyLabel={t("No escalation contact")} />
    <label>{t("Response target reason")} <input value={reviewReason} maxLength={200} onChange={(event) => setReviewReason(event.target.value)} /></label>
    <button disabled={!ready || busy || Boolean(pending) || !reviewReason.trim() || !Number.isInteger(Number(reviewMinutes)) || Number(reviewMinutes) < 1 || Number(reviewMinutes) > 10080} onClick={() => void start("cancellation-review-policy", { dueMinutes: Number(reviewMinutes), reason: reviewReason.trim(), ...(escalationStaffId.trim() ? { escalationStaffId: escalationStaffId.trim() } : {}) })}>{t("Publish response target")}</button>
    </section>
    <section aria-labelledby="clinician-absence"><h3 id="clinician-absence">{t("Clinician absence")}</h3>
    <p>{t("Records that a provider cannot see patients on a date and marks their bookings as affected. It does not cancel, move or notify anyone.")}</p>
    <label>{t("Facility date")} <input type="date" value={absenceDate} onChange={(event) => { setAbsenceDate(event.target.value); setAbsenceProvider(""); }} /></label>
    <ProviderSelect date={absenceDate} label={t("Provider")} value={absenceProvider} onChange={setAbsenceProvider} disabled={busy} />
    <label>{t("Reason")} <select value={absenceReason} onChange={(event) => setAbsenceReason(event.target.value)}><option value="sick">{t("Sick")}</option><option value="leave">{t("Leave")}</option><option value="training">{t("Training")}</option><option value="other">{t("Other")}</option></select></label>
    <button disabled={!ready || busy || Boolean(pending) || !absenceProvider.trim() || !absenceDate} onClick={() => void start("provider-absences", { provider: absenceProvider.trim(), date: absenceDate, reason: absenceReason })}>{t("Declare absence")}</button>
    <AbsenceList actor={actor} csrf={csrf} instance={instance} onExpired={onExpired} />
    </section>
    <section aria-labelledby="message-template"><h3 id="message-template">{t("Message template")}</h3><label>{t("Purpose")} <select value={purpose} onChange={(event) => setPurpose(event.target.value)}><option value="delay">{t("Delay")}</option><option value="preparation">{t("Preparation")}</option><option value="absence">{t("Clinician absence")}</option></select></label>
    <label>{t("Template text")} <textarea value={body} maxLength={1000} onChange={(event) => setBody(event.target.value)} /></label><p>{t("Delay templates require the placeholder")} {"{{delay}}"}{t(". It is replaced with the number and the word “minutes”. Preparation text must be approved by the facility.")}</p>
    <button disabled={!ready || busy || Boolean(pending) || !body.trim()} onClick={() => void start("message-templates", { purpose, body: body.trim() })}>{t("Publish template")}</button>
    </section>
    </div>
    <Feedback error={t(error)} message={t(message)} />
  </WorklistSection>;
}
