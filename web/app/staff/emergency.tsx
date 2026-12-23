"use client";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";

type Case = { id: number; subject: string; arrivalNote: string; triageLevel: number; state: string; destination: string; nextReassessmentAt: string; revision: number; overdue: boolean };
export function Emergency({ role, instance, csrf, onExpired }: { role: string; instance: string; csrf: string; onExpired: () => void }) {
  const { t } = useT();
  const [message, setMessage] = useState("");
  const [items, setItems] = useState<Case[] | null>(null); const [subject, setSubject] = useState(""); const [note, setNote] = useState(""); const [level, setLevel] = useState(3);
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false); const [selected, setSelected] = useState<number | null>(null); const [action, setAction] = useState("reassess"); const [newLevel, setNewLevel] = useState(3); const [destination, setDestination] = useState("");
  const key = useRef<string | null>(null);
  async function load() { const r = await fetch("/api/emergency", { cache: "no-store" }); if (r.status === 401) { onExpired(); return; } if (!r.ok) throw new Error(t("Could not load emergency cases.")); setItems(await r.json()); }
  useEffect(() => { void load().catch(() => setError(t("Could not load emergency cases."))); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  async function send(path: string, body: object, creating = false) {
    setBusy(true); setError(""); setMessage(""); if (creating && !key.current) key.current = crypto.randomUUID();
    try { const r = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, ...(creating ? { "Idempotency-Key": key.current! } : {}) }, body: JSON.stringify(body) });
      if (r.status === 401) { onExpired(); return; } if (!r.ok) { if (creating && r.status < 500) key.current = null; throw new Error((await r.json().catch(() => null))?.error ?? t("Could not save the case.")); }
      if (creating) { key.current = null; setSubject(""); setNote(""); } setSelected(null); await load(); setMessage(t("Case saved."));
    } catch (e) { setError(e instanceof Error ? e.message : t("Could not save the case.")); } finally { setBusy(false); }
  }
  function create(e: FormEvent) { e.preventDefault(); void send("/api/emergency", { subject, arrivalNote: note, triageLevel: level }, true); }
  return <WorklistSection><h2>{t("Emergency")}</h2><form onSubmit={create}>
    <label>{t("Synthetic chart or alias")} <input required maxLength={100} value={subject} onChange={e => setSubject(e.target.value)} /></label>
    <label>{t("Arrival note")} <input maxLength={200} value={note} onChange={e => setNote(e.target.value)} /></label>
    <label>{t("Triage level")} <select value={level} onChange={e => setLevel(Number(e.target.value))}>{[1,2,3,4,5].map(n => <option key={n}>{n}</option>)}</select></label>
    <button disabled={busy}>{t("Register arrival")}</button></form>
    <Feedback error={error} message={message} />{items?.length === 0 && <EmptyState>{t("Register an arrival to open a case.")}</EmptyState>}
    <ul>{items?.map(item => { const minutes = Math.ceil((new Date(item.nextReassessmentAt).getTime() - Date.now()) / 60000); return <li key={item.id}>
      <p>{item.subject} · {t("Triage level")} {item.triageLevel} · {t(item.state.replaceAll("_", " "))} · {item.overdue ? <strong>{t("Overdue")}</strong> : `${Math.max(0, minutes)} ${t("minutes to reassessment")}`}</p>
      {item.arrivalNote && <p>{item.arrivalNote}</p>}{item.destination && <p>{t("Destination")}: {item.destination}</p>}
      {role !== "receptionist" && selected !== item.id && <button disabled={busy} onClick={() => { setSelected(item.id); setAction(item.state === "waiting" ? "start" : item.state === "referral_pending" ? "accepted_by_receiver" : "reassess"); setNewLevel(item.triageLevel); }}>{t("Manage case")}</button>}
      {selected === item.id && <form onSubmit={e => { e.preventDefault(); void send(`/api/emergency/${item.id}/actions`, { action, expectedRevision: item.revision, triageLevel: newLevel, destination }); }}>
        <label>{t("Action")} <select value={action} onChange={e => setAction(e.target.value)}>{item.state === "waiting" ? <option value="start">{t("Start assessment")}</option> : item.state === "referral_pending" ? <option value="accepted_by_receiver">{t("Record receiver acceptance")}</option> : <><option value="reassess">{t("Reassess")}</option>{item.state === "in_assessment" && <option value="due">{t("Mark reassessment due")}</option>}{role === "doctor" && <><option value="refer">{t("Refer")}</option><option value="admit">{t("Admit to ward")}</option><option value="discharge">{t("Discharge")}</option></>}</>}</select></label>
        {action === "reassess" && <label>{t("New triage level")} <select value={newLevel} onChange={e => setNewLevel(Number(e.target.value))}>{[1,2,3,4,5].map(n => <option key={n}>{n}</option>)}</select></label>}
        {action === "refer" && <label>{t("Destination")} <input required maxLength={100} value={destination} onChange={e => setDestination(e.target.value)} /></label>}
        <button disabled={busy}>{t("Save action")}</button></form>}
    </li>; })}</ul></WorklistSection>;
}
