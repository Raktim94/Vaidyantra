"use client";

import { useMemo, useState } from "react";
import { useT } from "../i18n";
import { patientLabel, services, type Service } from "../front-desk/model";

type Visit = { id: number; alias: string; fullName?: string; service: Service; status: string; startsAt?: string };

const statusOrder = ["scheduled", "checked_in", "late", "handed_off", "cancelled", "no_show"];
const label = (value: string) => value.replaceAll("_", " ");

// Hourly load for today, stacked by status. Click a status chip to filter the chart,
// click or focus an hour bar to list that hour's visits. Built with plain SVG, no library.
export function TodayCharts({ visits, timeZone }: { visits: Visit[]; timeZone: string }) {
  const { t } = useT();
  const [status, setStatus] = useState<string | null>(null);
  const [hour, setHour] = useState<number | null>(null);
  const hourOf = useMemo(() => {
    const format = new Intl.DateTimeFormat("en-GB", { timeZone, hour: "2-digit", hourCycle: "h23" });
    return (iso?: string) => (iso ? Number(format.format(new Date(iso))) : -1);
  }, [timeZone]);

  const present = statusOrder.filter((s) => visits.some((v) => v.status === s));
  const shown = visits.filter((v) => !status || v.status === status);
  const hours = shown.map((v) => hourOf(v.startsAt)).filter((h) => h >= 0);
  if (visits.length === 0 || hours.length === 0) return null;
  const first = Math.min(...hours), last = Math.max(...hours);
  const range = Array.from({ length: last - first + 1 }, (_, i) => first + i);
  const byHour = new Map<number, Visit[]>();
  shown.forEach((v) => { const h = hourOf(v.startsAt); if (h >= 0) byHour.set(h, [...(byHour.get(h) ?? []), v]); });
  const peak = Math.max(...range.map((h) => byHour.get(h)?.length ?? 0));
  const W = 560, H = 160, pad = 24, step = (W - pad) / range.length, bar = Math.min(40, step - 8), unit = (H - pad - 8) / peak;
  const selected = hour !== null ? byHour.get(hour) ?? [] : [];
  const pick = (h: number) => setHour((current) => (current === h ? null : h));

  return <div className="overview-panel chart-panel"><h3>{t("Appointments by hour")}</h3>
    <div className="chips" role="group" aria-label={t("Filter by status")}>
      <button className="chip secondary" aria-pressed={status === null} onClick={() => { setStatus(null); setHour(null); }}>{t("All")} {visits.length}</button>
      {present.map((s) => <button key={s} className="chip secondary" aria-pressed={status === s} onClick={() => { setStatus(status === s ? null : s); setHour(null); }}>
        <span className={`dot status-${s}`} /> {t(label(s))} {visits.filter((v) => v.status === s).length}</button>)}
    </div>
    <svg viewBox={`0 0 ${W} ${H}`} className="hour-chart" role="group" aria-label={t("Appointments by hour")}>
      {range.map((h, i) => {
        const list = byHour.get(h) ?? [];
        const x = pad + i * step + (step - bar) / 2;
        let y = H - pad;
        return <g key={h} className={`hour-bar${hour === h ? " selected" : ""}`} tabIndex={0} role="button" aria-pressed={hour === h}
          aria-label={`${String(h).padStart(2, "0")}:00, ${list.length} ${t("appointments")}`}
          onClick={() => pick(h)} onKeyDown={(e) => { if (e.key === "Enter" || e.key === " ") { e.preventDefault(); pick(h); } }}>
          <rect x={pad + i * step} y={0} width={step} height={H - pad} fill="transparent" />
          {statusOrder.map((s) => { const n = list.filter((v) => v.status === s).length; if (!n) return null; y -= n * unit;
            return <rect key={s} className={`seg-${s}`} x={x} y={y} width={bar} height={n * unit - 1} rx={2} />; })}
          <text x={x + bar / 2} y={H - 8} textAnchor="middle" className="axis">{String(h).padStart(2, "0")}</text>
          {list.length > 0 && <text x={x + bar / 2} y={H - pad - list.length * unit - 4} textAnchor="middle" className="value">{list.length}</text>}
        </g>;
      })}
    </svg>
    {hour !== null && <div role="status" className="hour-detail"><strong>{String(hour).padStart(2, "0")}:00</strong>
      {selected.length === 0 ? <p className="help">{t("No appointments in this hour.")}</p> : <ul className="overview-visit-list">{selected.map((v) => <li key={v.id}>
        <div><strong>{patientLabel(v)}</strong><span className="cell-meta">{t(services[v.service] ?? v.service)}</span></div>
        <span className={`status status-${v.status}`}>{t(label(v.status))}</span></li>)}</ul>}</div>}
    {hour === null && <p className="help">{t("Select an hour to see its visits.")}</p>}
  </div>;
}
