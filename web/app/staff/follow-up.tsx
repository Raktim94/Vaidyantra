"use client";

import { useT } from "../i18n";
import { useEffect, useState, type FormEvent } from "react";
import { useResource } from "../front-desk/api";
import { patientLabel } from "../front-desk/model";
import { ProviderSelect } from "./provider-select";
import { Reschedule } from "./reschedule";

type Appointment = { id: number; instance: string; alias: string; fullName?: string; service: string; startsAt: string; status: string };
type Affected = Appointment & { latestDelayId: number; latestNoticeId: number; absenceId: number | null };
type Template = { id: number; purpose: string; body: string };
type Delay = { appointment: Appointment; estimate: { id: number; minutes: number; uncertain: boolean } };
type Notice = { id: number; appointment: Appointment; outcome: string };
type SavedDraft = { id: number; appointmentId: number; content: string; createdAt: string };

function validAppointment(value: unknown): value is Appointment {
  if (!value || typeof value !== "object") return false;
  const visit = value as Record<string, unknown>;
  return Number.isSafeInteger(visit.id) && Number(visit.id) > 0 &&
    typeof visit.instance === "string" && visit.instance.length > 0 &&
    typeof visit.alias === "string" && visit.alias.length > 0 &&
    (visit.fullName == null || typeof visit.fullName === "string") &&
    typeof visit.service === "string" && typeof visit.status === "string";
}

function validVersion(value: unknown, allowZero = false): boolean {
  return Number.isSafeInteger(value) && Number(value) >= (allowZero ? 0 : 1);
}

type Intent = { id: number; instance: string; actor: string; key: string; kind: "delays" | "notice-attempts" | "message-drafts" | "reschedule"; context?: { date: string; provider: string }; body: { minutes: number; uncertain: boolean; expectedId: number } | { outcome: string; expectedId: number } | { templateId: number; delayId?: number; absenceId?: number } | { localTime: string; policyVersion: number } };
const pendingKey = "vaidyantra.staff.followup.pending.v1";
export function FollowUp({ actor, role, csrf, onExpired }: { actor: string; role: string; csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const canWrite = role === "receptionist" || role === "identity_steward";
  const [direct, setDirect] = useState<{ id: number; date: string; instance: string } | null>(null);
  const directVisits = useResource<Appointment[]>(canWrite && direct ? "appointments?date=" + direct.date : null, 0);
  const directVisit = directVisits.data?.find(visit => direct && visit.id === direct.id && visit.instance === direct.instance && visit.status === "scheduled");
  const [date, setDate] = useState("");
  const [provider, setProvider] = useState("");
  const [minutes, setMinutes] = useState("");
  const [templates, setTemplates] = useState<Template[]>([]);
  const [templateId, setTemplateId] = useState("");
  const [preparationTemplateId, setPreparationTemplateId] = useState("");
  const [absenceTemplateId, setAbsenceTemplateId] = useState("");
  const [preparationVisits, setPreparationVisits] = useState<Appointment[] | null>(null);
  const [draft, setDraft] = useState<{ content: string; appointmentId: number } | null>(null);
  const [savedDrafts, setSavedDrafts] = useState<{ appointment: Appointment; rows: SavedDraft[] } | null>(null);
  const [bulk, setBulk] = useState<{ drafted: number; already: number; failed: string[]; drafts: { id: number; patient: string; text: string }[] } | null>(null);
  const [delays, setDelays] = useState<Delay[]>([]);
  const [notices, setNotices] = useState<Notice[]>([]);
  const [affected, setAffected] = useState<Affected[]>([]);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");
  const [loaded, setLoaded] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<Intent | null>(null);
  const [recoveryReady, setRecoveryReady] = useState(false);
  const [rejected, setRejected] = useState(false);
  useEffect(() => {
    const params = new URLSearchParams(window.location.search);
    const visit = Number(params.get("visit"));
    const day = params.get("date") ?? "";
    const instance = params.get("instance");
    if (instance && Number.isSafeInteger(visit) && visit > 0 && /^\d{4}-\d{2}-\d{2}$/.test(day)) setDirect({ id: visit, date: day, instance });
    try {
      const raw = sessionStorage.getItem(pendingKey);
      if (raw) {
        const item = JSON.parse(raw) as Intent;
        if (!Number.isInteger(item.id) || !item.instance || !item.actor || !item.key || !["delays", "notice-attempts", "message-drafts", "reschedule"].includes(item.kind) || !item.body) throw new Error();
        setPending(item);
      }
      setRecoveryReady(true);
    } catch { setError(t("Saved follow-up recovery is unreadable. Keep this tab and contact support.")); }
  }, []);
  async function send(item: Intent) {
    if (item.actor !== actor) { setError(t("Sign in as the staff member who started this action.")); return; }
    setBusy(true); setError(""); setMessage(""); setDraft(null); setRejected(false);
    try {
      const response = await fetch(`/api/appointments/${item.id}/${item.kind}`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": item.instance, "Idempotency-Key": item.key }, body: JSON.stringify(item.body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) { if (response.status >= 400 && response.status < 500) setRejected(true); const issue = await response.json().catch(() => null); throw new Error(issue?.error ?? "Could not confirm this action. Retry the original request."); }
      if (item.kind === "message-drafts") {
        const receipt = await response.json();
        if (typeof receipt.content !== "string") throw new Error("Could not read the draft. Retry the original request.");
        if (item.context?.date === date && item.context?.provider === provider) {
          setDraft({ content: receipt.content, appointmentId: item.id });
        }
      }
      sessionStorage.removeItem(pendingKey); setPending(null); setLoaded(false);
      if (item.kind === "reschedule") { setDirect(null); setMessage(t("Appointment rescheduled.")); }
      else if (item.kind === "message-drafts") setMessage(item.context?.date === date && item.context?.provider === provider
        ? "Message prepared. It has not been sent. Reload follow-up to continue."
        : "The earlier message was prepared but is hidden because the selection changed. Return to its original date and prepare it again. Nothing was sent.");
      else setMessage("Follow-up saved. Reload the list to see the current status.");
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Retry the original request."); }
    finally { setBusy(false); }
  }
  function start(appointment: Appointment, kind: Intent["kind"], body: Intent["body"], key: string = crypto.randomUUID()) {
    if (busy || pending || !recoveryReady || (role !== "receptionist" && role !== "identity_steward")) return;
    const item: Intent = { id: appointment.id, instance: appointment.instance, actor, key, kind, body, context: { date, provider } };
    try { sessionStorage.setItem(pendingKey, JSON.stringify(item)); setPending(item); void send(item); }
    catch { setError(t("Could not save recovery information. No action was sent.")); }
  }
  async function load(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); if (!date) { setError(t("Choose a date to load follow-up visits.")); return; } setBusy(true); setError(""); setMessage(""); setDraft(null); setSavedDrafts(null); setLoaded(false); setPreparationVisits(null); setBulk(null);
    // A refreshed template list may no longer contain a previously selected
    // ID. Require an explicit selection from the newly loaded list so a blank
    // selector can never submit an invisible, stale template.
    setTemplateId(""); setPreparationTemplateId(""); setAbsenceTemplateId("");
    setDelays([]); setNotices([]); setAffected([]);
    try {
      const query = encodeURIComponent(date);
      const paths = [`/api/appointments/delays?date=${query}`, `/api/appointments/notice-retries?date=${query}`, `/api/message-templates`];
      if (provider.trim()) paths.push(`/api/appointments/affected?date=${query}&provider=${encodeURIComponent(provider.trim())}`);
      const responses = await Promise.all(paths.map((path) => fetch(path, { cache: "no-store" })));
      if (responses.some((response) => response.status === 401)) { onExpired(); return; }
      if (responses.some((response) => !response.ok)) throw new Error(t("Follow-up could not load. Check your session and selections, then retry."));
      const [delayRows, noticeRows, templateRows, affectedRows] = await Promise.all(responses.map((response) => response.json()));
      if (!Array.isArray(delayRows) || !Array.isArray(noticeRows) || !Array.isArray(templateRows) ||
          (provider.trim() && !Array.isArray(affectedRows)) ||
          !delayRows.every((row) => validAppointment(row?.appointment) && validVersion(row?.estimate?.id) && Number.isInteger(row.estimate.minutes) && typeof row.estimate.uncertain === "boolean") ||
          !noticeRows.every((row) => validAppointment(row?.appointment) && validVersion(row.id) && ["retry", "assisted_contact"].includes(row.outcome)) ||
          !templateRows.every((row) => validVersion(row?.id) && typeof row.purpose === "string" && typeof row.body === "string") ||
          (affectedRows && !affectedRows.every((row: Affected) => validAppointment(row) && validVersion(row.latestDelayId, true) && validVersion(row.latestNoticeId, true) && (row.absenceId == null || validVersion(row.absenceId))))) {
        throw new Error("Follow-up information is incomplete. Retry loading the list.");
      }
      setDelays(delayRows); setNotices(noticeRows); setTemplates(templateRows); setAffected(affectedRows ?? []); setLoaded(true);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Follow-up could not load."); }
    finally { setBusy(false); }
  }
  // Keys are fixed by absence, template and visit, within the current staff
  // member's request-key scope. Another staff member may create another draft.
  async function draftAll() {
    const targets = affected.filter((item) => item.absenceId);
    if (busy || pending || !recoveryReady || (role !== "receptionist" && role !== "identity_steward") || !absenceTemplateId || targets.length === 0) return;
    setBusy(true); setError(""); setBulk(null); setDraft(null);
    const result = { drafted: 0, already: 0, failed: [] as string[], drafts: [] as { id: number; patient: string; text: string }[] };
    let nextIndex = 0;
    try {
      for (const [index, item] of targets.entries()) {
        nextIndex = index;
        const key = `absence-${item.absenceId}-template-${absenceTemplateId}-visit-${item.id}`;
        let response: Response;
        try {
          response = await fetch(`/api/appointments/${item.id}/message-drafts`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": item.instance, "Idempotency-Key": key }, body: JSON.stringify({ templateId: Number(absenceTemplateId), absenceId: item.absenceId }) });
        } catch {
          result.failed.push(`${patientLabel(item)} · Appointment ${item.id}: result unknown; run the batch again to confirm`);
          continue;
        }
        if (response.status === 401) {
          for (const remaining of targets.slice(index)) {
            result.failed.push(`${patientLabel(remaining)} · Appointment ${remaining.id}: session expired; sign in and run the batch again`);
          }
          setBulk(result); onExpired(); return;
        }
        if (response.ok) {
          const receipt = await response.json().catch(() => null);
          if (typeof receipt?.content !== "string") {
            result.failed.push(`${patientLabel(item)} · Appointment ${item.id}: draft could not be read; run the batch again to confirm`);
            continue;
          }
          result.drafts.push({ id: item.id, patient: patientLabel(item), text: receipt.content });
          if (response.status === 201) result.drafted++; else result.already++;
          continue;
        }
        const issue = await response.json().catch(() => null);
        result.failed.push(`${patientLabel(item)} · Appointment ${item.id}: ${issue?.error ?? "result unknown; run it again to confirm"}`);
      }
      setBulk(result);
    } catch {
      // The current request may have committed before an unexpected failure.
      // Include it and every untouched visit so the operator can retry safely.
      for (const remaining of targets.slice(nextIndex)) {
        result.failed.push(`${patientLabel(remaining)} · Appointment ${remaining.id}: result unknown; run the batch again to confirm`);
      }
      setError("The batch stopped unexpectedly. Run it again to confirm the remaining drafts.");
      setBulk(result);
    }
    finally { setBusy(false); }
  }
  async function loadPreparationVisits() {
    setBusy(true); setError(""); setPreparationVisits(null);
    try {
      const response = await fetch(`/api/appointments?date=${encodeURIComponent(date)}`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error(t("Appointments could not load. Retry the selected date."));
      const visits: unknown = await response.json();
      if (!Array.isArray(visits) || !visits.every(validAppointment)) throw new Error("Appointments information is incomplete. Retry loading scheduled visits.");
      setPreparationVisits(visits.filter((visit) => visit.status === "scheduled"));
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Appointments could not load."); }
    finally { setBusy(false); }
  }
  async function loadSavedDrafts(appointment: Appointment) {
    setBusy(true); setError(""); setSavedDrafts(null);
    try {
      const response = await fetch(`/api/appointments/${appointment.id}/message-drafts`, { cache: "no-store", headers: { "Demo-Instance": appointment.instance } });
      if (response.status === 401) { onExpired(); return; }
      if (response.status === 409) throw new Error("The database changed. Reload follow-up before reviewing saved messages.");
      if (!response.ok) throw new Error("Saved messages could not be loaded. Try again.");
      const rows: unknown = await response.json();
      if (!Array.isArray(rows) || !rows.every((row) => row && validVersion(row.id) && row.appointmentId === appointment.id && typeof row.content === "string" && typeof row.createdAt === "string" && !Number.isNaN(Date.parse(row.createdAt)))) {
        throw new Error("Saved messages could not be read. Try again.");
      }
      setSavedDrafts({ appointment, rows });
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Saved messages could not be loaded."); }
    finally { setBusy(false); }
  }
  return <section aria-labelledby="follow-up-heading">
    <h2 id="follow-up-heading">{t("Reception follow-up")}</h2>
    {message && <p className="success" role="status">{message}</p>}
    {canWrite && direct && <section aria-label={t("Reschedule a recent booking")}>
      {directVisits.loading && <p role="status">{t("Finding the appointment…")}</p>}
      {directVisits.error && <p role="alert">{t("Could not load this appointment. Refresh to retry.")}</p>}
      {directVisits.ready && !directVisit && <p>{t("This appointment is no longer scheduled.")}</p>}
      {directVisit && <Reschedule startOpen appointment={directVisit} disabled={busy || Boolean(pending) || !recoveryReady}
        onExpired={onExpired} onMove={(target) => start(directVisit, "reschedule", target)} />}
    </section>}
    <form onSubmit={(event) => void load(event)}>
      <label>{t("Facility date")} <input required disabled={busy} type="date" value={date} onChange={(event) => { setDate(event.target.value); setProvider(""); setLoaded(false); setPreparationVisits(null); setDraft(null); setSavedDrafts(null); setBulk(null); setMessage(""); if (recoveryReady) setError(""); }} /></label>
      <ProviderSelect date={date} label={t("Provider for affected visits")} disabled={busy} value={provider} onChange={(value) => { setProvider(value); setLoaded(false); setPreparationVisits(null); setDraft(null); setSavedDrafts(null); setBulk(null); setMessage(""); if (recoveryReady) setError(""); }} />
      <button disabled={busy || !recoveryReady}>{t("Load follow-up")}</button>
    </form>
    {busy && <p role="status">Working on follow-up…</p>}
    {error && <p role="alert">{error}</p>}
    {pending && <div role="region" aria-label={t("Unconfirmed follow-up")}><p>{t("Retry the original action to confirm its result. Keep this tab open.")}</p><button disabled={busy} onClick={() => void send(pending)}>{t("Retry follow-up")}</button>{rejected && <><p>{t("Refresh the list and check the current record before clearing this request; an earlier attempt may have succeeded.")}</p><button disabled={busy} onClick={() => { if (!window.confirm(t("Have you checked the current follow-up and want to clear this request?"))) return; try { sessionStorage.removeItem(pendingKey); setPending(null); setRejected(false); setLoaded(false); } catch { setError(t("Could not clear saved recovery information.")); } }}>{t("Clear checked follow-up")}</button></>}</div>}
    {draft && <section aria-label={t("Prepared message")}><h3>{t("Prepared message")}</h3><p>Appointment {draft.appointmentId}</p><p>{draft.content}</p><p>{t("This draft has not been sent.")}</p></section>}
    {savedDrafts && <section aria-labelledby="saved-drafts-heading"><h3 id="saved-drafts-heading">Saved messages for {patientLabel(savedDrafts.appointment)} · Appointment {savedDrafts.appointment.id}</h3><p>These are drafts. Saving a draft does not send it.</p>{savedDrafts.rows.length ? <ul>{savedDrafts.rows.map((row) => <li key={row.id}><p>{row.content}</p><p>Prepared {new Date(row.createdAt).toLocaleString()}</p></li>)}</ul> : <p>No saved messages for this appointment.</p>}<button type="button" onClick={() => setSavedDrafts(null)}>Close saved messages</button></section>}
    {loaded && <>
      {(role === "receptionist" || role === "identity_steward") && <section aria-label={t("Preparation messages")}><h3>{t("Preparation messages")}</h3>
        <label>{t("Preparation message template")} <select disabled={busy} value={preparationTemplateId} onChange={(event) => setPreparationTemplateId(event.target.value)}><option value="">{t("Select a template")}</option>{templates.filter((template) => template.purpose === "preparation").map((template) => <option key={template.id} value={template.id}>{template.body}</option>)}</select></label>
        {templates.filter((template) => template.purpose === "preparation").length === 0 && <p>No preparation template is available. Ask a scheduling administrator to publish one.</p>}
        <button disabled={busy || Boolean(pending)} onClick={() => void loadPreparationVisits()}>{t("Load scheduled visits")}</button>
        {preparationVisits && (preparationVisits.length ? <ul>{preparationVisits.map((visit) => <li key={visit.id}><span id={`preparation-context-${visit.id}`}>{patientLabel(visit)} · Appointment {visit.id} · {t(visit.service)}</span><button aria-describedby={`preparation-context-${visit.id}`} disabled={busy || Boolean(pending) || !recoveryReady || !preparationTemplateId} onClick={() => start(visit, "message-drafts", { templateId: Number(preparationTemplateId) })}>{t("Prepare message")}</button></li>)}</ul> : <p>{t("No scheduled visits for this date.")}</p>)}
      </section>}
      <h3>{t("Unresolved delays")}</h3>
      {(role === "receptionist" || role === "identity_steward") && <label>{t("Delay message template")} <select disabled={busy} value={templateId} onChange={(event) => setTemplateId(event.target.value)}><option value="">{t("Select a template")}</option>{templates.filter((template) => template.purpose === "delay").map((template) => <option key={template.id} value={template.id}>{template.body}</option>)}</select></label>}
      {canWrite && templates.every((template) => template.purpose !== "delay") && <p>No delay template is available. Ask a scheduling administrator to publish one.</p>}
      {(role === "receptionist" || role === "identity_steward") && <label>{t("Updated delay in minutes")} <input type="number" min="1" max="480" value={minutes} onChange={(event) => setMinutes(event.target.value)} /></label>}
      {delays.length ? <ul>{delays.map(({ appointment, estimate }) => <li key={appointment.id}><span id={`delay-context-${appointment.id}`}>{patientLabel(appointment)} · Appointment {appointment.id} · {t(appointment.service)} · {estimate.uncertain ? t("Duration unknown") : t("Approximately {minutes} minutes", { minutes: estimate.minutes })} · {t(appointment.status.replaceAll("_", " "))}</span>{(role === "receptionist" || role === "identity_steward") && <button aria-describedby={`delay-context-${appointment.id}`} disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => start(appointment, "delays", { minutes: 0, uncertain: false, expectedId: estimate.id })} >{t("Clear delay")}</button>}{(role === "receptionist" || role === "identity_steward") && <><button aria-describedby={`delay-context-${appointment.id}`} disabled={busy || Boolean(pending) || !recoveryReady || !Number.isInteger(Number(minutes)) || Number(minutes) < 1 || Number(minutes) > 480} onClick={() => start(appointment, "delays", { minutes: Number(minutes), uncertain: false, expectedId: estimate.id })}>{t("Update estimate")}</button><button aria-describedby={`delay-context-${appointment.id}`} disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => start(appointment, "delays", { minutes: 0, uncertain: true, expectedId: estimate.id })}>{t("Mark duration unknown")}</button><button aria-describedby={`delay-context-${appointment.id}`} disabled={busy || Boolean(pending) || !recoveryReady || !templateId} onClick={() => start(appointment, "message-drafts", { templateId: Number(templateId), delayId: estimate.id })}>{t("Prepare delay message")}</button></>}</li>)}</ul> : <p>{t("No unresolved delays.")}</p>}
      <h3>{t("Contact follow-up")}</h3><p>Contact attempts are recorded by staff after they reach out. This screen does not send messages or verify delivery.</p><p>{t("Use assisted contact when someone needs help being reached. The follow-up stays open until contact is recorded.")}</p>
      {notices.length ? <ul>{notices.map(({ id, appointment, outcome }) => <li key={appointment.id}><span id={`contact-context-${appointment.id}`}>{patientLabel(appointment)} · Appointment {appointment.id} · {t(appointment.service)} · {t(outcome.replaceAll("_", " "))} · {t(appointment.status.replaceAll("_", " "))}</span>{canWrite && <><button aria-describedby={`contact-context-${appointment.id}`} disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => { if (window.confirm(t("Confirm contact was completed for {patient}?", { patient: patientLabel(appointment) }))) start(appointment, "notice-attempts", { outcome: "contacted", expectedId: id }); }}>{t("Record contact")}</button><button aria-describedby={`contact-context-${appointment.id}`} className="secondary" disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => { if (window.confirm(t("Record another failed contact attempt for {patient}?", { patient: patientLabel(appointment) }))) start(appointment, "notice-attempts", { outcome: "retry", expectedId: id }); }}>{t("Record another failed attempt")}</button><button aria-describedby={`contact-context-${appointment.id}`} className="secondary" disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => { if (window.confirm(`Record that ${patientLabel(appointment)} needs assisted contact?`)) start(appointment, "notice-attempts", { outcome: "assisted_contact", expectedId: id }); }}>{t("Needs assisted contact")}</button></>}</li>)}</ul> : <p>{t("No contact retries.")}</p>}
      {provider.trim() && <><h3>{t("Affected visits")}</h3>{affected.some((item) => item.absenceId) && <p role="status">{t("A clinician absence is declared for this provider on this date. Drafts are not sent.")}</p>}{(role === "receptionist" || role === "identity_steward") && affected.some((item) => item.absenceId) && <label>{t("Absence message template")} <select disabled={busy} value={absenceTemplateId} onChange={(event) => setAbsenceTemplateId(event.target.value)}><option value="">{t("Select a template")}</option>{templates.filter((template) => template.purpose === "absence").map((template) => <option key={template.id} value={template.id}>{template.body}</option>)}</select></label>}{canWrite && affected.some((item) => item.absenceId) && templates.every((template) => template.purpose !== "absence") && <p>No absence template is available. Ask a scheduling administrator to publish one.</p>}{(role === "receptionist" || role === "identity_steward") && affected.some((item) => item.absenceId) && <button disabled={busy || Boolean(pending) || !recoveryReady || !absenceTemplateId} onClick={() => void draftAll()}>{t("Draft absence notices for all {count} affected visits", { count: affected.filter((item) => item.absenceId).length })}</button>}{bulk && <section aria-label={t("Bulk draft result")} role="status"><p>{t("{drafted} drafted, {already} already drafted, {failed} failed. Nothing has been sent.", { drafted: bulk.drafted, already: bulk.already, failed: bulk.failed.length })}</p>{bulk.drafts.length > 0 && <ul aria-label="Prepared absence notices">{bulk.drafts.map((item) => <li key={item.id}><strong>{item.patient}</strong><p>{item.text}</p></li>)}</ul>}{bulk.failed.length > 0 && <ul>{bulk.failed.map((line) => <li key={line}>{line}</li>)}</ul>}</section>}{affected.length ? <ul>{affected.map((item) => <li key={item.id}><span id={`affected-context-${item.id}`}>{patientLabel(item)} · Appointment {item.id} · {t(item.service)} · {t(item.status.replaceAll("_", " "))}{item.absenceId ? ` · ${t("clinician absent")}` : ""}</span>{(role === "receptionist" || role === "identity_steward") && item.absenceId && <button aria-describedby={`affected-context-${item.id}`} disabled={busy || Boolean(pending) || !recoveryReady || !absenceTemplateId} onClick={() => start(item, "message-drafts", { templateId: Number(absenceTemplateId), absenceId: item.absenceId ?? undefined }, `absence-${item.absenceId}-template-${absenceTemplateId}-visit-${item.id}`)}>{t("Draft absence notice")}</button>}{(role === "receptionist" || role === "identity_steward") && item.status === "scheduled" && <Reschedule appointment={item} disabled={busy || Boolean(pending) || !recoveryReady} onExpired={onExpired} onMove={(target) => start(item, "reschedule", target)} />}{(role === "receptionist" || role === "identity_steward") && <><button aria-describedby={`affected-context-${item.id}`} disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => start(item, "delays", { minutes: 0, uncertain: true, expectedId: item.latestDelayId })}>{t("Record unknown delay")}</button><button aria-describedby={`affected-context-${item.id}`} disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => { if (window.confirm(t("Record that contact needs retry for {patient}?", { patient: patientLabel(item) }))) start(item, "notice-attempts", { outcome: "retry", expectedId: item.latestNoticeId }); }}>{t("Record contact retry")}</button><button aria-describedby={`affected-context-${item.id}`} className="secondary" disabled={busy || Boolean(pending) || !recoveryReady} onClick={() => { if (window.confirm(`Record that ${patientLabel(item)} needs assisted contact?`)) start(item, "notice-attempts", { outcome: "assisted_contact", expectedId: item.latestNoticeId }); }}>{t("Needs assisted contact")}</button></>}</li>)}</ul> : <p>{t("No affected visits.")}</p>}</>}
      {affected.length > 0 && <section aria-labelledby="saved-message-list-heading"><h3 id="saved-message-list-heading">Review saved messages</h3><p>Choose an affected appointment to review its saved drafts.</p><ul>{affected.map((item) => <li key={item.id}>{patientLabel(item)} · Appointment {item.id} <button type="button" disabled={busy} onClick={() => void loadSavedDrafts(item)}>View saved messages for appointment {item.id}</button></li>)}</ul></section>}
    </>}
  </section>;
}
