"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useLiveReload } from "./tabs";

type Request = { id: number; kind: string; subject: string; priority: string; note: string; contaminated: boolean; state: string; revision: number };
const next: Record<string, [string, string]> = {
  ordered: ["prepared", "Mark prepared"], prepared: ["delivered", "Mark delivered"],
  soiled_collected: ["at_laundry", "Send to laundry"], at_laundry: ["clean_returned", "Mark clean returned"],
  requested: ["accepted", "Accept"], accepted: ["picked_up", "Mark picked up"], picked_up: ["delivered", "Mark delivered"],
};
const labels: Record<string, string> = { ordered: "Ordered", prepared: "Prepared", soiled_collected: "Soiled collected", at_laundry: "At laundry", requested: "Requested", accepted: "Accepted", picked_up: "Picked up" };
export function ServiceWorklist({ role, instance, csrf, onExpired }: { role: string; instance: string; csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const [message, setMessage] = useState("");
  const kinds = role === "doctor" ? ["diet"] : role === "housekeeping" ? ["linen"] : ["diet", "linen", "transport"];
  const [kind, setKind] = useState(kinds[0]);
  const [subject, setSubject] = useState(""); const [priority, setPriority] = useState("routine");
  const [note, setNote] = useState(""); const [contaminated, setContaminated] = useState(false);
  const [items, setItems] = useState<Request[] | null>(null); const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  const key = useRef<string | null>(null);
  async function load() {
    const response = await fetch("/api/service-requests", { cache: "no-store" });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) throw new Error(t("Could not load service requests."));
    setItems(await response.json());
  }
  useEffect(() => { void load().catch(() => setError(t("Could not load service requests."))); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useLiveReload(load, true);
  async function send(path: string, body: object, creating = false) {
    setBusy(true); setError(""); setMessage("");
    if (creating && !key.current) key.current = crypto.randomUUID();
    try {
      const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, ...(creating ? { "Idempotency-Key": key.current! } : {}) }, body: JSON.stringify(body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) { if (creating && response.status < 500) key.current = null; throw new Error((await response.json().catch(() => null))?.error ?? t("Could not save the request.")); }
      if (creating) { key.current = null; setSubject(""); setNote(""); setContaminated(false); }
      await load(); setMessage(t("Service request saved."));
    } catch (e) { setError(e instanceof Error ? e.message : t("Could not save the request.")); }
    finally { setBusy(false); }
  }
  function create(e: FormEvent) { e.preventDefault(); void send("/api/service-requests", { kind, subject, priority, note, contaminated: kind === "linen" && contaminated }, true); }
  return <WorklistSection><h2>{t("Service requests")}</h2>
    <form onSubmit={create}>
      <label>{t("Kind")} <select value={kind} onChange={e => setKind(e.target.value)}>{kinds.map(k => <option key={k} value={k}>{t(k === "diet" ? "Diet" : k === "linen" ? "Linen" : "Transport")}</option>)}</select></label>
      <label>{t("Bed, ward or chart code")} <input required maxLength={100} value={subject} onChange={e => setSubject(e.target.value)} /></label>
      <label>{t("Priority")} <select value={priority} onChange={e => setPriority(e.target.value)}><option value="routine">{t("Routine")}</option><option value="urgent">{t("Urgent")}</option></select></label>
      <label>{t("Short note (no clinical details)")} <input maxLength={200} value={note} onChange={e => setNote(e.target.value)} /></label>
      {kind === "linen" && <label className="checkbox-row"><input type="checkbox" checked={contaminated} onChange={e => setContaminated(e.target.checked)} /> {t("Contaminated linen")}</label>}
      <button disabled={busy} type="submit">{t("Create request")}</button>
    </form>
    <Feedback error={error} message={message} />
    {items && items.length === 0 && <EmptyState>{t("No open requests. Create one when something needs to move.")}</EmptyState>}
    {items && Object.keys(labels).filter(state => items.some(item => item.state === state)).map(state => <section key={state}><h3>{t(labels[state])}</h3><ul>{items.filter(item => item.state === state).map(item => <li key={item.id}>
      <p>{item.subject} · {t(item.kind === "diet" ? "Diet" : item.kind === "linen" ? "Linen" : "Transport")} · {item.priority === "urgent" ? <strong>{t("Urgent")}</strong> : t("Routine")}{item.contaminated ? ` · ${t("Contaminated linen")}` : ""}</p>{item.note && <p>{item.note}</p>}
      {next[state] && !(role === "doctor" && item.kind === "diet" && state === "prepared") && <button disabled={busy} onClick={() => void send(`/api/service-requests/${item.id}/actions`, { state: next[state][0], expectedRevision: item.revision })}>{t(next[state][1])}</button>}
    </li>)}</ul></section>)}
  </WorklistSection>;
}
