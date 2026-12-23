"use client";
import { useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useLiveReload } from "./tabs";
import { useSite } from "../site";

type Case = { id: number; subject: string; arrivalNote: string; triageLevel: number; state: string; destination: string; nextReassessmentAt: string; revision: number; overdue: boolean };
type EmergencyProps = { role: string; instance: string; csrf: string; onExpired: () => void };

export function Emergency(props: EmergencyProps) {
  return props.role === "facility_admin" ? <ReassessmentIntervals {...props} /> : <EmergencyBoard {...props} />;
}

function ReassessmentIntervals({ instance, csrf, onExpired }: EmergencyProps) {
  const { t } = useT();
  const [minutes, setMinutes] = useState<number[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);

  useEffect(() => {
    async function load() {
      const response = await fetch("/api/emergency/intervals", { cache: "no-store" });
      if (response.status === 401) return onExpired();
      if (!response.ok) throw new Error();
      setMinutes((await response.json()).minutes);
    }
    void load().catch(() => setError(t("Could not load reassessment intervals.")));
  }, []); // eslint-disable-line react-hooks/exhaustive-deps

  async function save(event: FormEvent) {
    event.preventDefault();
    setBusy(true);
    setError("");
    setSaved(false);
    try {
      const response = await fetch("/api/emergency/intervals", {
        method: "PUT",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance },
        body: JSON.stringify({ minutes }),
      });
      if (response.status === 401) return onExpired();
      if (!response.ok) {
        setError((await response.json()).error ?? t("Could not save reassessment intervals."));
        return;
      }
      setSaved(true);
    } catch {
      setError(t("Could not save reassessment intervals."));
    } finally {
      setBusy(false);
    }
  }

  return <WorklistSection>
    <h2>{t("Reassessment intervals")}</h2>
    <p>{t("These times are facility settings and have not been clinically validated.")}</p>
    <p>{t("Enter 1 to 480 minutes per level. Each time must be at least as long as the previous one.")}</p>
    {minutes.length === 5 && <form onSubmit={save}>
      {minutes.map((value, index) => <label key={index}>{t("Level")} {index + 1} ({t("minutes")})
        <input type="number" required min={1} max={480} disabled={busy} value={value || ""} onChange={event => {
          setSaved(false);
          setMinutes(minutes.map((current, i) => i === index ? Number(event.target.value) : current));
        }} />
      </label>)}
      <button disabled={busy}>{t("Save")}</button>
    </form>}
    <Feedback error={error} message={saved ? t("Reassessment intervals saved.") : ""} />
  </WorklistSection>;
}

function EmergencyBoard({ role, instance, csrf, onExpired }: EmergencyProps) {
  const { demo } = useSite();
  const { t } = useT();
  const [message, setMessage] = useState("");
  const [items, setItems] = useState<Case[] | null>(null); const [subject, setSubject] = useState(""); const [note, setNote] = useState(""); const [level, setLevel] = useState(3);
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false); const [selected, setSelected] = useState<number | null>(null); const [seen, setSeen] = useState(0); const [action, setAction] = useState("reassess"); const [newLevel, setNewLevel] = useState(3); const [destination, setDestination] = useState("");
  const key = useRef<string | null>(null);
  async function load() { const r = await fetch("/api/emergency", { cache: "no-store" }); if (r.status === 401) { onExpired(); return; } if (!r.ok) throw new Error(t("Could not load emergency cases.")); setItems(await r.json()); }
  useEffect(() => { void load().catch(() => setError(t("Could not load emergency cases."))); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useLiveReload(load, true);
  async function send(path: string, body: object, creating = false) {
    setBusy(true); setError(""); setMessage(""); if (creating && !key.current) key.current = crypto.randomUUID();
    try { const r = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, ...(creating ? { "Idempotency-Key": key.current! } : {}) }, body: JSON.stringify(body) });
      if (r.status === 401) { onExpired(); return; } if (!r.ok) { if (creating && r.status < 500) key.current = null; throw new Error((await r.json().catch(() => null))?.error ?? t("Could not save the case.")); }
      if (creating) { key.current = null; setSubject(""); setNote(""); } setSelected(null); await load(); setMessage(t("Case saved."));
    } catch (e) { setError(e instanceof Error ? e.message : t("Could not save the case.")); void load().catch(() => undefined); } finally { setBusy(false); }
  }
  function open(item: Case) { setSelected(item.id); setSeen(item.revision); setAction(item.state === "waiting" ? "start" : item.state === "referral_pending" ? "accepted_by_receiver" : "reassess"); setNewLevel(item.triageLevel); }
  function create(e: FormEvent) { e.preventDefault(); void send("/api/emergency", { subject, arrivalNote: note, triageLevel: level }, true); }
  return <WorklistSection><h2>{t("Emergency")}</h2><form onSubmit={create}>
    <label>{t(demo ? "Synthetic chart or alias" : "Patient chart code or name")} <input required maxLength={100} value={subject} onChange={e => setSubject(e.target.value)} /></label>
    <label>{t("Arrival note")} <input maxLength={200} value={note} onChange={e => setNote(e.target.value)} /></label>
    <label>{t("Triage level")} <select value={level} onChange={e => setLevel(Number(e.target.value))}>{[1,2,3,4,5].map(n => <option key={n}>{n}</option>)}</select></label>
    <button disabled={busy}>{t("Register arrival")}</button></form>
    <Feedback error={error} message={message} />{items?.length === 0 && <EmptyState>{t("Register an arrival to open a case.")}</EmptyState>}
    <ul>{items?.map(item => { const minutes = Math.ceil((new Date(item.nextReassessmentAt).getTime() - Date.now()) / 60000); return <li key={item.id}>
      <p>{item.subject} · {t("Triage level")} {item.triageLevel} · {t(item.state.replaceAll("_", " "))} · {item.overdue ? <strong>{t("Overdue")}</strong> : `${Math.max(0, minutes)} ${t(minutes === 1 ? "minute to reassessment" : "minutes to reassessment")}`}</p>
      {item.arrivalNote && <p>{item.arrivalNote}</p>}{item.destination && <p>{t("Destination")}: {item.destination}</p>}
      {role !== "receptionist" && selected !== item.id && <button disabled={busy} onClick={() => { open(item); }}>{t("Manage case")}</button>}
      {selected === item.id && <form onSubmit={e => { e.preventDefault(); void send(`/api/emergency/${item.id}/actions`, { action, expectedRevision: seen, triageLevel: newLevel, destination }); }}>
        <label>{t("Action")} <select value={action} onChange={e => setAction(e.target.value)}>{item.state === "waiting" ? <option value="start">{t("Start assessment")}</option> : item.state === "referral_pending" ? <option value="accepted_by_receiver">{t("Record receiver acceptance")}</option> : <><option value="reassess">{t("Reassess")}</option>{item.state === "in_assessment" && <option value="due">{t("Mark reassessment due")}</option>}{role === "doctor" && <><option value="refer">{t("Refer")}</option><option value="admit">{t("Admit to ward")}</option><option value="discharge">{t("Discharge")}</option></>}</>}</select></label>
        {action === "reassess" && <label>{t("New triage level")} <select value={newLevel} onChange={e => setNewLevel(Number(e.target.value))}>{[1,2,3,4,5].map(n => <option key={n}>{n}</option>)}</select></label>}
        {action === "refer" && <label>{t("Destination")} <input required maxLength={100} value={destination} onChange={e => setDestination(e.target.value)} /></label>}
        {item.revision !== seen && <p role="alert" className="error">{t("A colleague changed this case. Check the details above before saving.")} <button type="button" className="secondary" onClick={() => open(item)}>{t("Use the latest")}</button></p>}
        <button disabled={busy || item.revision !== seen}>{t("Save action")}</button></form>}
    </li>; })}</ul></WorklistSection>;
}
