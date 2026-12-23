"use client";

import { useCallback, useEffect, useState, useRef } from "react";
import { useT } from "../i18n";
import { useLiveReload } from "./tabs";

type Task = { id: number; bedLabel: string; wardName: string };

export function CleaningWorklist({ csrf, onExpired }: { csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const [tasks, setTasks] = useState<Task[] | null>(null);
  const [error, setError] = useState("");
  const load = useCallback(async () => {
    const response = await fetch("/api/cleaning", { cache: "no-store" });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError(t("Cleaning tasks could not be loaded.")); return; }
    setTasks(await response.json());
  }, [onExpired, t]);
  useEffect(() => { void load(); }, [load]);
  useLiveReload(load, true);
  const inFlight = useRef(false);
  async function complete(id: number) {
    if (inFlight.current) return;
    inFlight.current = true;
    try { await finish(id); } finally { inFlight.current = false; }
  }
  async function finish(id: number) {
    setError("");
    const response = await fetch(`/api/cleaning/${id}/complete`, { method: "POST", headers: { "X-CSRF-Token": csrf } });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError((await response.json().catch(() => ({}))).error ?? t("That did not work.")); }
    await load();
  }
  return <section aria-labelledby="cleaning-heading"><h2 id="cleaning-heading">{t("Cleaning tasks")}</h2>
    <p className="help">{t("Tasks are limited to your selected inpatient department. Complete a task only when cleaning is finished.")}</p>
    {error && <p role="alert" className="error">{error}</p>}
    {tasks === null ? <p role="status">{t("Loading")}…</p> : tasks.length === 0 ? <p>{t("No open cleaning tasks in this department.")}</p> : <ul className="request-list">{tasks.map(task => <li key={task.id}>{task.wardName} · {task.bedLabel} <button onClick={() => void complete(task.id)}>{t("Cleaning done")}</button></li>)}</ul>}
  </section>;
}
