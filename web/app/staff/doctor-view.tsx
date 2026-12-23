"use client";

import { useEffect, useRef, useState } from "react";
import { useT } from "../i18n";
import { CountUp, Skeleton } from "../ui";
import { facilityClock, patientLabel, services, statuses, type Appointment, type SchedulingPolicy } from "../front-desk/model";
import { LabOrders } from "./lab-orders";
import { VisitNote } from "./visit-note";
import { useLiveReload } from "./tabs";
import { LabSendouts } from "./lab-sendouts";
import { VisitHistory } from "./visit-history";
import { PriorLabResults } from "./prior-lab-results";

// Visits for a doctor on the selected facility date. A handoff records reception progress only. A doctor can sign
// one visit note for a handed-off visit; reception cannot read those notes.
export function DoctorView({ instance, csrf, onExpired }: { instance: string; csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const [data, setData] = useState<{ policy: SchedulingPolicy; date: string; visits: Appointment[] } | null>(null);
  // Changing the date would drop a note that is typed but not signed.
  // Several notes can be open in turn, so remember each one.
  const [unsignedIds, setUnsignedIds] = useState<number[]>([]);
  const typing = unsignedIds.length > 0;
  const [date, setDate] = useState("");
  const [patient, setPatient] = useState("");
  const [refresh, setRefresh] = useState(0);
  const requestId = useRef(0);
  const [openNote, setOpenNote] = useState<number | null>(null);
  const [opened, setOpened] = useState<Set<number>>(new Set());
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    let active = true;
    async function load() {
      const current = ++requestId.current;
      setBusy(true); setError("");
      try {
        const policyResponse = await fetch("/api/scheduling-policy", { cache: "no-store" });
        if (!active || current !== requestId.current) return;
        if (policyResponse.status === 401) { onExpired(); return; }
        if (!policyResponse.ok) throw new Error();
        const policy: SchedulingPolicy = await policyResponse.json();
        const requestedDate = date || policy.today;
        const response = await fetch(`/api/appointments?date=${encodeURIComponent(requestedDate)}`, { cache: "no-store" });
        if (!active || current !== requestId.current) return;
        if (response.status === 401) { onExpired(); return; }
        if (!response.ok) throw new Error();
        const visits: Appointment[] = await response.json();
        if (!active || current !== requestId.current) return;
        setData({ policy, date: requestedDate, visits }); setNow(Date.now());
      } catch { if (active && current === requestId.current) setError(t("Visits could not be loaded. Refresh to retry.")); }
      finally { if (active && current === requestId.current) setBusy(false); }
    }
    void load();
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") void load(); }, 30_000);
    return () => { active = false; window.clearInterval(timer); };
  }, [date, refresh]);

  useLiveReload(async () => setRefresh((value) => value + 1));
  const clock = data ? facilityClock(data.policy.timeZone) : null;
  const byTime = (a: Appointment, b: Appointment) => a.startsAt.localeCompare(b.startsAt);
  const currentData = data && data.date === (date || data.policy.today) ? data : null;
  const visits = currentData?.visits ?? [];
  const ready = visits.filter((v) => v.status === "handed_off").sort(byTime);
  const atDesk = visits.filter((v) => v.status === "checked_in" || v.status === "late").sort(byTime);
  const later = visits.filter((v) => v.status === "scheduled").sort(byTime);
  const groups: { id: string; title: string; empty: string; items: Appointment[] }[] = [
    { id: "ready", title: "Handed off to you", empty: "No patients have been handed off yet.", items: ready },
    { id: "desk", title: "Checked in at the desk", empty: "No one is waiting at the desk.", items: atDesk },
    { id: "later", title: "Scheduled, not yet arrived", empty: "No visits are waiting to arrive.", items: later },
  ];
  const patientQuery = patient.trim().toLocaleLowerCase();

  return <section aria-labelledby="doctor-heading">
    <div className="overview-head"><div><h2 id="doctor-heading">{t("Doctor view")}</h2><p>{data ? `${t("Facility time zone")} ${clock?.name ?? data.policy.timeZone}` : t("Today's visits")}</p></div>
      <button className="secondary" disabled={busy} onClick={() => setRefresh((value) => value + 1)}>{busy ? t("Refreshing…") : t("Refresh figures")}</button></div>
    {data && <label>{t("Visit date")} <input type="date" disabled={typing} value={date || data.policy.today} onChange={(event) => { setDate(event.target.value); setOpenNote(null); }} /></label>}
    {typing && <p className="help">{t("Sign or close the visit note to change the date.")}</p>}
    <label>{t("Filter visits by patient alias")} <input value={patient} maxLength={100} disabled={openNote !== null} onChange={(event) => setPatient(event.target.value)} /></label>
    {openNote !== null && <p className="help">{t("Close the visit note to change the patient filter.")}</p>}
    <LabSendouts orders={[]} doctor instance={instance} csrf={csrf} onExpired={onExpired} />
    <p className="help">{t("Counts show all visits for the selected date, including those hidden by the filter.")}</p>
    <p className="help">{t("A handoff records reception progress, not a consultation. This view shows visits assigned to your department. If you have no department, it shows unassigned visits. Reception cannot read visit notes.")}</p>
    {error && <p role="alert" className="error">{error}</p>}
    {busy && !currentData && <p role="status">{t("Loading visits…")}</p>}
    {currentData && <>
      <div className="stat-grid">
        <div className="stat-card"><span className="stat-title">{t("Handed off to you")}</span><strong><CountUp value={ready.length} /></strong></div>
        <div className={`stat-card ${atDesk.length ? "warn" : ""}`}><span className="stat-title">{t("Checked in at the desk")}</span><strong><CountUp value={atDesk.length} /></strong></div>
        <div className="stat-card"><span className="stat-title">{t("Scheduled, not yet arrived")}</span><strong>{later.length}</strong></div>
      </div>
      {groups.map((group) => {
        const matches = group.items.filter((visit) => visit.alias.toLocaleLowerCase().includes(patientQuery));
        return <div key={group.id} className="overview-panel overview-visits"><h3>{t(group.title)}</h3>
        {matches.length === 0 ? <p className="help">{t(patientQuery && group.items.length ? "No visits match this patient alias." : group.empty)}</p> : <ul className="overview-visit-list">{matches.map((visit) => <li key={visit.id}>
          <div><strong>{patientLabel(visit)}</strong><span className="cell-meta">{clock?.time(new Date(visit.startsAt))} · {t(services[visit.service] ?? visit.service)}{visit.waitingSince && group.id === "desk" && currentData.date === currentData.policy.today ? ` · ${t("Waiting {minutes} min", { minutes: Math.max(0, Math.floor((now - Date.parse(visit.waitingSince)) / 60_000)) })}` : ""}</span></div>
          <span className={`status status-${visit.status}`}>{t(statuses[visit.status])}</span>
          {group.id === "ready" && <button className="secondary" aria-expanded={openNote === visit.id} aria-controls={`visit-note-${visit.id}`} onClick={() => { setOpened((seen) => new Set(seen).add(visit.id)); setOpenNote(openNote === visit.id ? null : visit.id); }}>{openNote === visit.id ? t("Hide visit note") : t("Visit note")}</button>}
          {group.id === "ready" && (openNote === visit.id || opened.has(visit.id)) && <div id={`visit-note-${visit.id}`} className="visit-note-slot" hidden={openNote !== visit.id}><VisitNote onUnsigned={(value) => setUnsignedIds((ids) => value ? [...ids.filter((id) => id !== visit.id), visit.id] : ids.filter((id) => id !== visit.id))} appointmentId={visit.id} instance={visit.instance} csrf={csrf} onExpired={onExpired} /><VisitHistory appointmentId={visit.id} timeZone={currentData.policy.timeZone} onExpired={onExpired} /><PriorLabResults appointmentId={visit.id} timeZone={currentData.policy.timeZone} onExpired={onExpired} /><LabOrders appointmentId={visit.id} instance={visit.instance} csrf={csrf} onExpired={onExpired} /></div>}
          </li>)}</ul>}
      </div>; })}
    </>}
  </section>;
}
