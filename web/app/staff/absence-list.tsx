"use client";

import { useEffect, useState } from "react";

type Absence = { id: number; provider: string; date: string; reason: string; declaredAt: string; status: "active" | "withdrawn" | "returned"; note: string | null; resolvedAt: string | null };
type Resolution = { id: number; date: string; provider: string; actor: string; instance: string; key: string; kind: "withdrawn" | "returned"; note: string };
const recoveryKey = "vaidyantra.staff.absence-resolution.pending.v1";

export function AbsenceList({ actor, csrf, instance, onExpired }: { actor: string; csrf: string; instance: string; onExpired: () => void }) {
  const [date, setDate] = useState("");
  const [loaded, setLoaded] = useState("");
  const [facilityDate, setFacilityDate] = useState("");
  const [items, setItems] = useState<Absence[]>([]);
  const [notes, setNotes] = useState<Record<number, string>>({});
  const [busy, setBusy] = useState(false);
  const [ready, setReady] = useState(false);
  const [pending, setPending] = useState<Resolution | null>(null);
  const [rejected, setRejected] = useState(false);
  const [error, setError] = useState("");
  const [recoveryError, setRecoveryError] = useState("");
  const [message, setMessage] = useState("");

  useEffect(() => {
    try {
      const raw = sessionStorage.getItem(recoveryKey);
      if (raw) {
        const item = JSON.parse(raw) as Resolution;
        if (!item || typeof item !== "object" || !Number.isSafeInteger(item.id) || item.id < 1 || typeof item.date !== "string" || !/^\d{4}-\d{2}-\d{2}$/.test(item.date) || ![item.provider, item.actor, item.instance, item.key, item.note].every((value) => typeof value === "string" && value.trim().length > 0) || !["withdrawn", "returned"].includes(item.kind)) throw new Error();
        setPending(item);
        setDate(item.date);
      }
      setReady(true);
    } catch { setRecoveryError("Saved absence recovery is unreadable. Keep this tab and contact support."); }
  }, []);

  async function load(day: string) {
    const response = await fetch(`/api/provider-absences?date=${encodeURIComponent(day)}`, { cache: "no-store" });
    if (response.status === 401) { onExpired(); return false; }
    if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "Could not load absences.");
    const today = response.headers.get("X-Facility-Date");
    if (!today || !/^\d{4}-\d{2}-\d{2}$/.test(today)) throw new Error("Could not determine the facility date. Try loading absences again.");
    const result: unknown = await response.json().catch(() => { throw new Error("The absence list was invalid. Try loading absences again."); });
    if (!Array.isArray(result) || !result.every((item) => item && Number.isSafeInteger(item.id) && item.id > 0 && typeof item.provider === "string" && item.provider.trim().length > 0 && item.date === day && typeof item.reason === "string" && ["active", "withdrawn", "returned"].includes(item.status) && (item.status === "active" ? item.note === null : typeof item.note === "string" && item.note.trim().length > 0)) || new Set(result.map((item) => item.id)).size !== result.length) {
      throw new Error("The absence list was invalid. Try loading absences again.");
    }
    setItems(result as Absence[]); setFacilityDate(today); setLoaded(day);
    return true;
  }
  async function show() {
    setBusy(true); setError(""); setMessage(""); setLoaded(""); setItems([]);
    try { await load(date); } catch (failure) { setError(failure instanceof Error ? failure.message : "Could not load absences."); }
    finally { setBusy(false); }
  }
  async function send(item: Resolution) {
    if (item.actor !== actor || item.instance !== instance) { setError("Sign in as the staff member who started this action and use the original database to confirm it."); return; }
    setBusy(true); setError(""); setMessage(""); setRejected(false);
    try {
      const response = await fetch(`/api/provider-absences/${item.id}/resolution`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": item.instance, "Idempotency-Key": item.key }, body: JSON.stringify({ kind: item.kind, note: item.note }) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        if (response.status >= 400 && response.status < 500) { setRejected(true); setLoaded(""); setItems([]); }
        throw new Error((await response.json().catch(() => null))?.error ?? "The result is unknown. Retry the original request to confirm it.");
      }
      sessionStorage.removeItem(recoveryKey); setPending(null); setNotes((current) => ({ ...current, [item.id]: "" }));
      setMessage(item.kind === "withdrawn" ? "Absence withdrawn. Drafts already written are kept." : "Return recorded.");
      setDate(item.date);
      // Do not leave the pre-update actions visible if refreshing fails or the session expires.
      setLoaded(""); setItems([]);
      try { await load(item.date); }
      catch { setLoaded(""); setItems([]); setError("The change was saved, but the list could not be refreshed. Load absences again."); }
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Retry the original request."); }
    finally { setBusy(false); }
  }
  function resolve(item: Absence, kind: Resolution["kind"]) {
    const note = (notes[item.id] ?? "").trim();
    if (!note || busy || pending || !ready || !actor || !instance) return;
    const intent: Resolution = { id: item.id, date: item.date, provider: item.provider, actor, instance, key: crypto.randomUUID(), kind, note };
    try { sessionStorage.setItem(recoveryKey, JSON.stringify(intent)); setPending(intent); void send(intent); }
    catch { setError("Could not save recovery information. No action was sent."); }
  }
  return <section aria-labelledby="absence-list-heading" aria-busy={busy}><h3 id="absence-list-heading">Declared absences</h3>
    <p>Withdraw a declaration made in error, or record that the clinician came back early. The declaration stays on record, and no booking or draft changes.</p>
    <label>Show absences on <input type="date" disabled={busy} value={date} onChange={(event) => { setDate(event.target.value); setLoaded(""); setItems([]); if (ready) setError(""); setMessage(""); }} /></label>
    <button type="button" disabled={busy || !date} onClick={() => void show()}>Show absences</button>
    {busy && <p role="status">Loading or updating absences…</p>}
    {recoveryError && <p role="alert">{recoveryError}</p>}{error && <p role="alert">{error}</p>}{message && <p role="status">{message}</p>}
    {pending && <div role="region" aria-label="Unconfirmed absence resolution"><p>Confirm the {pending.kind === "withdrawn" ? "withdrawal" : "return"} for {pending.provider} on {pending.date}. Retry the original request; keep this tab open until it is confirmed.</p>
      <button type="button" disabled={busy} onClick={() => void send(pending)}>Retry absence resolution</button>
      {rejected && <><p>Load the absence list for {pending.date} and check the current record before clearing this request. An earlier attempt may have succeeded.</p><button type="button" disabled={busy || loaded !== pending.date || actor !== pending.actor || instance !== pending.instance} onClick={() => { if (!window.confirm("Have you checked the absence record and want to clear this request?")) return; try { sessionStorage.removeItem(recoveryKey); setPending(null); setRejected(false); } catch { setError("Could not clear saved recovery information."); } }}>Clear checked resolution</button></>}
    </div>}
    {loaded && (items.length === 0 ? <p>No absences declared for {loaded}.</p> : <ul>{items.map((item) => <li key={item.id}>
      <strong>{item.provider}</strong> · {item.date} · {item.reason} · {item.status === "active" ? "in effect" : `${item.status} (${item.note})`}
      {item.status === "active" && <><label>Note for {item.provider} <input disabled={busy || Boolean(pending) || !ready} value={notes[item.id] ?? ""} maxLength={500} onChange={(event) => setNotes((current) => ({ ...current, [item.id]: event.target.value }))} /></label>
        <button type="button" disabled={busy || Boolean(pending) || !ready || !(notes[item.id] ?? "").trim()} onClick={() => resolve(item, "withdrawn")}>Withdraw {item.provider} absence</button>
        {item.date <= facilityDate && <button type="button" className="secondary" disabled={busy || Boolean(pending) || !ready || !(notes[item.id] ?? "").trim()} onClick={() => resolve(item, "returned")}>Record {item.provider} return</button>}</>}
    </li>)}</ul>)}
  </section>;
}
