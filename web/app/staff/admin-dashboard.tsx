"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { useSite } from "../site";

type Absence = { id: number; provider: string; date: string; reason: string; status: "active" | "withdrawn" | "returned" };
type Review = { id: number; alias: string; reason: string; status: string; overdue?: boolean | null };

const reasonLabel: Record<string, string> = { sick: "Sick", leave: "Leave", training: "Training", other: "Other" };

// Read-only summary for scheduling administrators. It uses only the endpoints this
// role may read; changes still happen on the Policy and absences tab.
export function AdminDashboard({ date, onExpired, onOpen }: { date: string; onExpired: () => void; onOpen: (tab: string) => void }) {
  const { demo } = useSite();
  const { t } = useT();
  const [absences, setAbsences] = useState<Absence[] | null>(null);
  const [reviews, setReviews] = useState<Review[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function load() {
    if (!date) return;
    setBusy(true); setError("");
    try {
      const [absenceResponse, reviewResponse] = await Promise.all([
        fetch(`/api/provider-absences?date=${encodeURIComponent(date)}`, { cache: "no-store" }),
        fetch("/api/cancellation-reviews", { cache: "no-store" }),
      ]);
      if (absenceResponse.status === 401 || reviewResponse.status === 401) { onExpired(); return; }
      setAbsences(absenceResponse.ok ? ((await absenceResponse.json()) as Absence[]) : null);
      setReviews(reviewResponse.ok ? ((await reviewResponse.json()) as Review[]) : null);
      if (!absenceResponse.ok || !reviewResponse.ok) setError(t("Some summary figures could not be loaded."));
    } catch { setError(t("Some summary figures could not be loaded.")); }
    finally { setBusy(false); }
  }
  useEffect(() => { void load(); }, [date]);

  const activeAbsences = absences?.filter((item) => item.status === "active") ?? [];
  const openReviews = reviews?.filter((item) => item.status === "open") ?? [];
  const overdue = openReviews.filter((item) => item.overdue);

  return <section aria-labelledby="admin-dashboard-heading" className="admin-dashboard">
    <div className="overview-head"><div><h2 id="admin-dashboard-heading">{t("Scheduling overview")}</h2><p>{date ? `${t("Facility date")} ${date}` : (demo ? t("Synthetic single facility") : "")}</p></div>
      <button className="secondary" disabled={busy} onClick={() => void load()}>{busy ? t("Refreshing…") : t("Refresh figures")}</button></div>
    {error && <p role="alert" className="error">{error}</p>}
    <div className="stat-grid">
      <div className="stat-card"><span className="stat-title">{t("Clinician absences today")}</span><strong>{absences ? activeAbsences.length : "–"}</strong><span className="stat-note">{t("Active declarations")}</span></div>
      <div className="stat-card"><span className="stat-title">{t("Open cancellation reviews")}</span><strong>{reviews ? openReviews.length : "–"}</strong></div>
      <div className={`stat-card${overdue.length ? " danger" : ""}`}><span className="stat-title">{t("Overdue reviews")}</span><strong>{reviews ? overdue.length : "–"}</strong>{overdue.length > 0 && <span className="stat-note">{t("Needs a response")}</span>}</div>
    </div>
    <div className="overview-grid">
      <div className="overview-panel"><h3>{t("Clinician absences today")}</h3>
        {!absences ? <p className="help">{!busy && t("Absences could not be loaded.")}</p> : activeAbsences.length === 0 ? <p className="help">{t("No clinician absences are declared for this date.")}</p> :
          <ul className="attention">{activeAbsences.map((item) => <li key={item.id}><strong>{item.provider}</strong> <span className="cell-meta">{t(reasonLabel[item.reason] ?? item.reason)}</span></li>)}</ul>}
      </div>
      <div className="overview-panel"><h3>{t("Needs attention")}</h3>
        {!reviews ? <p className="help">{!busy && t("Cancellation reviews could not be loaded.")}</p> : overdue.length === 0 ? <p className="help">{t("Nothing is overdue.")}</p> :
          <ul className="attention">{overdue.slice(0, 5).map((item) => <li key={item.id}><span className="status status-late">{t("Review")}</span> {item.alias} · {item.reason}</li>)}</ul>}
      </div>
    </div>
    <div className="quick-links"><button className="secondary" onClick={() => onOpen("policy")}>{t("Manage policy and absences")}</button></div>
  </section>;
}
