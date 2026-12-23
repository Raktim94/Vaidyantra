"use client";

import { useRef, useState, type FormEvent } from "react";
import { Register } from "./register";
import { Attachments } from "./attachments";
import { useT } from "../i18n";

import { patientLabel, patientSearch, type Patient } from "../front-desk/model";
import { useSite } from "../site";
type Amendment = { id: number; field: string; priorValue: string | null; newValue: string; reason: string; actorId: string; recordedAt: string };
type RegistrationReview = { candidateIds: number[]; reason: string; actorId: string; recordedAt: string };
type StewardReview = { decision: "distinct" | "needs_investigation"; reason: string; actorId: string; recordedAt: string };
type Contact = { id: number; phone: string; relationship: string; recordedAt: string; status: "current" | "removed" | "replaced"; reason: string | null };
type Link = { id: number; temporaryPatientId: number; targetPatientId: number; reason: string; recordedAt: string };
type ChartPreview = { id: number; alias: string; name: string | null; birthDate: string | null; temporary: boolean; visits: number; labOrders: number; labResults: number; signedNotes: number; attachments: number; admissions: number; waitlistEntries: number; wristbands: number; linked: boolean };
type ReconciliationPreview = { source: ChartPreview; target: ChartPreview };
type Grant = { id: number; caregiver: string; relationship: string; scopes: string[]; verificationMethod: string; expiresAt: string; status: string; version: number };

const relationships = ["parent", "guardian", "spouse", "adult_child", "other_authorised"];
const verifications = ["identity_document", "court_order", "signed_consent", "facility_record"];
const phoneRelationships = ["self", "parent", "guardian", "spouse", "child", "other"];
const words = (value: string) => value.replaceAll("_", " ");

// Patient identity and caregiver access. The server rechecks every permission, so
// hiding a control here is only guidance. A retried identical request reuses its
// key and so cannot apply twice.
export function PatientRecords({ role, actor, instance, csrf, onExpired }: { role: string; actor: string; instance: string; csrf: string; onExpired: () => void }) {
  const { demo } = useSite();
  const { t } = useT();
  const canWrite = role === "receptionist" || role === "identity_steward";
  const steward = role === "identity_steward";
  const keys = useRef(new Map<string, string>());
  const selection = useRef(0);
  const [code, setCode] = useState("");
  const [patients, setPatients] = useState<Patient[]>([]);
  const [patient, setPatient] = useState<Patient | null>(null);
  const [amendments, setAmendments] = useState<Amendment[]>([]);
  const [registrationReview, setRegistrationReview] = useState<RegistrationReview | null>(null);
  const [stewardReview, setStewardReview] = useState<StewardReview | null>(null);
  const [reviewDecision, setReviewDecision] = useState("distinct");
  const [reviewReason, setReviewReason] = useState("");
  const [recordedBirth, setRecordedBirth] = useState<string | null>(null);
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [links, setLinks] = useState<Link[]>([]);
  const [grants, setGrants] = useState<Grant[]>([]);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [refreshNeeded, setRefreshNeeded] = useState(false);
  const [birthDate, setBirthDate] = useState("");
  const [birthReason, setBirthReason] = useState("");
  const [phone, setPhone] = useState("");
  const [phoneError, setPhoneError] = useState("");
  const [phoneKind, setPhoneKind] = useState("self");
  const [phoneReason, setPhoneReason] = useState("");
  const [newPhone, setNewPhone] = useState("");
  const [newPhoneKind, setNewPhoneKind] = useState("self");
  const [target, setTarget] = useState("");
  const [linkReason, setLinkReason] = useState("");
  const [targetQuery, setTargetQuery] = useState("");
  const [targetMatches, setTargetMatches] = useState<Patient[] | null>(null);
  async function findTarget() {
    const search = patientSearch(targetQuery.trim());
    try { setTargetMatches((await read<Patient[]>("/api/" + search.path, search.query)).filter((item) => item.instance === instance && item.id !== patient?.id)); }
    catch (failure) { setError(failure instanceof Error ? failure.message : "Could not search charts."); }
  }
  const [preview, setPreview] = useState<ReconciliationPreview | null>(null);
  const [reviewed, setReviewed] = useState(false);
  const [caregiver, setCaregiver] = useState("");
  const [relationship, setRelationship] = useState("parent");
  const [method, setMethod] = useState("identity_document");
  const [reference, setReference] = useState("");
  const [expires, setExpires] = useState("");
  const [scopes, setScopes] = useState<string[]>(["appointments"]);
  const [grantReason, setGrantReason] = useState("");

  async function read<T>(path: string, query?: string): Promise<T> {
    const response = await fetch(path, { cache: "no-store", ...(query === undefined ? {} : { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ query }) }) });
    if (response.status === 401) { onExpired(); throw new Error("Your staff session expired."); }
    if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "Could not load records.");
    return response.json();
  }
  async function load(current: Patient, generation: number) {
    const [a, c, l, g] = await Promise.all([
      read<{ fullName: string | null; birthDate: string | null; amendments: Amendment[]; registrationReview: RegistrationReview | null; stewardReview: StewardReview | null }>(`/api/patients/${current.id}/amendments`), read<Contact[]>(`/api/patients/${current.id}/contacts`),
      read<Link[]>(`/api/patients/${current.id}/reconciliation`), read<Grant[]>(`/api/patients/${current.id}/proxy-grants`),
    ]);
    if (selection.current !== generation) return false;
    setPatient({ ...current, fullName: a.fullName ?? undefined });
    setAmendments(a.amendments ?? []); setRegistrationReview(a.registrationReview); setStewardReview(a.stewardReview); setRecordedBirth(a.birthDate); setContacts(c); setLinks(l); setGrants(g);
    return true;
  }
  function clearPatient() {
    const generation = ++selection.current;
    setRefreshNeeded(false); setPhoneError("");
    setPatient(null); setAmendments([]); setRegistrationReview(null); setStewardReview(null); setReviewDecision("distinct"); setReviewReason(""); setRecordedBirth(null); setContacts([]); setLinks([]); setGrants([]);
    setBirthDate(""); setBirthReason(""); setPhone(""); setPhoneKind("self"); setPhoneReason("");
    setNewPhone(""); setNewPhoneKind("self"); setTarget(""); setLinkReason(""); setPreview(null); setReviewed(false);
    setCaregiver(""); setRelationship("parent"); setMethod("identity_document"); setReference("");
    setExpires(""); setScopes(["appointments"]); setGrantReason("");
    return generation;
  }
  async function find(event: FormEvent) { event.preventDefault(); await findCode(code); }
  async function findCode(value: string, openOnly = false) {
    setCode(value); setBusy(true); setError(""); setMessage(""); const generation = clearPatient(); setPatients([]);
    try {
      const search = patientSearch(value.trim());
      const found = (await read<Patient[]>("/api/" + search.path, search.query)).filter(item => item.instance === instance);
      if (!found.length && selection.current === generation) setMessage(t("No matching patient records. Check the search and try again."));
      if (selection.current !== generation) return;
      setPatients(found);
      if (openOnly && found.length === 1) await load(found[0], generation);
    }
    catch (failure) { if (selection.current === generation) setError(failure instanceof Error ? failure.message : "Could not find patients."); }
    finally { if (selection.current === generation) setBusy(false); }
  }
  async function choose(current: Patient) {
    setBusy(true); setError(""); setMessage(""); const generation = clearPatient();
    try { await load(current, generation); }
    catch (failure) { if (selection.current === generation) setError(failure instanceof Error ? failure.message : "Could not load the patient."); }
    finally { if (selection.current === generation) setBusy(false); }
  }
  async function submit(path: string, body: object, success: string, reset: () => void, method = "POST") {
    if (!patient || busy || refreshNeeded) return;
    const generation = selection.current;
    const signature = `${method} ${path} ${JSON.stringify(body)}`;
    const key = keys.current.get(signature) ?? crypto.randomUUID();
    keys.current.set(signature, key);
    setBusy(true); setError(""); setMessage(""); setPhoneError("");
    try {
      const response = await fetch(path, { method, headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": patient.instance, "Idempotency-Key": key }, body: JSON.stringify(body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        if (response.status >= 400 && response.status < 500) keys.current.delete(signature);
        throw new Error((await response.json().catch(() => null))?.error ?? "The result is unknown. Submit the same request again to confirm it.");
      }
      keys.current.delete(signature); if (selection.current !== generation) return;
      reset(); setPreview(null); setReviewed(false); setMessage(success);
      try {
        await load(patient, generation);
      } catch {
        if (selection.current === generation) {
          setRefreshNeeded(true);
          setError("The change was saved, but the record could not be refreshed. Refresh the record before making another change.");
        }
      }
    } catch (failure) {
      // A rejected new number is explained beside its field, not at the top of the record.
      if (selection.current === generation) (path.endsWith("/contacts") ? setPhoneError : setError)(failure instanceof Error ? failure.message : "The result is unknown. Submit the same request again.");
    }
    finally { if (selection.current === generation) setBusy(false); }
  }
  const latestBirth = recordedBirth;
  const linkReasonBytes = new TextEncoder().encode(linkReason.trim()).length;
  async function refreshRecord() {
    if (!patient || busy) return;
    const generation = selection.current;
    setBusy(true); setError("");
    try {
      if (await load(patient, generation)) { setPreview(null); setReviewed(false); setRefreshNeeded(false); setMessage("Patient record refreshed. Compare charts again before linking."); }
    } catch {
      if (selection.current === generation) setError("Could not refresh the patient record. Try again.");
    } finally { if (selection.current === generation) setBusy(false); }
  }
  async function compareCharts() {
    if (!patient || busy || refreshNeeded) return;
    const generation = selection.current;
    setBusy(true); setError(""); setMessage(""); setPreview(null); setReviewed(false);
    try {
      const result = await read<ReconciliationPreview>(`/api/patients/${patient.id}/reconciliation-preview?target=${encodeURIComponent(target)}`);
      if (selection.current === generation) setPreview(result);
    } catch (failure) {
      if (selection.current === generation) setError(failure instanceof Error ? failure.message : "Could not compare charts.");
    } finally { if (selection.current === generation) setBusy(false); }
  }
  const toggleScope = (scope: string) => setScopes((current) => current.includes(scope) ? current.filter((item) => item !== scope) : [...current, scope]);

  return <section aria-labelledby="records-heading"><h2 id="records-heading">{t("Patient identity and caregiver access")}</h2>
    {canWrite && <Register openedId={patient?.id} actor={actor} instance={instance} csrf={csrf} onExpired={onExpired} onOpenCode={(value) => void findCode(value, true)} onRegistered={(item) => { setPatients([item]); void choose(item); }} />}
    <form onSubmit={(event) => void find(event)}>
      <label>{t("Name, patient code or phone")} <input value={code} maxLength={120} onChange={(event) => setCode(event.target.value)} /></label>
      <button disabled={busy || code.trim().length < 2}>{t("Find patient")}</button>
    <p className="help">{t("Enter a name, a four-digit chart code or a full phone number. Confirm the patient before opening the chart.")}</p>
    </form>
    {busy && <p role="status">Loading patient records…</p>}
    {error && <p role="alert">{error}</p>}{message && <p role="status">{message}</p>}
    {refreshNeeded && <button type="button" disabled={busy} onClick={() => void refreshRecord()}>Refresh patient record</button>}
    {!patient && patients.length > 0 && <ul>{patients.map((item) => <li key={item.id}>{patientLabel(item)} <button className="secondary" disabled={busy} onClick={() => void choose(item)}>{t("Open record")}</button></li>)}</ul>}
    {patient && <>
      <h3>{patientLabel(patient)}</h3>
      <fieldset disabled={refreshNeeded} style={{ border: 0, padding: 0, margin: 0, minWidth: 0 }} aria-label="Patient record actions">
      {registrationReview && <section aria-labelledby="registration-review-heading"><h4 id="registration-review-heading">Registration match review</h4>
        <p>Registration recorded a separate chart after these possible matches were presented: patient IDs {registrationReview.candidateIds.join(", ")}.</p>
        <p>Reason: {registrationReview.reason} · Staff ID: {registrationReview.actorId} · {new Date(registrationReview.recordedAt).toLocaleString()}</p>
        {stewardReview ? <p>Steward decision: {stewardReview.decision === "distinct" ? "Separate patients" : "Needs investigation"} · {stewardReview.reason} · Staff ID: {stewardReview.actorId} · {new Date(stewardReview.recordedAt).toLocaleString()}</p> : <>
          <p>No steward decision has been recorded.</p>
          {steward && <form onSubmit={(event) => { event.preventDefault(); void submit(`/api/patients/${patient.id}/registration-review`, { decision: reviewDecision, reason: reviewReason.trim() }, "Steward decision recorded.", () => setReviewReason("")); }}>
            <p>Compare each listed chart before recording a decision. This decision does not merge charts.</p>
            <label>Decision <select value={reviewDecision} onChange={(event) => setReviewDecision(event.target.value)}><option value="distinct">Separate patients</option><option value="needs_investigation">Needs investigation</option></select></label>
            <label>Reason <textarea value={reviewReason} maxLength={500} required onChange={(event) => setReviewReason(event.target.value)} /></label>
            <button disabled={busy || !reviewReason.trim()}>Record steward decision</button>
          </form>}
        </>}
      </section>}
      <Attachments key={patient.id} patientId={patient.id} instance={instance} csrf={csrf} canWrite={canWrite} onExpired={onExpired} />
      <h4>{t("Birth date")}</h4>
      <p>{latestBirth ? `Recorded: ${latestBirth}` : "No birth date recorded."}</p>
      {canWrite && <form onSubmit={(event) => { event.preventDefault(); void submit(`/api/patients/${patient.id}/birth-date`, { birthDate, reason: birthReason.trim(), expectedPrior: latestBirth }, "Birth date recorded.", () => { setBirthDate(""); setBirthReason(""); }); }}>
        <label>{t("Corrected birth date")} <input type="date" value={birthDate} onChange={(event) => setBirthDate(event.target.value)} required /></label>
        <label>{t("Reason")} <input value={birthReason} maxLength={500} onChange={(event) => setBirthReason(event.target.value)} required /></label>
        <button disabled={busy || !birthDate || !birthReason.trim()}>{t("Record correction")}</button></form>}
      <h5>Birth date history</h5>
      {amendments.length > 0 ? <ul>{amendments.map((item) => <li key={item.id}>{item.priorValue ?? "none"} → {item.newValue} · {item.reason} · Staff ID: {item.actorId} · {new Date(item.recordedAt).toLocaleString()}</li>)}</ul> : <p>No birth date corrections recorded.</p>}

      <h4>{t("Phone numbers")}</h4>
      <p>{t("A shared number never identifies a single chart.")}</p>
      {contacts.some((item) => item.status === "current") ? <ul>{contacts.filter((item) => item.status === "current").map((item) => <li key={item.id}>{item.phone} · {words(item.relationship)}
        {canWrite && <><button className="secondary" disabled={busy || !phoneReason.trim()} aria-label={`Remove ${item.phone}`} onClick={() => void submit(`/api/patients/${patient.id}/contacts/${item.id}/retire`, { reason: phoneReason.trim() }, "Phone number removed. It stays in the record.", () => setPhoneReason(""))}>{t("Remove")}</button>
          <button className="secondary" disabled={busy || !phoneReason.trim() || !newPhone.trim()} aria-label={`Replace ${item.phone}`} onClick={() => void submit(`/api/patients/${patient.id}/contacts/${item.id}/retire`, { reason: phoneReason.trim(), replacementPhone: newPhone, replacementRelationship: newPhoneKind }, "Phone number replaced. The old number stays in the record.", () => { setPhoneReason(""); setNewPhone(""); })}>{t("Replace")}</button></>}
      </li>)}</ul> : <p>{t("No current phone numbers.")}</p>}
      {canWrite && contacts.some((item) => item.status === "current") && <><label>{t("Reason to remove or replace a number")} <input value={phoneReason} maxLength={500} onChange={(event) => setPhoneReason(event.target.value)} /></label>
        <label>{t("Replacement number (for Replace)")} <input value={newPhone} inputMode="tel" onChange={(event) => setNewPhone(event.target.value)} /></label>
        <label>{t("Replacement belongs to")} <select value={newPhoneKind} onChange={(event) => setNewPhoneKind(event.target.value)}>{phoneRelationships.map((item) => <option key={item} value={item}>{words(item)}</option>)}</select></label></>}
      {contacts.some((item) => item.status !== "current") && <details><summary>{t("Earlier numbers kept on record")}</summary><ul>{contacts.filter((item) => item.status !== "current").map((item) => <li key={item.id}>{item.phone} · {words(item.relationship)} · {item.status} · {item.reason}</li>)}</ul></details>}
      {canWrite && <form onSubmit={(event) => { event.preventDefault(); void submit(`/api/patients/${patient.id}/contacts`, { phone, relationship: phoneKind }, "Phone number recorded.", () => setPhone("")); }}>
        <label>{t("Phone number")} <input value={phone} inputMode="tel" onChange={(event) => { setPhone(event.target.value); setPhoneError(""); }} aria-invalid={Boolean(phoneError)} required /></label>
        {phoneError && <p role="alert">{phoneError}</p>}
        <label>{t("Belongs to")} <select value={phoneKind} onChange={(event) => setPhoneKind(event.target.value)}>{phoneRelationships.map((item) => <option key={item} value={item}>{words(item)}</option>)}</select></label>
        <button disabled={busy || !phone.trim()}>{t("Add phone number")}</button></form>}

      <h4>{t("Temporary chart reconciliation")}</h4>
      <p>Review both records and verify the patient identifiers before linking. This action is permanent; existing records remain on the temporary chart.</p>
      {links.length > 0 ? <ul>{links.map((item) => <li key={item.id}>Temporary patient {item.temporaryPatientId} linked to patient {item.targetPatientId} · {item.reason}</li>)}</ul> : <p>{t("No reconciliation recorded.")}</p>}
      {steward ? <form onSubmit={(event) => { event.preventDefault(); if (busy || refreshNeeded || !preview || !reviewed || preview.source.id !== patient.id || preview.target.id !== Number(target) || !preview.source.temporary || preview.source.linked || preview.target.temporary || linkReasonBytes < 1 || linkReasonBytes > 500) return; void submit(`/api/patients/${patient.id}/reconcile`, { targetPatientId: Number(target), reason: linkReason.trim(), identityReviewed: reviewed }, "Charts linked. No record was rewritten.", () => { setTarget(""); setLinkReason(""); setPreview(null); setReviewed(false); }); }}>
        <label>{t("Find the permanent chart by name or chart code")} <input value={targetQuery} maxLength={120} disabled={busy} onChange={(event) => { setTargetQuery(event.target.value); setTargetMatches(null); }} /></label>
        <button type="button" className="secondary" disabled={busy || targetQuery.trim().length < 2} onClick={() => void findTarget()}>Find permanent chart</button>
        {targetMatches && (targetMatches.length ? <ul className="request-list">{targetMatches.map((item) => <li key={item.id}>{patientLabel(item)} <button type="button" className="secondary" onClick={() => { setTarget(String(item.id)); setPreview(null); setReviewed(false); setTargetMatches(null); }}>Use this chart</button></li>)}</ul> : <p>No other chart matches.</p>)}
        <label>{t("Link this temporary chart to patient ID")} <input type="number" min={1} step={1} value={target} disabled={busy} onChange={(event) => { setTarget(event.target.value); setPreview(null); setReviewed(false); }} required /></label>
        <button type="button" className="secondary" disabled={busy || refreshNeeded || !Number.isSafeInteger(Number(target)) || Number(target) < 1 || Number(target) === patient.id} onClick={() => void compareCharts()}>Compare charts</button>
        {preview && <div aria-live="polite"><p>Check both identities against the available evidence. Counts may change; no clinical content is shown here.</p>
          {[preview.source, preview.target].map((chart, index) => <section key={chart.id} aria-label={index === 0 ? "Source chart" : "Target chart"}><h5>{index === 0 ? "Source" : "Target"}: {chart.alias} (ID {chart.id})</h5>
            <p>Name: {chart.name || "Not recorded"} · Birth date: {chart.birthDate || "Not recorded"} · {chart.temporary ? "Temporary" : "Permanent"}{chart.linked ? " · Already linked" : ""}</p>
            <p>{chart.visits} visits · {chart.labOrders} lab orders ({chart.labResults} resulted) · {chart.signedNotes} signed visit notes</p>
            <p>{chart.attachments} attachments · {chart.admissions} admissions · {chart.waitlistEntries} waitlist entries · {chart.wristbands} wristbands</p></section>)}
          <p>Counts are a snapshot and may change. Linking does not move these records or verify their contents. Attachments, admissions, waitlist entries and wristbands are not combined into the target chart.</p>
          {(!preview.source.temporary || preview.source.linked || preview.target.temporary) ? <p role="alert">These charts cannot be linked in this direction.</p> : <label><input type="checkbox" checked={reviewed} onChange={(event) => setReviewed(event.target.checked)} /> I compared these identities and verified that they refer to the same patient. My confirmation will be recorded.</label>}</div>}
        <label>{t("Reason")} <input value={linkReason} maxLength={500} aria-describedby="reconciliation-reason-help" onChange={(event) => setLinkReason(event.target.value)} required /></label>
        <p id="reconciliation-reason-help">Maximum 500 UTF-8 bytes. {linkReasonBytes} of 500 bytes used.</p>
        <button disabled={busy || refreshNeeded || !reviewed || !preview || preview.source.id !== patient.id || preview.target.id !== Number(target) || !preview.source.temporary || preview.source.linked || preview.target.temporary || linkReasonBytes < 1 || linkReasonBytes > 500}>{t("Link charts")}</button></form> : <p>{t("Only an identity steward can reconcile a temporary chart.")}</p>}

      <h4>{t("Caregiver access")}</h4>
      {grants.length > 0 ? <ul>{grants.map((grant) => <li key={grant.id}><strong>{grant.caregiver}</strong> · {words(grant.relationship)} · {grant.scopes.map(words).join(", ")} · verified by {words(grant.verificationMethod)} · {grant.status} · expires {new Date(grant.expiresAt).toLocaleDateString()}
        {canWrite && grant.status === "active" && <><button className="secondary" disabled={busy || !grantReason.trim()} onClick={() => void submit(`/api/proxy-grants/${grant.id}/actions`, { action: "suspend", reason: grantReason.trim() }, "Access suspended.", () => setGrantReason(""))}>{t("Suspend")}</button><button className="secondary" disabled={busy || !grantReason.trim()} onClick={() => { if (window.confirm(`Revoke ${grant.caregiver}'s access permanently?`)) void submit(`/api/proxy-grants/${grant.id}/actions`, { action: "revoke", reason: grantReason.trim() }, "Access revoked.", () => setGrantReason("")); }}>{t("Revoke")}</button></>}
        {steward && grant.status === "suspended" && <button disabled={busy || !grantReason.trim()} onClick={() => void submit(`/api/proxy-grants/${grant.id}/actions`, { action: "reinstate", reason: grantReason.trim() }, "Access reinstated.", () => setGrantReason(""))}>{t("Reinstate")}</button>}
        {!steward && grant.status === "suspended" && <> · Only an identity steward can reinstate</>}
      </li>)}</ul> : <p>{t("No caregiver access granted.")}</p>}
      {canWrite && <><label>{t("Reason for suspend, revoke or reinstate")} <input value={grantReason} maxLength={500} onChange={(event) => setGrantReason(event.target.value)} /></label>
        <form onSubmit={(event) => { event.preventDefault(); void submit(`/api/patients/${patient.id}/proxy-grants`, { caregiver: caregiver.trim(), relationship, verificationMethod: method, verificationReference: reference.trim(), expiresAt: new Date(expires).toISOString(), scopes }, "Caregiver access granted.", () => { setCaregiver(""); setReference(""); setExpires(""); }); }}>
          <label>{demo ? t("Caregiver (Demo Caregiver 0000)") : t("Caregiver")} <input value={caregiver} onChange={(event) => setCaregiver(event.target.value)} required /></label>
          <label>{t("Relationship")} <select value={relationship} onChange={(event) => setRelationship(event.target.value)}>{relationships.map((item) => <option key={item} value={item}>{words(item)}</option>)}</select></label>
          <label>{t("Authority verified by")} <select value={method} onChange={(event) => setMethod(event.target.value)}>{verifications.map((item) => <option key={item} value={item}>{words(item)}</option>)}</select></label>
          <label>{t("Verification reference")} <input value={reference} maxLength={200} onChange={(event) => setReference(event.target.value)} required /></label>
          <label>{t("Access expires")} <input type="datetime-local" value={expires} onChange={(event) => setExpires(event.target.value)} required /></label>
          <fieldset><legend>{t("Caregiver may see")}</legend>{["appointments", "appointment_events"].map((scope) => <label key={scope}><input type="checkbox" checked={scopes.includes(scope)} onChange={() => toggleScope(scope)} /> {words(scope)}</label>)}</fieldset>
          <button disabled={busy || !caregiver.trim() || !reference.trim() || !expires || scopes.length === 0}>{t("Grant access")}</button></form></>}
      </fieldset>
    </>}
  </section>;
}
