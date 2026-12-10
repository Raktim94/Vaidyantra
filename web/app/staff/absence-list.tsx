"use client";

import { useRef, useState } from "react";

type Absence = { id: number; provider: string; date: string; reason: string; declaredAt: string; status: "active" | "withdrawn" | "returned"; note: string | null; resolvedAt: string | null };

// Declared absences for one date. A mistaken declaration is withdrawn, or the
// clinician's early return is recorded; neither edits the declaration, and no
// booking, draft or notice is changed. A retried identical request reuses its key.
export function AbsenceList({ csrf, instance, onExpired }: { csrf: string; instance: string; onExpired: () => void }) {
  const keys = useRef(new Map<string, string>());
  const [date, setDate] = useState("");
  const [loaded, setLoaded] = useState("");
  const [items, setItems] = useState<Absence[]>([]);
  const [notes, setNotes] = useState<Record<number, string>>({});
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  async function load(day: string) {
    const response = await fetch(`/api/provider-absences?date=${encodeURIComponent(day)}`, { cache: "no-store" });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "Could not load absences.");
    setItems(await response.json()); setLoaded(day);
  }
  async function show() {
    setBusy(true); setError(""); setMessage(""); setLoaded(""); setItems([]);
    try { await load(date); } catch (failure) { setError(failure instanceof Error ? failure.message : "Could not load absences."); }
    finally { setBusy(false); }
  }
  async function resolve(item: Absence, kind: "withdrawn" | "returned") {
    const note = (notes[item.id] ?? "").trim();
    if (!note || busy) return;
    const signature = `${item.id} ${kind} ${note}`;
    const key = keys.current.get(signature) ?? crypto.randomUUID();
    keys.current.set(signature, key);
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch(`/api/provider-absences/${item.id}/resolution`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": key }, body: JSON.stringify({ kind, note }) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        if (response.status >= 400 && response.status < 500) keys.current.delete(signature);
        throw new Error((await response.json().catch(() => null))?.error ?? "The result is unknown. Submit the same request again to confirm it.");
      }
      keys.current.delete(signature); setNotes((current) => ({ ...current, [item.id]: "" }));
      setMessage(kind === "withdrawn" ? "Absence withdrawn. Drafts already written are kept." : "Return recorded."); await load(loaded);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Submit the same request again."); }
    finally { setBusy(false); }
  }
  const started = (item: Absence) => item.date <= new Date().toLocaleDateString("en-CA");
  return <section aria-labelledby="absence-list-heading"><h3 id="absence-list-heading">Declared absences</h3>
    <p>Withdraw a declaration made in error, or record that the clinician came back early. The declaration stays on record, and no booking or draft changes.</p>
    <label>Show absences on <input type="date" value={date} onChange={(event) => setDate(event.target.value)} /></label>
    <button disabled={busy || !date} onClick={() => void show()}>Show absences</button>
    {error && <p role="alert">{error}</p>}{message && <p role="status">{message}</p>}
    {loaded && (items.length === 0 ? <p>No absences declared for {loaded}.</p> : <ul>{items.map((item) => <li key={item.id}>
      <strong>{item.provider}</strong> · {item.date} · {item.reason} · {item.status === "active" ? "in effect" : `${item.status} (${item.note})`}
      {item.status === "active" && <><label>Note for {item.provider} <input value={notes[item.id] ?? ""} maxLength={500} onChange={(event) => setNotes((current) => ({ ...current, [item.id]: event.target.value }))} /></label>
        <button disabled={busy || !(notes[item.id] ?? "").trim()} onClick={() => void resolve(item, "withdrawn")}>Withdraw {item.provider} absence</button>
        {started(item) && <button className="secondary" disabled={busy || !(notes[item.id] ?? "").trim()} onClick={() => void resolve(item, "returned")}>Record {item.provider} return</button>}</>}
    </li>)}</ul>)}
  </section>;
}
