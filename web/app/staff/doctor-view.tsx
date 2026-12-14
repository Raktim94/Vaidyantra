"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { facilityClock, patientLabel, services, statuses, type Appointment, type SchedulingPolicy } from "../front-desk/model";
import { LabOrders } from "./lab-orders";
import { VisitNote } from "./visit-note";
import { VisitHistory } from "./visit-history";
import { PriorLabResults } from "./prior-lab-results";

// Today's visits for a doctor. A handoff records reception progress only. A doctor can sign
// one visit note for a handed-off visit; reception cannot read those notes.
export function DoctorView({ csrf, onExpired }: { csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const [data, setData] = useState<{ policy: SchedulingPolicy; visits: Appointment[] } | null>(null);
  const [openNote, setOpenNote] = useState<number | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [now, setNow] = useState(() => Date.now());

  async function load() {
    setBusy(true); setError("");
    try {
      const policyResponse = await fetch("/api/scheduling-policy", { cache: "no-store" });
      if (policyResponse.status === 401) { onExpired(); return; }
      if (!policyResponse.ok) throw new Error();
      const policy: SchedulingPolicy = await policyResponse.json();
      const response = await fetch(`/api/appointments?date=${encodeURIComponent(policy.today)}`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      setData({ policy, visits: await response.json() }); setNow(Date.now());
    } catch { setError(t("Today's visits could not be loaded. Refresh to retry.")); }
    finally { setBusy(false); }
  }
  useEffect(() => {
    void load();
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") void load(); }, 30_000);
    return () => window.clearInterval(timer);
  }, []);

  const clock = data ? facilityClock(data.policy.timeZone) : null;
  const byTime = (a: Appointment, b: Appointment) => a.startsAt.localeCompare(b.startsAt);
  const visits = data?.visits ?? [];
  const ready = visits.filter((v) => v.status === "handed_off").sort(byTime);
  const atDesk = visits.filter((v) => v.status === "checked_in" || v.status === "late").sort(byTime);
  const later = visits.filter((v) => v.status === "scheduled").sort(byTime);
  const groups: { id: string; title: string; empty: string; items: Appointment[] }[] = [
    { id: "ready", title: "Handed off to you", empty: "No patients have been handed off yet.", items: ready },
    { id: "desk", title: "Checked in at the desk", empty: "No one is waiting at the desk.", items: atDesk },
    { id: "later", title: "Scheduled, not yet arrived", empty: "No visits are waiting to arrive.", items: later },
  ];

  return <section aria-labelledby="doctor-heading">
    <div className="overview-head"><div><h2 id="doctor-heading">{t("Doctor view")}</h2><p>{data ? `${t("Facility date")} ${data.policy.today}${clock ? " · " + clock.name : ""}` : t("Today's visits")}</p></div>
      <button className="secondary" disabled={busy} onClick={() => void load()}>{busy ? t("Refreshing…") : t("Refresh figures")}</button></div>
    <p className="help">{t("A handoff records reception progress, not a consultation. This view shows visits assigned to your department. If you have no department, it shows unassigned visits. Reception cannot read visit notes.")}</p>
    {error && <p role="alert" className="error">{error}</p>}
    {busy && !data && <p role="status">{t("Loading today's visits…")}</p>}
    {data && <>
      <div className="stat-grid">
        <div className="stat-card"><span className="stat-title">{t("Handed off to you")}</span><strong>{ready.length}</strong></div>
        <div className={`stat-card ${atDesk.length ? "warn" : ""}`}><span className="stat-title">{t("Checked in at the desk")}</span><strong>{atDesk.length}</strong></div>
        <div className="stat-card"><span className="stat-title">{t("Scheduled, not yet arrived")}</span><strong>{later.length}</strong></div>
      </div>
      {groups.map((group) => <div key={group.id} className="overview-panel overview-visits"><h3>{t(group.title)}</h3>
        {group.items.length === 0 ? <p className="help">{t(group.empty)}</p> : <ul className="overview-visit-list">{group.items.map((visit) => <li key={visit.id}>
          <div><strong>{patientLabel(visit)}</strong><span className="cell-meta">{clock?.time(new Date(visit.startsAt))} · {t(services[visit.service] ?? visit.service)}{visit.waitingSince && group.id === "desk" ? ` · ${t("Waiting {minutes} min", { minutes: Math.max(0, Math.floor((now - Date.parse(visit.waitingSince)) / 60_000)) })}` : ""}</span></div>
          <span className={`status status-${visit.status}`}>{t(statuses[visit.status])}</span>
          {group.id === "ready" && <button className="secondary" aria-expanded={openNote === visit.id} aria-controls={`visit-note-${visit.id}`} onClick={() => setOpenNote(openNote === visit.id ? null : visit.id)}>{openNote === visit.id ? t("Hide visit note") : t("Visit note")}</button>}
          {group.id === "ready" && openNote === visit.id && <div id={`visit-note-${visit.id}`} className="visit-note-slot"><VisitNote appointmentId={visit.id} instance={visit.instance} csrf={csrf} onExpired={onExpired} /><VisitHistory appointmentId={visit.id} timeZone={data.policy.timeZone} onExpired={onExpired} /><PriorLabResults appointmentId={visit.id} timeZone={data.policy.timeZone} onExpired={onExpired} /><LabOrders appointmentId={visit.id} instance={visit.instance} csrf={csrf} onExpired={onExpired} /></div>}
          </li>)}</ul>}
      </div>)}
    </>}
  </section>;
}
