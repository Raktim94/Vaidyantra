"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useDirectory } from "./directory";
import { useLiveReload } from "./tabs";
import { useSite } from "../site";

const kinds: Record<string, string> = { incident: "Incident", complaint: "Complaint", waste: "Waste", sharps: "Sharps" };
type Incident = { createdBy: string; containerRef?: string; location?: string; exposure?: boolean; id: number; kind: string; summary: string; severity: string; state: string; revision: number; assignedTo: string; dueDate: string; doneNote: string; doneBy: string };
const states: Record<string, string> = { reported: "Reported", under_review: "Under review", action_assigned: "Action assigned", action_done: "Action done", verified: "Verified", closed: "Closed" };
export function Incidents({ role, actor, instance, csrf, onExpired }: { role: string; actor: string; instance: string; csrf: string; onExpired: () => void }) {
  const { demo } = useSite();
  const { t } = useT();
  const [message, setMessage] = useState(""); const { people, nameOf } = useDirectory();
  const [kind, setKind] = useState("incident"); const [summary, setSummary] = useState(""); const [severity, setSeverity] = useState("low");
  const [containerRef, setContainerRef] = useState("");
  const [location, setLocation] = useState("");
  const [exposure, setExposure] = useState(false);
  const hasContainer = kind === "waste" || kind === "sharps";
  const forceHigh = kind === "sharps" && exposure;
  const [drafts, setDrafts] = useState<Record<number, { assignee?: string; dueDate?: string; note?: string }>>({});
  const [items, setItems] = useState<Incident[] | null>(null); const [error, setError] = useState(""); const [busy, setBusy] = useState(false); const key = useRef<string | null>(null);
  async function load() { const response = await fetch("/api/incidents", { cache: "no-store" }); if (response.status === 401) { onExpired(); return; } if (!response.ok) throw new Error(t("Could not load reports.")); setItems(await response.json()); }
  useEffect(() => { void load().catch(() => setError(t("Could not load reports."))); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useLiveReload(load, true);
  async function send(path: string, body: object, creating = false) {
    setBusy(true); setError(""); setMessage(""); if (creating && !key.current) key.current = crypto.randomUUID();
    try { const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, ...(creating ? { "Idempotency-Key": key.current! } : {}) }, body: JSON.stringify(body) });
      if (response.status === 401) { onExpired(); return; } if (!response.ok) { if (creating && response.status < 500) key.current = null; throw new Error((await response.json().catch(() => null))?.error ?? t("Could not save the report.")); }
      if (creating) { key.current = null; setSummary(""); setContainerRef(""); setLocation(""); setExposure(false); } await load(); setMessage(t("Report saved."));
    } catch (e) { setError(e instanceof Error ? e.message : t("Could not save the report.")); } finally { setBusy(false); }
  }
  function create(e: FormEvent) {
    e.preventDefault();
    void send("/api/incidents", {
      kind, summary, severity: forceHigh ? "high" : severity,
      ...(hasContainer && { containerRef, location }),
      ...(kind === "sharps" && { exposure }),
    }, true);
  }
  return <WorklistSection><h2>{t("Incidents and complaints")}</h2><form onSubmit={create}>
    <label>{t("Kind")} <select value={kind} onChange={e => { setKind(e.target.value); setExposure(false); }}>
      {Object.entries(kinds).map(([value, label]) => <option key={value} value={value}>{t(label)}</option>)}
    </select></label>
    {hasContainer && <>
      <label>{t("Container reference")} <input maxLength={40} value={containerRef} onChange={e => setContainerRef(e.target.value)} /></label>
      <label>{t("Location")} <input maxLength={60} value={location} onChange={e => setLocation(e.target.value)} /></label>
    </>}
    {kind === "sharps" && <>
      <label><input type="checkbox" checked={exposure} onChange={e => setExposure(e.target.checked)} aria-describedby="exposure-help" /> {t("Exposure involving a person")}</label>
      <p id="exposure-help">{t("Select this for a needlestick or other exposure to flag the report as high severity for doctors and facility administrators.")}</p>
    </>}
    <label>{t(demo ? "Summary (synthetic data only)" : "Summary")} <input required maxLength={200} value={summary} onChange={e => setSummary(e.target.value)} /></label>
    <label>{t("Severity")} <select disabled={forceHigh} value={forceHigh ? "high" : severity} onChange={e => setSeverity(e.target.value)}><option value="low">{t("Low")}</option><option value="medium">{t("Medium")}</option><option value="high">{t("High")}</option></select></label>
    <button disabled={busy} type="submit">{t("Report")}</button></form>
    <Feedback error={error} message={message} />{items && items.length === 0 && <EmptyState>{t("Report an incident or complaint to start the list.")}</EmptyState>}
    {items && Object.keys(states).filter(state => items.some(item => item.state === state)).map(state => <section key={state}><h3>{t(states[state])}</h3><ul>{items.filter(item => item.state === state).map(item => {
      const admin = role === "facility_admin"; const canDone = state === "action_assigned" && item.assignedTo === actor;
      let target = ""; let label = "";
      if (admin && state === "reported") { target = "under_review"; label = "Start review"; }
      if (admin && state === "under_review") { target = "action_assigned"; label = "Assign action"; }
      if (canDone) { target = "action_done"; label = "Mark action done"; }
      if (admin && state === "action_done" && actor !== item.doneBy && actor !== item.assignedTo) { target = "verified"; label = "Verify action"; }
      if (admin && state === "verified") { target = "closed"; label = "Close report"; }
      const { assignee = "", dueDate = "", note = "" } = drafts[item.id] ?? {};
      const edit = (change: { assignee?: string; dueDate?: string; note?: string }) => setDrafts((current) => ({ ...current, [item.id]: { ...current[item.id], ...change } }));
      return <li key={item.id}><p>{item.summary} · {t(kinds[item.kind])} · {t(item.severity === "high" ? "High" : item.severity === "medium" ? "Medium" : "Low")}</p>
        {item.exposure && <p>{t("Exposure involving a person")}</p>}
        {item.containerRef && <p>{t("Container reference")}: {item.containerRef}</p>}
        {item.location && <p>{t("Location")}: {item.location}</p>}
        {item.assignedTo && <p>{t("Assigned to")}: {nameOf(item.assignedTo)} · {t("Due date")}: {item.dueDate}</p>}{item.doneNote && <p>{item.doneNote}</p>}
        {target === "action_assigned" && <><label>{t("Assign to")} <select value={assignee} onChange={e => edit({ assignee: e.target.value })}><option value="">{t("Choose a colleague")}</option>{people.filter(person =>
          (item.kind !== "waste" && item.kind !== "sharps") || person.staffId === item.createdBy ||
          person.role === "facility_admin" || (item.exposure && person.role === "doctor")
        ).map(person => <option key={person.staffId} value={person.staffId}>{person.displayName}</option>)}</select></label><label>{t("Due date")} <input type="date" value={dueDate} onChange={e => edit({ dueDate: e.target.value })} /></label></>}
        {canDone && <label>{t("Completion note")} <input maxLength={200} value={note} onChange={e => edit({ note: e.target.value })} /></label>}
        {target && <button disabled={busy || (target === "action_assigned" && (!assignee || !dueDate)) || (canDone && !note.trim())} onClick={() => void send(`/api/incidents/${item.id}/actions`, { state: target, expectedRevision: item.revision, assignedTo: assignee, dueDate, doneNote: note })}>{t(label)}</button>}
      </li>;
    })}</ul></section>)}
  </WorklistSection>;
}
