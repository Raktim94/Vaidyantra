"use client";

import { useEffect, useState } from "react";
import { ArrivalHistory } from "./arrival-history";
import { useT } from "../i18n";
import { CountUp } from "../ui";
import { departmentKindNames } from "./setup-wizard";

type Row = { id: number | null; name: string; kind?: string; booked: number; checkedIn: number; waiting: number; handedOff: number; noShow: number; avgWaitMinutes: number | null; waitSamples: number };
type Report = { date: string; departments: Row[]; totals: Row };

const minutes = (value: number | null) => (value === null ? "–" : value < 1 ? "<1" : String(Math.round(value)));

// Read-only department figures for one facility day, aggregated on the server for facility administrators.
export function DepartmentDashboard({ onExpired }: { onExpired: () => void }) {
  const { t } = useT();
  const [date, setDate] = useState("");
  const [department, setDepartment] = useState("");
  const [report, setReport] = useState<Report | null>(null);
  const [options, setOptions] = useState<Row[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    setLoading(true); setError("");
    const query = new URLSearchParams();
    if (date) query.set("date", date);
    if (department) query.set("department", department);
    fetch(`/api/operations/departments?${query}`, { cache: "no-store", signal: controller.signal })
      .then(async (response) => {
        if (response.status === 401) { onExpired(); return; }
        if (!response.ok) throw new Error(t("The department figures could not be loaded. Try Refresh."));
        const value = (await response.json()) as Report;
        setReport(value);
        if (!date) setDate(value.date);
        if (!department) setOptions(value.departments);
      })
      .catch((failure) => { if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : t("The department figures could not be loaded. Try Refresh.")); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [date, department, revision]);

  const totals = report?.totals;
  const empty = report !== null && totals?.booked === 0;
  return <section aria-labelledby="dept-dashboard-heading">
    <div className="overview-head"><div><h2 id="dept-dashboard-heading">{t("Department figures")}</h2><p className="help">{t("Visits booked for the day, by department. Cancelled visits are not counted.")}</p></div></div>
    <div className="dept-controls">
      <label>{t("Date")}<input type="date" value={date} onChange={(event) => setDate(event.target.value)} /></label>
      <label>{t("Department")}<select value={department} onChange={(event) => setDepartment(event.target.value)}>
        <option value="">{t("All departments")}</option>
        {options.filter((row) => row.id !== null).map((row) => <option key={row.id} value={row.id!}>{row.name}</option>)}
        <option value="none">{t("No department")}</option>
      </select></label>
      <button type="button" className="secondary" onClick={() => setRevision((value) => value + 1)} disabled={loading}>{t("Refresh")}</button>
    </div>
    {error && <p role="alert" className="error">{error}</p>}
    {loading && !report && <p role="status">{t("Loading department figures…")}</p>}
    {totals && <div aria-busy={loading}>
      <div className="stat-grid dept-stats">
        <Stat title="Booked" value={totals.booked} />
        <Stat title="Checked in" value={totals.checkedIn} note="Arrived, waiting or seen" />
        <Stat title="Waiting now" value={totals.waiting} tone={totals.waiting ? "warn" : ""} />
        <Stat title="Handed off" value={totals.handedOff} />
        <Stat title="No-show" value={totals.noShow} tone={totals.noShow ? "danger" : ""} />
        <Stat title="Average wait" value={totals.avgWaitMinutes === null ? "–" : `${minutes(totals.avgWaitMinutes)} min`} note={totals.waitSamples ? `${totals.waitSamples} handed-off visit${totals.waitSamples === 1 ? "" : "s"}` : "No handed-off visits yet"} />
      </div>
      {empty ? <p className="empty-state">{t("No visits are booked for this day.")}</p> : <ul className="dept-grid">
        {report!.departments.map((row) => <li key={row.id ?? "none"} className="dept-card">
          <div className="dept-title"><h3>{row.name}</h3>{row.kind && (departmentKindNames[row.kind] ?? "Other").toLowerCase() !== row.name.toLowerCase() && <span className="dept-kind">{t(departmentKindNames[row.kind] ?? "Other")}</span>}</div>
          {row.booked === 0 ? <p className="help">{t("Nothing booked.")}</p> : <>
            <Bar row={row} />
            <dl className="dept-figures">
              <div><dt>{t("Booked")}</dt><dd>{row.booked}</dd></div>
              <div><dt>{t("Checked in")}</dt><dd>{row.checkedIn}</dd></div>
              <div><dt>{t("Waiting now")}</dt><dd>{row.waiting}</dd></div>
              <div><dt>{t("Handed off")}</dt><dd>{row.handedOff}</dd></div>
              <div><dt>{t("No-show")}</dt><dd>{row.noShow}</dd></div>
              <div><dt>{t("Average wait")}</dt><dd>{row.avgWaitMinutes === null ? "–" : `${minutes(row.avgWaitMinutes)} min`}</dd></div>
            </dl>
          </>}
        </li>)}
      </ul>}
    </div>}
    <ArrivalHistory onExpired={onExpired} />
  </section>;
}

function Stat({ title, value, tone = "", note }: { title: string; value: number | string; tone?: string; note?: string }) {
  const { t } = useT();
  return <div className={`stat-card ${tone}`}><span className="stat-title">{t(title)}</span><strong>{typeof value === "number" ? <CountUp value={value} /> : value}</strong>{note && <span className="stat-note">{t(note)}</span>}</div>;
}

// Stacked share of the day's visits. The numbers beside it carry the meaning; colour only repeats it.
function Bar({ row }: { row: Row }) {
  const notYet = Math.max(0, row.booked - row.checkedIn - row.noShow);
  const parts = [["handed_off", row.handedOff], ["checked_in", row.waiting], ["scheduled", notYet], ["no_show", row.noShow]] as const;
  return <div className="dept-bar" aria-hidden="true">{parts.filter(([, n]) => n > 0).map(([status, n]) => <span key={status} className={`seg seg-${status}`} style={{ flexGrow: n }} />)}</div>;
}
