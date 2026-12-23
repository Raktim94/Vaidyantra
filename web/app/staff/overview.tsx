"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { BedScenario } from "./bed-scenario";
import { TodayCharts } from "./overview-charts";
import { DailyBriefing } from "./daily-briefing";
import { AdminDashboard } from "./admin-dashboard";
import { Dashboard, OnboardingCard } from "./dashboard";
import { facilityClock, patientLabel, services, type Service } from "../front-desk/model";
import { useSite } from "../site";
import { useLiveReload } from "./tabs";

type Visit = { id: number; alias: string; fullName?: string; service: Service; status: string; startsAt?: string };
type Task = { id: number; title: string; status: string; overdue: boolean; dueAt: string };
type Item = { id: number };
type Review = { id: number; alias: string; reason: string; status: string; overdue?: boolean | null };
type Data = { today: string; timeZone: string; visits: Visit[] | null; queue: number | null; tasks: Task[] | null; items: number | null };

const label = (value: string) => value.replaceAll("_", " ");
const statusOrder = ["scheduled", "checked_in", "late", "handed_off", "cancelled", "no_show"];

async function read<T>(path: string, onExpired: () => void): Promise<T | null> {
  const response = await fetch(path, { cache: "no-store" });
  if (response.status === 401) { onExpired(); throw new Error("expired"); }
  return response.ok ? response.json() : null;
}

function Stat({ title, value, tone = "", note }: { title: string; value: number | string | null; tone?: string; note?: string }) {
  const { t } = useT();
  return <div className={`stat-card ${tone}`}><span className="stat-title">{t(title)}</span><strong>{value ?? "–"}</strong>{note && <span className="stat-note">{note.endsWith(" overdue") ? `${note.slice(0, -8)} ${t("overdue")}` : t(note)}</span>}</div>;
}

// A read-only summary built from the same server endpoints the other tabs use.
// A section that fails to load shows an en dash rather than blocking the rest.
export function Overview({ role, csrf, reviews, onExpired, onOpen, active }: { role: string; csrf: string; reviews: Review[]; onExpired: () => void; onOpen: (tab: string) => void; active: boolean }) {
  const { demo } = useSite();
  const { t } = useT();
  const [data, setData] = useState<Data | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [patients, setPatients] = useState<number | null>(null);
  const [critical, setCritical] = useState<number | null>(null);
  const reception = ["receptionist", "reception_viewer", "identity_steward", "facility_admin"].includes(role);
  const canManageTasks = role === "receptionist" || role === "identity_steward";
  const doctor = role === "doctor";
  const stores = role === "stores_manager" || role === "stores_viewer";

  async function load() {
    setBusy(true); setError("");
    try {
      // Stores roles have no schedule access and show no dated figures.
      const policy = stores ? null : await read<{ today: string; timeZone: string }>("/api/scheduling-policy", onExpired);
      const today = policy?.today ?? "";
      const [visits, queue, tasks, items, dashboard] = await Promise.all([
        (reception || doctor) && today ? read<Visit[]>(`/api/appointments?date=${encodeURIComponent(today)}`, onExpired) : null,
        reception ? read<unknown[]>("/api/outpatient-queue", onExpired) : null,
        canManageTasks ? read<Task[]>("/api/tasks?status=open", onExpired) : null,
        stores ? read<Item[]>("/api/inventory/items", onExpired) : null,
        reception ? read<{ patients: number }>("/api/dashboard", onExpired) : null,
      ]);
      setPatients(dashboard?.patients ?? null);
      // A critical result must be visible on the screen a doctor lands on.
      if (doctor) {
        const lab = await read<{ criticalAcks?: { acknowledgedAt: string | null }[] }>("/api/lab/sendouts", onExpired);
        setCritical(lab ? (lab.criticalAcks ?? []).filter((item) => !item.acknowledgedAt).length : null);
      }
      setData({ today, timeZone: policy?.timeZone ?? "", visits, queue: queue ? queue.length : null, tasks, items: items ? items.length : null });
    } catch (failure) { if (!(failure instanceof Error && failure.message === "expired")) setError(t("Some summary figures could not be loaded.")); }
    finally { setBusy(false); }
  }
  useEffect(() => { if (active) void load(); }, [active]);
  useLiveReload(load, doctor);

  const counts = new Map<string, number>();
  data?.visits?.forEach((visit) => counts.set(visit.status, (counts.get(visit.status) ?? 0) + 1));
  const total = data?.visits?.length ?? 0;
  const statuses = [...statusOrder.filter((s) => counts.has(s)), ...[...counts.keys()].filter((s) => !statusOrder.includes(s))];
  const overdueTasks = data?.tasks?.filter((task) => task.overdue) ?? [];
  const urgentReviews = reviews.filter((review) => review.overdue);
  const actionable = data?.visits?.filter(visit => ["scheduled", "checked_in", "late"].includes(visit.status)) ?? [];
  const clock = data?.timeZone ? facilityClock(data.timeZone) : null;
  const waiting = (counts.get("checked_in") ?? 0) + (counts.get("late") ?? 0);

  return <section aria-labelledby="overview-heading">
    <div className="overview-head"><div><h2 id="overview-heading">{t("Overview")}</h2><p>{data?.today ? `${t("Facility date")} ${data.today}${demo ? ` · ${t("Synthetic single facility")}` : ""}` : demo ? t("Synthetic single facility") : ""}</p></div>
      <button className="secondary" disabled={busy} onClick={() => void load()}>{role === "scheduling_admin" ? (busy ? t("Refreshing facility date…") : t("Refresh facility date")) : (busy ? t("Refreshing…") : t("Refresh figures"))}</button></div>
    {error && <p role="alert" className="error">{error}</p>}
    {busy && !data && <p role="status">{t("Loading overview…")}</p>}
    {data && reception && (!data.visits || data.queue === null || (canManageTasks && !data.tasks)) &&
      <p role="alert" className="error">{t("Some summary figures could not be loaded.")}</p>}
    {reception && <OnboardingCard onOpen={onOpen} />}
    {reception && <>
      <div className="stat-grid">
        <Stat title="Patients on record" value={patients} />
        <Stat title="Appointments today" value={data?.visits ? total : null} />
        <Stat title="Waiting at desk" value={data?.visits ? waiting : null} tone={waiting ? "warn" : ""} note="Checked in or late" />
        {canManageTasks && <Stat title="Open tasks" value={data?.tasks ? data.tasks.length : null} note={data?.tasks ? `${overdueTasks.length} overdue` : undefined} tone={overdueTasks.length ? "danger" : ""} />}
      </div>
      <div className="overview-grid">
        <div className="overview-panel"><h3>{t("Needs attention")}</h3>
          {canManageTasks && !data?.tasks ? <p className="help">{!busy && t("Tasks could not be loaded. Refresh to retry.")}</p> : overdueTasks.length + urgentReviews.length === 0 ? <p className="help">{!busy && t("Nothing is overdue.")}</p> : <ul className="attention">
            {overdueTasks.slice(0, 5).map((task) => <li key={`t${task.id}`}><span>{t("Task")}:</span> {task.title} <span className="cell-meta">{t("Due")} {new Date(task.dueAt).toLocaleString()}</span></li>)}
            {urgentReviews.slice(0, 5).map((review) => <li key={`r${review.id}`}><span>{t("Review")}:</span> {review.alias} · {review.reason}</li>)}</ul>}
        </div>
      </div>
      <details><summary>{t("Show cancellation reviews and appointment status")}</summary>
        <div className="stat-grid"><Stat title="Cancellation reviews" value={reviews.length} note={`${urgentReviews.length} overdue`} tone={urgentReviews.length ? "danger" : ""} /></div>
        <div className="overview-panel"><h3>{t("Today by status")}</h3>
          {!data?.visits ? <p className="help">{!busy && t("Today's appointments are unavailable.")}</p> : total === 0 ? <p className="help">{t("No appointments are booked today.")}</p> :
            <><div className="status-bar" role="img" aria-label={statuses.map((s) => `${counts.get(s)} ${t(label(s))}`).join(", ")}>{statuses.map((s) => <span key={s} className={`seg status-${s}`} style={{ flexGrow: counts.get(s) }} />)}</div>
              <ul className="legend">{statuses.map((s) => <li key={s}><span className={`dot status-${s}`} />{t(label(s))} <strong>{counts.get(s)}</strong></li>)}</ul></>}
        </div>
      </details>
      {data?.visits && data.queue !== null && <DailyBriefing csrf={csrf} onExpired={onExpired} onOpen={onOpen} counts={{ total, scheduled: counts.get("scheduled") ?? 0, checkedIn: counts.get("checked_in") ?? 0, late: counts.get("late") ?? 0, handedOff: counts.get("handed_off") ?? 0, cancelled: counts.get("cancelled") ?? 0, noShow: counts.get("no_show") ?? 0, queue: data.queue, overdueTasks: overdueTasks.length, overdueReviews: urgentReviews.length }} />}
      <details><summary>{t("Show charts")}</summary>
      {data?.visits && data.timeZone && <TodayCharts visits={data.visits} timeZone={data.timeZone} />}
      <Dashboard onExpired={onExpired} onOpen={onOpen} />
      </details>
      <div className="overview-panel overview-visits"><div className="overview-visit-head"><h3>{t("Visits needing action")}</h3><button className="secondary" onClick={() => onOpen("queue")}>{t("Open queue")}</button></div>
        {!data?.visits ? <p className="help">{!busy && t("Today's appointments are unavailable.")}</p> : actionable.length === 0 ? <p className="help">{t("No visits need action right now.")}</p> :
          <ul className="overview-visit-list">{actionable.slice(0, 5).map(visit => <li key={visit.id}>
            <div><strong>{patientLabel(visit)}</strong><span className="cell-meta">{visit.startsAt && clock ? clock.time(new Date(visit.startsAt)) : ""} · {t(services[visit.service] ?? visit.service)}</span></div>
            <span>{t(label(visit.status))}</span>
          </li>)}</ul>}
        {actionable.length > 5 && <p className="help">{t("More visits are in the queue.")}</p>}
      </div>
      <div className="quick-links">{canManageTasks && <button className="secondary" onClick={() => onOpen("intake")}>{t("AI intake")}</button>}<button className="secondary" onClick={() => onOpen("patients")}>{t("Find a patient")}</button><button className="secondary" onClick={() => onOpen("follow-up")}>{t("Follow-up")}</button></div>
    </>}
    {reception && <BedScenario />}
    {doctor && <><p className="help">{t("These counts follow your current assignment's department; they do not indicate personal patient assignment.")}</p>{critical ? <p role="alert" className="error">{t("Critical results waiting for acknowledgement")}: <strong>{critical}</strong></p> : null}<div className="stat-grid"><Stat title="Handed-off visits" value={data?.visits ? counts.get("handed_off") ?? 0 : null} /><Stat title="Checked in at the desk" value={data?.visits ? waiting : null} tone={waiting ? "warn" : ""} /></div><div className="quick-links"><button className="secondary" onClick={() => onOpen("doctor")}>{t("Open doctor view")}</button></div></>}
    {stores && <div className="stat-grid"><Stat title="Catalogue items" value={data?.items ?? null} /></div>}
    {role === "scheduling_admin" && <AdminDashboard date={data?.today ?? ""} onExpired={onExpired} onOpen={onOpen} />}
    {stores && <div className="quick-links"><button className="secondary" onClick={() => onOpen("inventory")}>{t("Open inventory")}</button></div>}
  </section>;
}
