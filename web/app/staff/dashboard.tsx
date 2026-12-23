"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { CountUp, Skeleton } from "../ui";
import { roleNames } from "./team";
import { services, type Service } from "../front-desk/model";

type Day = { date: string; booked: number; handedOff: number; cancelled: number; noShow: number };
type Summary = {
  today: string; days: Day[]; services: { key: string; count: number }[];
  activity: { at: string; status: string; alias: string; fullName?: string; service: string }[];
  patients: number; upcoming: number; avgWaitMinutes: number | null; waitSamples: number; handedOff14d: number;
  teamByRole?: { key: string; count: number }[]; departments?: number;
};

const H = 150, PAD = 22;

function Trend({ days, today }: { days: Day[]; today: string }) {
  const { t } = useT();
  const max = Math.max(4, ...days.map((d) => d.booked + d.cancelled + d.noShow));
  const bar = 100 / days.length;
  const y = (n: number) => (n / max) * (H - PAD);
  const summary = days.map((d) => `${d.date}: ${d.booked} ${t("booked")}, ${d.handedOff} ${t("handed off")}, ${d.cancelled + d.noShow} ${t("cancelled or missed")}`).join("; ");
  return <div>
    <svg className="trend-chart" viewBox={`0 0 100 ${H}`} preserveAspectRatio="none" role="img" aria-label={`${t("Appointments per day, last 14 days and next 7")}. ${summary}`}>
      {days.map((d, i) => {
        const x = i * bar + bar * 0.18, w = bar * 0.64;
        const done = y(d.handedOff), open = y(d.booked - d.handedOff), lost = y(d.cancelled + d.noShow);
        const future = d.date > today;
        return <g key={d.date} opacity={future ? 0.55 : 1}>
          <rect x={x} y={H - PAD - done} width={w} height={done} className="trend-done" />
          <rect x={x} y={H - PAD - done - open} width={w} height={open} className="trend-open" />
          <rect x={x} y={H - PAD - done - open - lost} width={w} height={lost} className="trend-lost" />
          {d.date === today && <rect x={i * bar} y={0} width={bar} height={H - PAD} className="trend-today" />}
        </g>;
      })}
      <line x1="0" x2="100" y1={H - PAD} y2={H - PAD} className="trend-axis" />
    </svg>
    <div className="trend-labels" aria-hidden="true"><span>{days[0]?.date.slice(5)}</span><span>{t("Today")} {today.slice(5)}</span><span>{days[days.length - 1]?.date.slice(5)}</span></div>
    <ul className="legend"><li><span className="dot trend-done-dot" />{t("Handed off")}</li><li><span className="dot trend-open-dot" />{t("Booked / in progress")}</li><li><span className="dot trend-lost-dot" />{t("Cancelled or missed")}</li></ul>
  </div>;
}

const policyKey = "vaidyantra.onboarding.policy.v1";

// First-run checklist for the administrator. Steps tick themselves from real data;
// it disappears once everything is done, or when dismissed.
function GettingStarted({ data, onOpen }: { data: Summary; onOpen: (tab: string) => void }) {
  const { t } = useT();
  const [policy, setPolicy] = useState(true);
  const [hidden, setHidden] = useState(true);
  useEffect(() => { try { setPolicy(localStorage.getItem(policyKey) === "1"); setHidden(localStorage.getItem(policyKey + ".hide") === "1"); } catch { setHidden(false); setPolicy(false); } }, []);
  const team = (data.teamByRole ?? []).reduce((n, r) => n + r.count, 0) > 1;
  const steps = [
    { done: team, title: "Add your team", text: "Create an account for each colleague with the role that matches their job.", tab: "team", cta: "Open Team" },
    { done: (data.departments ?? 1) > 0, title: "Set up your departments", text: "List the departments you run, then place each team member in one.", tab: "organization", cta: "Open Organization" },
    { done: policy, title: "Check opening hours and services", text: "Reception starts with 08:00–18:00 in 30-minute slots. Review it, change it if needed.", tab: "policy", cta: "Open Policy", mark: true },
    { done: data.patients > 0, title: "Register your first patient", text: "The system numbers charts for you. Add a name and optional birth date.", tab: "patients", cta: "Open Patients" },
    { done: data.services.length > 0 || data.days.some((d) => d.booked > 0), title: "Book the first appointment", text: "Use the front desk to pick a patient and an open time.", href: "/", cta: "Open front desk" },
  ];
  const finished = steps.every((s) => s.done);
  if (hidden || finished) return null;
  const done = steps.filter((s) => s.done).length;
  return <section className="overview-panel getting-started" aria-labelledby="getting-started-heading">
    <div className="overview-visit-head"><h3 id="getting-started-heading">{t("Get started")} · {done}/{steps.length}</h3>
      <button type="button" className="secondary" onClick={() => { try { localStorage.setItem(policyKey + ".hide", "1"); } catch { /* hidden for this visit */ } setHidden(true); }}>{t("Hide")}</button></div>
    <ol className="steps">{steps.map((step) => <li key={step.title} className={step.done ? "done" : ""}>
      <span className="step-mark" aria-hidden="true">{step.done ? "✓" : ""}</span>
      <div><strong>{t(step.title)}</strong><p className="help">{t(step.text)}</p></div>
      {!step.done && <div className="row-actions">{step.href ? <a className="button-link" href={step.href}>{t(step.cta)}</a> : <button type="button" className="secondary" onClick={() => { if (step.mark) { try { localStorage.setItem(policyKey, "1"); } catch { /* ignore */ } setPolicy(true); } onOpen(step.tab!); }}>{t(step.cta)}</button>}</div>}
    </li>)}</ol>
  </section>;
}

// Fetches its own summary so it can sit at the very top of the Overview; it renders only
// for administrators (the team breakdown is theirs alone) and only until setup is done.
export function OnboardingCard({ onOpen }: { onOpen: (tab: string) => void }) {
  const [data, setData] = useState<Summary | null>(null);
  useEffect(() => {
    let live = true;
    void fetch("/api/dashboard", { cache: "no-store" }).then((r) => (r.ok ? r.json() : null)).then((v) => { if (live && v) setData(v); }).catch(() => undefined);
    return () => { live = false; };
  }, []);
  return data?.teamByRole ? <GettingStarted data={data} onOpen={onOpen} /> : null;
}

export function Dashboard({ onExpired, onOpen }: { onExpired: () => void; onOpen: (tab: string) => void }) {
  const { t } = useT();
  const [data, setData] = useState<Summary | null>(null);
  const [error, setError] = useState(false);
  useEffect(() => {
    let live = true;
    void fetch("/api/dashboard", { cache: "no-store" }).then(async (r) => {
      if (r.status === 401) { onExpired(); return; }
      if (!r.ok) throw new Error();
      const v: Summary = await r.json();
      if (live) setData(v);
    }).catch(() => { if (live) setError(true); });
    return () => { live = false; };
  }, []);
  if (error) return <p role="alert" className="error">{t("The dashboard could not be loaded.")}</p>;
  if (!data) return <Skeleton rows={4} label={t("Loading dashboard…")} />;
  const empty = data.days.every((d) => d.booked + d.cancelled + d.noShow === 0);
  const topService = Math.max(1, ...data.services.map((s) => s.count));
  const wait = data.avgWaitMinutes === null ? "–" : `${Math.round(data.avgWaitMinutes)} ${t("min")}`;
  return <div className="dashboard">
    <div className="stat-grid">
      <div className="stat-card"><span className="stat-title">{t("Patients on record")}</span><strong><CountUp value={data.patients} /></strong></div>
      <div className="stat-card"><span className="stat-title">{t("Booked, next 7 days")}</span><strong><CountUp value={data.upcoming} /></strong></div>
      <div className="stat-card"><span className="stat-title">{t("Handed off, 14 days")}</span><strong><CountUp value={data.handedOff14d} /></strong></div>
      <div className="stat-card"><span className="stat-title">{t("Typical desk-to-doctor wait")}</span><strong>{wait}</strong><span className="stat-note">{data.waitSamples ? `${t("from")} ${data.waitSamples} ${t("visits, 14 days")}` : t("No completed visits yet")}</span></div>
    </div>
    <div className="overview-grid">
      <div className="overview-panel"><h3>{t("Appointments per day")}</h3>{empty && <p className="help">{t("No appointments yet. The chart fills in as you book.")}</p>}<Trend days={data.days} today={data.today} /></div>
      <div className="overview-panel"><h3>{t("Services, last 30 days")}</h3>
        {data.services.length === 0 ? <p className="help">{t("No appointments yet. Book an appointment to see services here.")}</p> : <ul className="service-bars">{data.services.map((s) => <li key={s.key}><span>{t(services[s.key as Service] ?? s.key)}</span><span className="service-track"><span className="service-fill" style={{ width: `${(s.count / topService) * 100}%` }} /></span><strong>{s.count}</strong></li>)}</ul>}
        {data.teamByRole && data.teamByRole.length > 0 && <><h3>{t("Team")}</h3><ul className="plain-list">{data.teamByRole.map((r) => <li key={r.key}>{t(roleNames[r.key] ?? r.key)} <strong>{r.count}</strong></li>)}</ul></>}
      </div>
    </div>
    <div className="overview-panel"><h3>{t("Recent activity")}</h3>
      {data.activity.length === 0 ? <p className="help">{t("Nothing has happened yet. Book an appointment to see it here.")}</p> : <ul className="activity">{data.activity.slice(0, 8).map((a, i) => <li key={i}><span className={`status status-${a.status}`}>{t(a.status.replaceAll("_", " "))}</span> <strong>{a.fullName || a.alias}</strong> <span className="cell-meta">{t(services[a.service as Service] ?? a.service)} · {new Date(a.at).toLocaleString()}</span></li>)}</ul>}
    </div>
  </div>;
}
