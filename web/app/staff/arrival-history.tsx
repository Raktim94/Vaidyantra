"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { services, type Service } from "../front-desk/model";

type Report = { start: string; endExclusive: string; timeZone: string; days: { date: string; service: Service; count: number }[] };

export function ArrivalHistory({ onExpired }: { onExpired: () => void }) {
  const { t } = useT();
  const [report, setReport] = useState<Report | null>(null);
  const [error, setError] = useState(false);
  const [revision, setRevision] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    setError(false);
    fetch("/api/operations/recorded-arrivals", { cache: "no-store", signal: controller.signal })
      .then(async response => {
        if (response.status === 401) { onExpired(); return; }
        if (!response.ok) throw new Error("unavailable");
        setReport(await response.json() as Report);
      })
      .catch(() => { if (!controller.signal.aborted) setError(true); });
    return () => controller.abort();
  }, [revision]);
  return <section className="overview-panel" aria-labelledby="arrival-history-heading">
    <h3 id="arrival-history-heading">{t("Recorded arrivals")}</h3>
    <p className="help">{t("First recorded check-ins by event date and service, not bookings or admissions. This is not a forecast; missing dates do not prove zero arrivals or complete coverage.")}</p>
    {error ? <><p role="alert" className="error">{t("Arrival history is unavailable.")}</p><button type="button" className="secondary" onClick={() => setRevision(value => value + 1)}>{t("Retry")}</button></> : !report ? <p role="status">{t("Loading arrival history…")}</p> : <>
      <p className="help">{t("Completed facility dates from")} {report.start} {t("up to but excluding")} {report.endExclusive} · {report.timeZone}</p>
      {report.days.length === 0 ? <p>{t("No check-in events were recorded in this period. There is insufficient data for a forecast.")}</p> :
        <ul>{report.days.map(row => <li key={`${row.date}-${row.service}`}>{row.date} · {t(services[row.service] ?? row.service)} · {row.count}</li>)}</ul>}
    </>}
  </section>;
}
