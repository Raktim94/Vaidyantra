"use client";

import { useEffect, useState, type FormEvent } from "react";

type Candidate = { id: number; alias: string; fullName: string | null; birthDate: string | null };
import type { Patient } from "../front-desk/model";
type Intent = { actor: string; instance: string; key: string; body: string };
const storageKey = "vaidyantra.staff.registration.pending.v1";
const storagePrefix = `${storageKey}.`;

// Register a patient. When the server finds a possible existing chart it creates
// nothing and lists candidates; a person reviews them and either opens one or
// confirms this is a different patient. Nothing is merged or reused.
export function Register({ actor, instance, csrf, onExpired, onOpenCode, onRegistered }: { actor: string; instance: string; csrf: string; onExpired: () => void; onOpenCode: (code: string) => void; onRegistered: (patient: Patient) => void }) {
  const [pending, setPending] = useState<Intent[]>([]);
  const [storageReady, setStorageReady] = useState(false);
  const [rejected, setRejected] = useState(false);
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [born, setBorn] = useState("");
  const [temporary, setTemporary] = useState(false);
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [moreMatches, setMoreMatches] = useState(false);
  const [reviewToken, setReviewToken] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  useEffect(() => {
    function loadSaved() {
      try {
        // Migrate a request saved by an older version before clearing it.
        const legacy = sessionStorage.getItem(storageKey);
        if (legacy) {
          const value = JSON.parse(legacy) as Intent;
          if (!value.key) throw new Error();
          const existing = localStorage.getItem(storagePrefix + value.key);
          if (existing && existing !== legacy) throw new Error();
          localStorage.setItem(storagePrefix + value.key, legacy);
          sessionStorage.removeItem(storageKey);
        }
        const items: Intent[] = [];
        for (let i = 0; i < localStorage.length; i++) {
          const key = localStorage.key(i);
          if (!key?.startsWith(storagePrefix)) continue;
          const value = JSON.parse(localStorage.getItem(key) ?? "") as Intent;
          const body = JSON.parse(value.body);
          if (!value.actor || !value.instance || !value.key || key !== storagePrefix + value.key || !body || !/^\d{4}$/.test(body.code)) throw new Error();
          items.push(value);
        }
        setPending(items); setStorageReady(true);
      } catch { setStorageReady(false); setError("Saved registration recovery is unreadable or unavailable. Keep this browser data and contact support."); }
    }
    loadSaved();
    window.addEventListener("storage", loadSaved);
    return () => window.removeEventListener("storage", loadSaved);
  }, []);
  function clearSaved(intent: Intent) {
    localStorage.removeItem(storagePrefix + intent.key);
    setPending(items => items.filter(item => item.key !== intent.key)); setRejected(false);
  }
  async function send(intent: Intent) {
    if (intent.actor !== actor || intent.instance !== instance) {
      setError("Sign in as the original staff member on the original database to retry this registration.");
      return;
    }
    setBusy(true); setError(""); setMessage(""); setRejected(false);
    try {
      const response = await fetch("/api/patients", {
        method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": intent.instance, "Idempotency-Key": intent.key },
        body: intent.body,
      });
      if (response.status === 401) { onExpired(); return; }
      const result = await response.json().catch(() => null);
      if (!response.ok) {
        if (response.status === 409 && Array.isArray(result?.candidates)) {
          const body = JSON.parse(intent.body);
          clearSaved(intent); setCode(body.code); setName(body.fullName ?? ""); setBorn(body.birthDate ?? ""); setTemporary(body.temporary === true);
          const append = body.reviewAfter > 0 && !result.restarted && body.reviewToken === reviewToken && candidates[candidates.length - 1]?.id === body.reviewAfter;
          if (body.reviewAfter > 0 && !result.restarted && !append) {
            setCandidates([]); setReviewToken(""); setMoreMatches(false);
            setMessage("Review was interrupted. Start again to see every possible match.");
            return;
          }
          setCandidates(items => append ? [...items, ...result.candidates] : result.candidates);
          setReviewToken(typeof result.reviewToken === "string" ? result.reviewToken : "");
          setMoreMatches(result.moreMatches === true);
          if (result.restarted) setMessage("Possible matches changed. Review the list again.");
          return;
        }
        if (response.status >= 400 && response.status < 500) setRejected(true);
        throw new Error(result?.error ?? "The registration could not be confirmed.");
      }
      if (!result || typeof result.id !== "number" || typeof result.alias !== "string" || result.instance !== intent.instance) throw new Error("The server response could not be confirmed.");
      clearSaved(intent);
      setCandidates([]); setCode(""); setName(""); setBorn(""); setTemporary(false);
      setMessage(`Registered ${result.alias}. ${JSON.parse(intent.body).fullName || ""}`); onRegistered(result);
    } catch (failure) { setError(`${failure instanceof Error ? failure.message : "Registration failed."} If the result is unknown, retry the saved registration.`); }
    finally { setBusy(false); }
  }
  function register(confirmDistinct: boolean, nextPage = false) {
    if (!storageReady || pending.length || busy) return;
    const body = JSON.stringify({ code, ...(name.trim() ? { fullName: name.trim() } : {}), ...(born ? { birthDate: born } : {}), ...(temporary ? { temporary: true } : {}), ...((confirmDistinct || nextPage) ? { reviewToken, reviewAfter: candidates[candidates.length - 1]?.id } : {}), ...(confirmDistinct ? { confirmDistinct: true } : {}) });
    const intent = { actor, instance, key: crypto.randomUUID(), body };
    try { localStorage.setItem(storagePrefix + intent.key, JSON.stringify(intent)); setPending(items => [...items, intent]); void send(intent); }
    catch { setError("Could not save recovery information. No registration was sent."); }
  }
  const codeOf = (alias: string) => alias.replace("Demo Patient ", "");
  function submit(event: FormEvent) { event.preventDefault(); setCandidates([]); void register(false); }

  return <section aria-labelledby="register-heading"><h3 id="register-heading">Register a patient</h3>
    {pending.map(intent => <section key={intent.key} aria-label="Unconfirmed registration"><h4>Confirm registration for chart {JSON.parse(intent.body).code}</h4><p>Retry the saved request to confirm its result. It may create the original chart if the first request did not reach the server. Saved requests remain in this browser after closing the tab unless browser data is cleared.</p><button type="button" disabled={busy || intent.actor !== actor || intent.instance !== instance} onClick={() => void send(intent)}>Retry saved registration</button>{(rejected || intent.actor !== actor || intent.instance !== instance) && <><p>Check the original register before clearing this request. If the account or database has changed, sign in as the original staff member on the original database to retry.</p><button type="button" disabled={busy} onClick={() => { if (window.confirm("Have you checked the original register? Clearing loses the ability to retry this saved request.")) { try { clearSaved(intent); } catch { setError("Could not clear saved recovery information."); } } }}>Clear checked registration</button></>}</section>)}
    <form onSubmit={submit}><fieldset disabled={busy || !storageReady || pending.length > 0}>
      <label>Code for the new chart <input value={code} inputMode="numeric" maxLength={4} onChange={(event) => { setCode(event.target.value); setCandidates([]); }} required /></label>
      <label><input type="checkbox" checked={temporary} onChange={(event) => { setTemporary(event.target.checked); setCandidates([]); }} /> Temporary chart (identity not yet confirmed)</label>
      {temporary && <p>Use a temporary chart only when identity is unavailable or uncertain. An identity steward must review and link it later.</p>}
      <label>Full name {temporary && "(if known)"} <input value={name} maxLength={120} onChange={(event) => { setName(event.target.value); setCandidates([]); }} required={!temporary} /></label>
      <label>Birth date (optional) <input type="date" value={born} onChange={(event) => { setBorn(event.target.value); setCandidates([]); }} /></label>
      <button disabled={busy || !storageReady || pending.length > 0 || !/^\d{4}$/.test(code) || (!temporary && !name.trim())}>Register patient</button><p className="help">Enter a four-digit chart code and a name, or choose a temporary chart.</p>
    </fieldset></form>
    {error && <p role="alert">{error}</p>}{message && <p className="success" role="status">{message}</p>}
    {candidates.length > 0 && <div role="group" aria-labelledby="near-heading"><h4 id="near-heading">Possible existing patient</h4>
      <p>Nothing was registered. A chart with the same name, or the same first name and birth date, already exists. Open each record and compare its birth date and contacts before deciding.</p>
      <ul>{candidates.map((item) => <li key={item.id}><strong>{item.fullName || item.alias}</strong> · {item.alias} · Birth date: {item.birthDate || "not recorded"} <button type="button" disabled={busy} onClick={() => onOpenCode(codeOf(item.alias))}>Open record</button></li>)}</ul>
      {moreMatches ? <><p>More possible matches exist. Review all pages before registering separately.</p>{reviewToken && <button type="button" disabled={busy || !storageReady || pending.length > 0} onClick={() => void register(false, true)}>Load more possible matches</button>}</> : <button type="button" className="secondary" disabled={busy || !storageReady || pending.length > 0 || !reviewToken} onClick={() => { if (window.confirm("Have you compared all possible matches and confirmed this is a different person?")) void register(true); }}>This is a different person — register separately</button>}
    </div>}
  </section>;
}
