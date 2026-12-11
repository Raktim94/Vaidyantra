"use client";

import { useRef, useState, type FormEvent } from "react";

type Candidate = { id: number; alias: string };
type Registered = { id: number; alias: string; instance: string };

// Register a patient. When the server finds a possible existing chart it creates
// nothing and lists candidates; a person reviews them and either opens one or
// confirms this is a different patient. Nothing is merged or reused.
export function Register({ csrf, onExpired, onOpenCode, onRegistered }: { csrf: string; onExpired: () => void; onOpenCode: (code: string) => void; onRegistered: (patient: Registered) => void }) {
  const keys = useRef(new Map<string, string>());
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
    const body = { code, ...(name.trim() ? { fullName: name.trim() } : {}), ...(born ? { birthDate: born } : {}), ...(temporary ? { temporary: true } : {}), ...(confirmDistinct ? { confirmDistinct: true } : {}) };
    const signature = JSON.stringify(body);
    const key = keys.current.get(signature) ?? crypto.randomUUID();
    keys.current.set(signature, key);
    try {
      const response = await fetch("/api/patients", {
        method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Idempotency-Key": key },
        body: signature,
      });
      if (response.status === 401) { onExpired(); return; }
      const result = await response.json().catch(() => null);
      if (response.status >= 400 && response.status < 500) keys.current.delete(signature);
      if (response.status === 409 && Array.isArray(result?.candidates)) { setCandidates(result.candidates); return; }
      if (!response.ok) throw new Error(result?.error ?? "The result is unknown. Submit the same details again.");
      if (!result || typeof result.id !== "number" || typeof result.alias !== "string" || typeof result.instance !== "string") throw new Error("The server response could not be confirmed.");
      keys.current.delete(signature);
      setCandidates([]); setCode(""); setName(""); setBorn(""); setTemporary(false);
      setMessage(`Registered ${result.alias}.`); onRegistered(result);
    } catch (failure) { setError(`${failure instanceof Error ? failure.message : "Registration failed."} If the result is unknown, submit the same details again before leaving this page.`); }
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
