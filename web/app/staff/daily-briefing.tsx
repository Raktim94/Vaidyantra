"use client";

import { useState } from "react";
import { useT } from "../i18n";

export type BriefingCounts = { total: number; scheduled: number; checkedIn: number; late: number; handedOff: number; cancelled: number; noShow: number; queue: number; overdueTasks: number; overdueReviews: number };
type Item = { key: string; priority: "high" | "medium" | "info"; count: number; tab: string };
type Briefing = { source: "ai" | "rules"; model?: string; items: Item[]; narrative?: string; disclaimer: string };

const lines: Record<string, string> = {
  late: "patients are late for their appointment", overdueReviews: "cancellation reviews are overdue", overdueTasks: "tasks are overdue",
  checkedIn: "patients are waiting at the desk", noShow: "patients did not show up", scheduled: "patients have not arrived yet", clear: "Nothing needs attention right now.",
};

const single: Record<string, string> = {
  late: "patient is late for their appointment", overdueReviews: "cancellation review is overdue", overdueTasks: "task is overdue",
  checkedIn: "patient is waiting at the desk", noShow: "patient did not show up", scheduled: "patient has not arrived yet",
};

// Advisory only. Sends today's counts (no names or IDs); the server ranks them by fixed rules
// and a model may add one sentence. It never changes a record.
export function DailyBriefing({ csrf, counts, onExpired, onOpen }: { csrf: string; counts: BriefingCounts; onExpired: () => void; onOpen: (tab: string) => void }) {
  const { t, locale } = useT();
  const [result, setResult] = useState<Briefing | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function build() {
    if (busy) return;
    setBusy(true); setError("");
    try {
      const response = await fetch("/api/ai/daily-briefing", { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ ...counts, language: locale }) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      setResult(await response.json());
    } catch { setError(t("The briefing could not be made.")); }
    finally { setBusy(false); }
  }

  return <div className="overview-panel briefing" aria-labelledby="briefing-heading">
    <div className="overview-visit-head"><h3 id="briefing-heading">{t("Daily briefing")}</h3>
      <button className="secondary" disabled={busy} onClick={() => void build()}>{busy ? t("Thinking…") : result ? t("Refresh briefing") : t("Make today's briefing")}</button></div>
    {error && <p role="alert" className="error">{error}</p>}
    <div aria-live="polite">{result && <>
      <p><span>{result.source === "ai" ? `AI · ${result.model}` : t("Safety rules only")}</span></p>
      {result.narrative && <p className="briefing-narrative">{result.narrative}</p>}
      <ul className="attention">{result.items.map((item) => <li key={item.key}>
        <span>{t(item.priority === "high" ? "High" : item.priority === "medium" ? "Medium" : "Info")}</span>{" "}
        {item.key === "clear" ? t(lines.clear) : <><strong>{item.count}</strong> {t((item.count === 1 ? single[item.key] : lines[item.key]) ?? item.key)}</>}{" "}
        <button className="secondary" onClick={() => onOpen(item.tab)}>{t("Open")}</button></li>)}</ul>
      <p className="help">{result.disclaimer}</p></>}</div>
  </div>;
}
