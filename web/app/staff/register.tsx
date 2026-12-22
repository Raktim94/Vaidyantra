"use client";

import { useEffect, useState, type FormEvent } from "react";

type Candidate = { id: number; alias: string; fullName: string | null; birthDate: string | null; lastHandoff?: string; phoneSuffixes?: string[] };
import { useT } from "../i18n";
import type { Patient } from "../front-desk/model";
import { useSite } from "../site";
type Intent = { actor: string; instance: string; key: string; body: string };
const storageKey = "vaidyantra.staff.registration.pending.v1";
const storagePrefix = `${storageKey}.`;

// Register a patient. When the server finds a possible existing chart it creates
// nothing and lists candidates; a person reviews them and either opens one or
// confirms this is a different patient. Nothing is merged or reused.
export function Register({ actor, instance, csrf, onExpired, onOpenCode, onRegistered }: { actor: string; instance: string; csrf: string; onExpired: () => void; onOpenCode: (code: string) => void; onRegistered: (patient: Patient) => void }) {
  const { demo } = useSite();
  const [pending, setPending] = useState<Intent[]>([]);
  const [storageReady, setStorageReady] = useState(false);
  const [rejected, setRejected] = useState(false);
  const { t } = useT();
  const [code, setCode] = useState("");
  const [name, setName] = useState("");
  const [born, setBorn] = useState("");
  const [temporary, setTemporary] = useState(false);
  const [candidates, setCandidates] = useState<Candidate[]>([]);
  const [moreMatches, setMoreMatches] = useState(false);
  const [reviewToken, setReviewToken] = useState("");
  const [distinctReason, setDistinctReason] = useState("");
  const distinctReasonBytes = new TextEncoder().encode(distinctReason.trim()).length;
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
          if (!value.actor || !value.instance || !value.key || key !== storagePrefix + value.key || !body || (body.code !== undefined && (typeof body.code !== "string" || !/^\d{4,6}$/.test(body.code)))) throw new Error();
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
          clearSaved(intent); setCode(body.code ?? ""); setName(body.fullName ?? ""); setBorn(body.birthDate ?? ""); setTemporary(body.temporary === true);
          const append = body.reviewAfter > 0 && !result.restarted && body.reviewToken === reviewToken && candidates[candidates.length - 1]?.id === body.reviewAfter;
          if (body.reviewAfter > 0 && !result.restarted && !append) {
            setCandidates([]); setReviewToken(""); setMoreMatches(false);
            setMessage("Review was interrupted. Start again to see every possible match.");
            return;
          }
          setCandidates(items => append ? [...items, ...result.candidates] : result.candidates);
          setReviewToken(typeof result.reviewToken === "string" ? result.reviewToken : "");
          setMoreMatches(result.moreMatches === true);
          if (result.restarted) { setDistinctReason(""); setMessage("Possible matches changed. Review the list again."); }
          return;
        }
        if (response.status >= 400 && response.status < 500) setRejected(true);
        throw new Error(result?.error ?? "The registration could not be confirmed.");
      }
      if (!result || typeof result.id !== "number" || typeof result.alias !== "string" || result.instance !== intent.instance) throw new Error("The server response could not be confirmed.");
      clearSaved(intent);
      setCandidates([]); setMoreMatches(false); setReviewToken(""); setCode(""); setName(""); setBorn(""); setTemporary(false); setDistinctReason("");
      setMessage(`Registered ${result.alias}. ${JSON.parse(intent.body).fullName || ""}`); onRegistered(result);
    } catch (failure) { setError(`${failure instanceof Error ? failure.message : "Registration failed."} If the result is unknown, retry the saved registration.`); }
    finally { setBusy(false); }
  }
  function register(confirmDistinct: boolean, nextPage = false) {
    if (!storageReady || pending.length || busy) return;
    const body = JSON.stringify({ ...(code ? { code } : {}), ...(name.trim() ? { fullName: name.trim() } : {}), ...(born ? { birthDate: born } : {}), ...(temporary ? { temporary: true } : {}), ...((confirmDistinct || nextPage) ? { reviewToken, reviewAfter: candidates[candidates.length - 1]?.id } : {}), ...(confirmDistinct ? { confirmDistinct: true, distinctReason: distinctReason.trim() } : {}) });
    const intent = { actor, instance, key: crypto.randomUUID(), body };
    try { localStorage.setItem(storagePrefix + intent.key, JSON.stringify(intent)); setPending(items => [...items, intent]); void send(intent); }
    catch { setError("Could not save recovery information. No registration was sent."); }
  }
  // Any change to the proposed identity invalidates the entire review, including
  // the explanation entered for a previous set of candidates.
  function clearReview() {
    setCandidates([]); setMoreMatches(false); setReviewToken(""); setDistinctReason("");
    setMessage("");
  }
  const codeOf = (alias: string) => alias.replace(/^(Demo )?Patient /, "");
  function submit(event: FormEvent) { event.preventDefault(); clearReview(); void register(false); }

  return <section aria-labelledby="register-heading"><h3 id="register-heading">{t("Register a patient")}</h3>
    {pending.map(intent => <section key={intent.key} aria-label="Unconfirmed registration"><h4>Confirm registration{JSON.parse(intent.body).code ? ` for chart ${JSON.parse(intent.body).code}` : ""}</h4><p>Retry the saved request to confirm its result. It may create the original chart if the first request did not reach the server. Saved requests remain in this browser after closing the tab unless browser data is cleared.</p><button type="button" disabled={busy || intent.actor !== actor || intent.instance !== instance} onClick={() => void send(intent)}>Retry saved registration</button>{(rejected || intent.actor !== actor || intent.instance !== instance) && <><p>Check the original register before clearing this request. If the account or database has changed, sign in as the original staff member on the original database to retry.</p><button type="button" disabled={busy} onClick={() => { if (window.confirm("Have you checked the original register? Clearing loses the ability to retry this saved request.")) { try { clearSaved(intent); } catch { setError("Could not clear saved recovery information."); } } }}>Clear checked registration</button></>}</section>)}
    <form onSubmit={submit}><fieldset disabled={busy || !storageReady || pending.length > 0}>
      {demo && <label>{t("Code for the new chart")} <input value={code} inputMode="numeric" maxLength={4} onChange={(event) => { setCode(event.target.value); clearReview(); }} required /></label>}
      <label><input type="checkbox" checked={temporary} onChange={(event) => { setTemporary(event.target.checked); clearReview(); }} /> {t("Temporary chart (identity not yet confirmed)")}</label>
      {temporary && <p>{t("Use a temporary chart only when identity is unavailable or uncertain. An identity steward must review and link it later.")}</p>}
      {temporary && !name.trim() && <p role="status">Without a name, registration cannot check for similar names. Search using any known details before creating a temporary chart.</p>}
      <label>{t("Full name")} {temporary && t("(if known)")} <input value={name} maxLength={120} onChange={(event) => { setName(event.target.value); clearReview(); }} required={!temporary} /></label>
      <label>{t("Birth date (optional)")} <input type="date" value={born} onChange={(event) => { setBorn(event.target.value); clearReview(); }} /></label>
      <button disabled={busy || !storageReady || pending.length > 0 || (demo && !/^\d{4}$/.test(code)) || (!temporary && !name.trim())}>{t("Register patient")}</button><p className="help">{demo ? t("Enter a four-digit chart code and a name, or choose a temporary chart.") : t("Enter the patient's name, or choose a temporary chart. The chart number is assigned automatically.")}</p>
    </fieldset></form>
    {busy && <p role="status">Checking registration…</p>}
    {error && <p role="alert">{error}</p>}{message && <p className="success" role="status">{message}</p>}
    {candidates.length > 0 && <div role="group" aria-labelledby="near-heading"><h4 id="near-heading">{t("Possible existing patient")}</h4>
      <p role="status">{candidates.length} possible {candidates.length === 1 ? "match" : "matches"} shown{moreMatches ? "; more matches are available" : ""}.</p>
      <p>Matching names or birth dates do not establish identity. Twins and relatives can share details; verify the person before choosing a chart. Missing details do not prove that a patient is new.</p>
      <p>{t("Compare the entered details with the possible matches. Open a record to verify its full contact details before deciding.")}</p>
      <p>Search can miss spelling and transliteration variants. A missing match does not confirm that a person is new.</p>
      <ul className="duplicate-comparison" aria-label="Entered details and possible matches">
        <li><h5>{t("Entered details")}</h5><p>{name}</p><p>Birth date: {born || "not entered"}</p></li>
        {candidates.map((item) => <li key={item.id}>
          <h5>{item.fullName || item.alias}</h5>
          {item.fullName && <p>{item.alias}</p>}
          <p>Birth date: {item.birthDate || "not recorded"}{born && item.birthDate === born && " · Matches"}</p>
          {item.phoneSuffixes?.length ? <p>Phone ends in {item.phoneSuffixes.join(", ")}</p> : <p>{t("No current phone on record")}</p>}
          <p>Last reception handoff: {item.lastHandoff || "not recorded"}</p>
          <button type="button" disabled={busy || pending.length > 0} aria-label={`Open record ${item.alias}`} onClick={() => onOpenCode(codeOf(item.alias))}>{t("Open record")}</button>
        </li>)}
      </ul>
      {moreMatches ? <>
        <p>{t("More possible matches exist. Review all pages before registering separately.")}</p>
        {reviewToken && <button type="button" disabled={busy || !storageReady || pending.length > 0}
          onClick={() => void register(false, true)}>{t("Load more possible matches")}</button>}
      </> : <>
        <label>{t("Reason for a separate chart")}
          <input value={distinctReason} maxLength={500} disabled={busy || pending.length > 0} aria-describedby="distinct-reason-help" aria-invalid={distinctReasonBytes > 500} onChange={(event) => setDistinctReason(event.target.value)} />
        </label>
        <p id="distinct-reason-help" className="help">Required. Maximum 500 UTF-8 bytes; {distinctReasonBytes} used.</p>
        <button type="button" className="secondary"
          disabled={busy || !storageReady || pending.length > 0 || !reviewToken || distinctReasonBytes < 1 || distinctReasonBytes > 500}
          onClick={() => {
            if (window.confirm("Have you compared all possible matches and confirmed this is a different person?")) void register(true);
          }}>{t("This is a different person — register separately")}</button>
      </>}
    </div>}
  </section>;
}
