"use client";

import { useState, type FormEvent } from "react";

type Candidate = { id: number; alias: string };
type Registered = { id: number; alias: string; instance: string };

// Register a patient. When the server finds a possible existing chart it creates
// nothing and lists candidates; a person reviews them and either opens one or
// confirms this is a different patient. Nothing is merged or reused.
export function Register({ csrf, onExpired, onOpenCode, onRegistered }: { csrf: string; onExpired: () => void; onOpenCode: (code: string) => void; onRegistered: (patient: Registered) => void }) {
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [born, setBorn] = useState("");
  const [temporary, setTemporary] = useState(false);
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  async function register(confirmDistinct: boolean) {
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch("/api/patients", {
        method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf },
        body: JSON.stringify({ code, ...(name.trim() ? { fullName: name.trim() } : {}), ...(born ? { birthDate: born } : {}), ...(temporary ? { temporary: true } : {}), ...(confirmDistinct ? { confirmDistinct: true } : {}) }),
      });
      if (response.status === 401) { onExpired(); return; }
      const body = await response.json().catch(() => null);
      if (response.status === 409 && Array.isArray(body?.candidates)) { setCandidates(body.candidates); return; }
      if (!response.ok) throw new Error(body?.error ?? "Could not register the patient.");
      setCandidates([]); setCode(""); setName(""); setBorn(""); setTemporary(false);
      setMessage(`Registered ${body.alias}.`); onRegistered(body);
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Could not register the patient."); }
    finally { setBusy(false); }
  }
  const codeOf = (alias: string) => alias.replace("Demo Patient ", "");
  function submit(event: FormEvent) { event.preventDefault(); setCandidates([]); void register(false); }

  return <section aria-labelledby="register-heading"><h3 id="register-heading">Register a patient</h3>
    <form onSubmit={submit}>
      <label>Code for the new chart <input value={code} inputMode="numeric" maxLength={4} onChange={(event) => { setCode(event.target.value); setCandidates([]); }} required /></label>
      <label><input type="checkbox" checked={temporary} onChange={(event) => { setTemporary(event.target.checked); setCandidates([]); }} /> Temporary chart (identity not yet confirmed)</label>
      {temporary && <p>Use a temporary chart only when identity is unavailable or uncertain. An identity steward must review and link it later.</p>}
      <label>Full name {temporary && "(if known)"} <input value={name} maxLength={120} onChange={(event) => { setName(event.target.value); setCandidates([]); }} required={!temporary} /></label>
      <label>Birth date (optional) <input type="date" value={born} onChange={(event) => { setBorn(event.target.value); setCandidates([]); }} /></label>
      <button disabled={busy || !/^\d{4}$/.test(code) || (!temporary && !name.trim())}>Register patient</button>
    </form>
    {error && <p role="alert">{error}</p>}{message && <p role="status">{message}</p>}
    {candidates.length > 0 && <div role="group" aria-labelledby="near-heading"><h4 id="near-heading">Possible existing patient</h4>
      <p>Nothing was registered. A chart with the same name, or the same first name and birth date, already exists. Open each record and compare its birth date and contacts before deciding.</p>
      <ul>{candidates.map((item) => <li key={item.id}>{item.alias} <button type="button" className="secondary" disabled={busy} onClick={() => onOpenCode(codeOf(item.alias))}>Open record</button></li>)}</ul>
      <button type="button" disabled={busy} onClick={() => void register(true)}>This is a different person — register separately</button>
    </div>}
  </section>;
}
