"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { PasswordField } from "../ui";

export const facilityTypeNames: Record<string, string> = { clinic: "Clinic", hospital: "Hospital", nursing_home: "Nursing home", diagnostic_centre: "Diagnostic centre", other: "Other" };
export const departmentKindNames: Record<string, string> = {
  reception: "Reception", outpatient: "Outpatient", laboratory: "Laboratory", pharmacy: "Pharmacy", billing: "Billing", stores: "Stores",
  inpatient: "Inpatient", radiology: "Radiology", other: "Other",
};

type Department = { name: string; kind: string };
type Draft = { facilityName: string; type: string; address: string; phone: string; email: string; registrationId: string; departments: Department[] };

const templates: Department[] = [
  { name: "Reception", kind: "reception" }, { name: "Outpatient", kind: "outpatient" }, { name: "Laboratory", kind: "laboratory" },
  { name: "Pharmacy", kind: "pharmacy" }, { name: "Billing", kind: "billing" }, { name: "Stores", kind: "stores" },
];
const emptyDraft: Draft = { facilityName: "", type: "clinic", address: "", phone: "", email: "", registrationId: "", departments: [templates[0], templates[1]] };
const draftKey = "vaidyantra.setup.draft.v1";
const steps = ["Welcome", "Setup token", "Hospital", "Administrator", "Departments", "Review"];

async function post(path: string, body: unknown) {
  const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  if (response.ok) return;
  const issue = await response.json().catch(() => null);
  throw new Error(issue?.error ?? "That did not work. Try again.");
}

// First-run wizard. The hospital profile and departments are kept in this tab so a refresh does not lose them;
// the token and password are never stored. Nothing is saved on the server until the final step.
export function SetupWizard({ onDone }: { onDone: () => void }) {
  const { t } = useT();
  const [step, setStep] = useState(0);
  const [draft, setDraft] = useState<Draft>(emptyDraft);
  const [token, setToken] = useState("");
  const [admin, setAdmin] = useState({ name: "", username: "", password: "", again: "" });
  const [custom, setCustom] = useState<Department>({ name: "", kind: "other" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { try { const saved = sessionStorage.getItem(draftKey); if (saved) setDraft({ ...emptyDraft, ...JSON.parse(saved) }); } catch { /* start fresh */ } }, []);
  useEffect(() => { try { sessionStorage.setItem(draftKey, JSON.stringify(draft)); } catch { /* the draft is a convenience only */ } }, [draft]);
  useEffect(() => { heading.current?.focus(); }, [step]);
  // The desktop app opens this page with #setup-token=... (a URL fragment never leaves the computer),
  // so the person is not asked to find and type a token that only exists on this machine.
  useEffect(() => {
    const found = /[#&]setup-token=([^&]+)/.exec(window.location.hash);
    if (!found) return;
    const given = decodeURIComponent(found[1]).trim();
    window.location.hash = "";
    setToken(given);
    post("/api/setup/verify", { token: given }).then(() => setStep((current) => (current < 2 ? 2 : current))).catch(() => { /* fall back to the token step */ });
  }, []);
  const setField = (key: keyof Omit<Draft, "departments">) => (value: string) => setDraft((current) => ({ ...current, [key]: value }));
  const go = (next: number) => { setError(""); setStep(next); };
  const has = (name: string) => draft.departments.some((item) => item.name.toLowerCase() === name.toLowerCase());

  async function checkToken(event: FormEvent) {
    event.preventDefault();
    setBusy(true); setError("");
    try { await post("/api/setup/verify", { token: token.trim() }); go(2); }
    catch (failure) { setError(failure instanceof Error ? failure.message : "The token could not be checked."); }
    finally { setBusy(false); }
  }
  function profileNext(event: FormEvent) { event.preventDefault(); if (!draft.facilityName.trim()) { setError("Enter the hospital or clinic name."); return; }
    // The same rules the server applies at the last step.
    if (draft.phone.trim() && !/^[0-9+()\-. /]{5,40}$/.test(draft.phone.trim())) { setError("Enter a phone number using digits, spaces, + ( ) - only."); return; }
    if (draft.email.trim() && !/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(draft.email.trim())) { setError("Enter a valid contact email address."); return; }
    go(3); }
  function adminNext(event: FormEvent) {
    event.preventDefault();
    if (!admin.name.trim()) { setError("Enter your name."); return; }
    if (admin.password !== admin.again) { setError("The two passwords do not match."); return; }
    go(4);
  }
  function addCustom() {
    const name = custom.name.trim().replace(/\s+/g, " ");
    if (name.length < 2) { setError("Department names are 2–60 characters."); return; }
    if (has(name)) { setError("That department is already in the list."); return; }
    setError(""); setDraft((current) => ({ ...current, departments: [...current.departments, { name, kind: custom.kind }] })); setCustom({ name: "", kind: "other" });
  }
  async function finish() {
    setBusy(true); setError("");
    try {
      await post("/api/setup", {
        token: token.trim(), name: admin.name, username: admin.username, password: admin.password, departments: draft.departments,
        profile: { name: draft.facilityName, type: draft.type, address: draft.address, phone: draft.phone, email: draft.email, registrationId: draft.registrationId },
      });
      try { sessionStorage.removeItem(draftKey); } catch { /* nothing to clear */ }
      onDone();
    } catch (failure) {
      const message = failure instanceof Error ? failure.message : "Setup failed.";
      if (/already complete/i.test(message)) { onDone(); return; }
      if (/setup token/i.test(message)) setStep(1);
      setError(message);
    } finally { setBusy(false); }
  }

  return <section aria-label={t("Set up Vaidyantra")} className="auth-card wizard">
    <div className="wizard-progress">
      <div className="wizard-progress-heading"><span>{t("Getting started")}</span><span>{t("Step")} {step + 1} {t("of")} {steps.length}</span></div>
      <progress aria-label={t("Setup progress")} value={step + 1} max={steps.length} />
    </div>
    <ol className="wizard-steps" aria-label={t("Setup steps")}>
      {steps.map((label, index) => <li key={label} aria-current={index === step ? "step" : undefined} className={index < step ? "done" : index === step ? "current" : ""}><span className="step-mark" aria-hidden="true">{index < step ? "✓" : index + 1}</span><span>{t(label)}</span></li>)}
    </ol>
    <div key={step} className="step-pane">
    <h2 id="setup-heading" ref={heading} tabIndex={-1}>{step === 0 ? t("Set up Vaidyantra") : t(steps[step])}</h2>
    {error && <p role="alert" className="wizard-error">{error}</p>}
    {step === 0 && <div className="wizard-body">
      <p>{t("This takes about five minutes. You will confirm you have access to the server, describe your hospital, create the first administrator and choose your departments.")}</p>
      <ul className="checklist">
        <li>{t("Everything is stored on your own server, in your own database.")}</li>
        <li>{t("Nothing is saved until the last step, so you can go back and change anything.")}</li>
        <li>{t("Colleagues are added afterwards from the Team tab. There is no public sign-up.")}</li>
      </ul>
      <p className="help">{t("Not for real patient records yet: Vaidyantra is pre-pilot software.")}</p>
      <div className="row-actions"><button type="button" onClick={() => go(1)}>{t("Start")}</button></div>
    </div>}
    {step === 1 && <form onSubmit={checkToken}>
      <p>{t("Only someone with access to the server can finish setup. The server created a one-time token when it started.")}</p>
      <label>{t("Setup token")}<input value={token} onChange={(event) => setToken(event.target.value)} autoComplete="off" spellCheck={false} required aria-describedby="setup-token-help" /></label>
      <p id="setup-token-help" className="help">{t("Run “docker compose logs app” and look for “FIRST-RUN SETUP”, or read the file named setup-token in the data folder. The token stops working when setup finishes.")}</p>
      <div className="row-actions"><button type="button" className="secondary" onClick={() => go(0)}>{t("Back")}</button><button disabled={busy}>{busy ? t("Checking…") : t("Check token")}</button></div>
    </form>}
    {step === 2 && <form onSubmit={profileNext}>
      <label>{t("Hospital or clinic name")}<input value={draft.facilityName} maxLength={120} onChange={(event) => setField("facilityName")(event.target.value)} required /></label>
      <label>{t("Type")}<select value={draft.type} onChange={(event) => setField("type")(event.target.value)}>{Object.entries(facilityTypeNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label>
      <label>{t("Address (optional)")}<textarea value={draft.address} maxLength={300} rows={2} autoComplete="street-address" onChange={(event) => setField("address")(event.target.value)} /></label>
      <label>{t("Phone (optional)")}<input type="tel" value={draft.phone} maxLength={40} autoComplete="tel" onChange={(event) => setField("phone")(event.target.value)} /></label>
      <label>{t("Contact email (optional)")}<input type="email" value={draft.email} maxLength={120} autoComplete="email" onChange={(event) => setField("email")(event.target.value)} /></label>
      <label>{t("Registration number (optional)")}<input value={draft.registrationId} maxLength={60} onChange={(event) => setField("registrationId")(event.target.value)} /></label>
      <div className="row-actions"><button type="button" className="secondary" onClick={() => go(1)}>{t("Back")}</button><button>{t("Next")}</button></div>
    </form>}
    {step === 3 && <form onSubmit={adminNext}>
      <p>{t("This person becomes the administrator: they manage staff, departments and settings. Administrators do not read clinical notes unless they also hold a clinical role.")}</p>
      <label>{t("Your name")}<input value={admin.name} maxLength={80} autoComplete="name" onChange={(event) => setAdmin({ ...admin, name: event.target.value })} required /></label>
      <label>{t("Username")}<input aria-describedby="setup-username-help" value={admin.username} maxLength={40} autoComplete="username" autoCapitalize="none" spellCheck={false} pattern="[A-Za-z0-9._\-]{3,40}" onChange={(event) => setAdmin({ ...admin, username: event.target.value })} required /></label>
      <p id="setup-username-help" className="help">{t("Use 3–40 letters, numbers, dots, hyphens or underscores.")}</p>
      <PasswordField label={t("Password (at least 10 characters)")} value={admin.password} onChange={(value) => setAdmin({ ...admin, password: value })} meter />
      <PasswordField label={t("Repeat password")} value={admin.again} onChange={(value) => setAdmin({ ...admin, again: value })} match={admin.password} />
      <div className="row-actions"><button type="button" className="secondary" onClick={() => go(2)}>{t("Back")}</button><button>{t("Next")}</button></div>
    </form>}
    {step === 4 && <div className="wizard-body">
      <p>{t("Departments group your staff and show where work belongs. You can change this list at any time, or skip it now.")}</p>
      <fieldset className="plain"><legend>{t("Common departments")}</legend>
        {templates.map((item) => <label key={item.name} className="check"><input type="checkbox" checked={has(item.name)} onChange={(event) => setDraft((current) => ({ ...current, departments: event.target.checked ? [...current.departments, item] : current.departments.filter((entry) => entry.name.toLowerCase() !== item.name.toLowerCase()) }))} />{t(item.name)}</label>)}
      </fieldset>
      {draft.departments.filter((item) => !templates.some((entry) => entry.name.toLowerCase() === item.name.toLowerCase())).length > 0 && <ul className="chips" aria-label={t("Your own departments")}>
        {draft.departments.filter((item) => !templates.some((entry) => entry.name.toLowerCase() === item.name.toLowerCase())).map((item) => <li key={item.name}>{item.name} <label>{t("Kind")}<select aria-label={`${t("Kind for")} ${item.name}`} value={item.kind} onChange={(event) => setDraft((current) => ({ ...current, departments: current.departments.map((entry) => entry === item ? { ...entry, kind: event.target.value } : entry) }))}>{Object.entries(departmentKindNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label> <button type="button" className="secondary" aria-label={`${t("Remove")} ${item.name}`} onClick={() => setDraft((current) => ({ ...current, departments: current.departments.filter((entry) => entry !== item) }))}>×</button></li>)}
      </ul>}
      <div className="inline-fields">
        <label>{t("Another department")}<input value={custom.name} maxLength={60} onChange={(event) => setCustom({ ...custom, name: event.target.value })} onKeyDown={(event) => { if (event.key === "Enter") { event.preventDefault(); addCustom(); } }} /></label>
        <label>{t("Kind")}<select value={custom.kind} onChange={(event) => setCustom({ ...custom, kind: event.target.value })}>{Object.entries(departmentKindNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label>
        <button type="button" className="secondary" onClick={addCustom}>{t("Add")}</button>
      </div>
      <p className="help">{t("Today Vaidyantra has screens for reception, appointments, queues, doctor notes, laboratory orders, a read-only pharmacy catalogue and stores. Billing does not have a work screen yet.")}</p>
      <div className="row-actions"><button type="button" className="secondary" onClick={() => go(3)}>{t("Back")}</button><button type="button" onClick={() => go(5)}>{draft.departments.length ? t("Next") : t("Skip for now")}</button></div>
    </div>}
    {step === 5 && <div className="wizard-body">
      <p>{t("Check the details before creating your administrator account. You can edit each section.")}</p>
      <div className="wizard-review">
        <section aria-labelledby="review-hospital">
          <div className="wizard-review-heading"><h3 id="review-hospital">{t("Hospital")}</h3><button type="button" className="secondary" onClick={() => go(2)}>{t("Edit hospital")}</button></div>
          <dl className="summary">
            <dt>{t("Name")}</dt><dd>{draft.facilityName} · {t(facilityTypeNames[draft.type] ?? "Other")}</dd>
            {draft.address && <><dt>{t("Address")}</dt><dd>{draft.address}</dd></>}
            {(draft.phone || draft.email) && <><dt>{t("Contact")}</dt><dd>{[draft.phone, draft.email].filter(Boolean).join(" · ")}</dd></>}
            {draft.registrationId && <><dt>{t("Registration number")}</dt><dd>{draft.registrationId}</dd></>}
          </dl>
        </section>
        <section aria-labelledby="review-administrator">
          <div className="wizard-review-heading"><h3 id="review-administrator">{t("Administrator")}</h3><button type="button" className="secondary" onClick={() => go(3)}>{t("Edit administrator")}</button></div>
          <p>{admin.name} ({admin.username.toLowerCase()})</p>
        </section>
        <section aria-labelledby="review-departments">
          <div className="wizard-review-heading"><h3 id="review-departments">{t("Departments")}</h3><button type="button" className="secondary" onClick={() => go(4)}>{t("Edit departments")}</button></div>
          {draft.departments.length ? <ul>{draft.departments.map((item) => <li key={item.name}>{item.name} · {t(departmentKindNames[item.kind] ?? "Other")}</li>)}</ul> : <p>{t("None yet")}</p>}
        </section>
      </div>
      <p className="help">{t("Creating the administrator signs you in and closes setup for good.")}</p>
      <div className="row-actions"><button type="button" className="secondary" disabled={busy} onClick={() => go(4)}>{t("Back")}</button><button type="button" disabled={busy} onClick={() => void finish()}>{busy ? t("Setting up…") : t("Create administrator and continue")}</button></div>
    </div>}
    </div>
  </section>;
}
