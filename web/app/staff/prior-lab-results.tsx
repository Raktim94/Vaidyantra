"use client";

import { useState } from "react";
import { useT } from "../i18n";
import { facilityClock } from "../front-desk/model";

type PriorResult = { id: number; appointmentId: number; startsAt: string; testCode: string; testName: string; result: string; resultedAt: string; sourceChart: string };

export function PriorLabResults({ appointmentId, timeZone, onExpired }: { appointmentId: number; timeZone: string; onExpired: () => void }) {
  const { t } = useT();
  const clock = facilityClock(timeZone);
  const [open, setOpen] = useState(false);
  const [results, setResults] = useState<PriorResult[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [offset, setOffset] = useState(0);
  async function load(page = offset) {
    setBusy(true); setError("");
    try {
      const response = await fetch(`/api/appointments/${appointmentId}/prior-lab-results${page ? `?offset=${page}` : ""}`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      setResults(await response.json()); setOffset(page);
    } catch { setError(t("Previous lab results could not be loaded. Try again.")); }
    finally { setBusy(false); }
  }
  function toggle() {
    if (!open) { setOpen(true); void load(); } else setOpen(false);
  }
  return <section aria-label={t("Previous lab results")}>
    <button type="button" className="secondary" aria-expanded={open} onClick={toggle}>{t(open ? "Hide previous lab results" : "View previous lab results")}</button>
    {open && <div>
      <p className="help">{t("Only completed results from earlier visits in your department are shown.")}</p>
      <p className="help">Reviewed temporary charts are included. Each entry shows its original chart.</p>
      {busy && <p role="status">{t("Loading previous lab results…")}</p>}
      {error && <p role="alert" className="error">{error} <button type="button" onClick={() => void load()}>{t("Try again")}</button></p>}
      {!busy && !error && results && (results.length === 0 ? <p className="empty-state">{t("No earlier completed lab results in your department.")}</p> : <ul>{results.map((result) => <li key={result.id}>
        <strong>{t("Visit")} {result.appointmentId}</strong> · {clock.event(new Date(result.startsAt))} · {t(result.testName)}
        <p className="help">Original chart: {result.sourceChart}</p>
        <p className="lab-result">{result.result}</p>
        <p className="help">{t("Resulted")} {clock.event(new Date(result.resultedAt))}</p>
      </li>)}</ul>)}
      {!busy && !error && results && <div>
        <p className="help">{t("Results can change between pages. Reopen this view to refresh.")}</p>
        <button type="button" className="secondary" disabled={offset === 0} onClick={() => void load(Math.max(0, offset - 50))}>{t("Previous page")}</button>
        <span> {t("Page")} {Math.floor(offset / 50) + 1} </span>
        <button type="button" className="secondary" disabled={results.length < 50 || offset >= 100000} onClick={() => void load(offset + 50)}>{t("Next page")}</button>
      </div>}
    </div>}
  </section>;
}
