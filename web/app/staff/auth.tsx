"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { DemoSignIn } from "./sign-in";

type Status = { setupRequired: boolean; facilityName: string; demo: boolean };

async function post(path: string, body: unknown, csrf?: string) {
  const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", ...(csrf ? { "X-CSRF-Token": csrf } : {}) }, body: JSON.stringify(body) });
  if (response.ok) return;
  const issue = await response.json().catch(() => null);
  throw new Error(issue?.error ?? "That did not work. Try again.");
}

// What a signed-out visitor sees: first-run setup on a new install, otherwise sign-in.
export function AuthGate({ onSignedIn }: { onSignedIn: () => void }) {
  const [status, setStatus] = useState<Status | null>(null);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    void fetch("/api/setup/status", { cache: "no-store" })
      .then((response) => { if (!response.ok) throw new Error(); return response.json(); })
      .then((value: Status) => setStatus(value))
      .catch(() => setFailed(true));
  }, []);
  if (failed) return <p role="alert">The server could not be reached. Refresh to try again.</p>;
  if (!status) return <p role="status">Checking this server…</p>;
  if (status.demo) return <DemoSignIn onSignedIn={onSignedIn} />;
  return status.setupRequired ? <SetupForm onDone={onSignedIn} /> : <LoginForm facility={status.facilityName} onSignedIn={onSignedIn} />;
}

function PasswordPair({ value, onChange, label }: { value: string; onChange: (value: string) => void; label: string }) {
  return <label>{label}<input type="password" autoComplete="new-password" minLength={10} maxLength={128} value={value} onChange={(event) => onChange(event.target.value)} required /></label>;
}

export function SetupForm({ onDone }: { onDone: () => void }) {
  const { t } = useT();
  const [form, setForm] = useState({ token: "", facilityName: "", name: "", username: "", password: "", again: "" });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const set = (key: keyof typeof form) => (value: string) => setForm((current) => ({ ...current, [key]: value }));
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (form.password !== form.again) { setError("The two passwords do not match."); return; }
    setBusy(true); setError("");
    try { await post("/api/setup", { token: form.token.trim(), facilityName: form.facilityName, name: form.name, username: form.username, password: form.password }); onDone(); }
    catch (failure) { setError(failure instanceof Error ? failure.message : "Setup failed."); }
    finally { setBusy(false); }
  }
  return <section aria-labelledby="setup-heading" className="auth-card">
    <h2 id="setup-heading">{t("Set up Vaidyantra")}</h2>
    <p>{t("Create the first administrator account. You add your colleagues afterwards from the Team tab.")}</p>
    <form onSubmit={submit}>
      <label>{t("Setup token")}<input value={form.token} onChange={(event) => set("token")(event.target.value)} autoComplete="off" spellCheck={false} required aria-describedby="setup-token-help" /></label>
      <p id="setup-token-help" className="help">{t("The server prints it when it starts: run “docker compose logs app” and look for “FIRST-RUN SETUP”. It is also saved as setup-token in the data folder.")}</p>
      <label>{t("Hospital or clinic name")}<input value={form.facilityName} maxLength={120} onChange={(event) => set("facilityName")(event.target.value)} required /></label>
      <label>{t("Your name")}<input value={form.name} maxLength={80} autoComplete="name" onChange={(event) => set("name")(event.target.value)} required /></label>
      <label>{t("Username")}<input value={form.username} maxLength={40} autoComplete="username" autoCapitalize="none" spellCheck={false} pattern="[A-Za-z0-9._\-]{3,40}" onChange={(event) => set("username")(event.target.value)} required /></label>
      <PasswordPair label={t("Password (at least 10 characters)")} value={form.password} onChange={set("password")} />
      <PasswordPair label={t("Repeat password")} value={form.again} onChange={set("again")} />
      <button disabled={busy}>{busy ? t("Setting up…") : t("Create administrator and continue")}</button>
    </form>
    {error && <p role="alert" className="error">{error}</p>}
  </section>;
}

export function LoginForm({ facility, onSignedIn }: { facility: string; onSignedIn: () => void }) {
  const { t } = useT();
  const [username, setUsername] = useState("");
  const [password, setPassword] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function submit(event: FormEvent) {
    event.preventDefault();
    setBusy(true); setError("");
    try { await post("/api/staff/login", { username, password }); setPassword(""); onSignedIn(); }
    catch (failure) { setError(failure instanceof Error ? failure.message : "Sign-in failed."); }
    finally { setBusy(false); }
  }
  return <section aria-labelledby="login-heading" className="auth-card">
    <h2 id="login-heading">{facility ? `${t("Sign in to")} ${facility}` : t("Sign in")}</h2>
    <form onSubmit={submit}>
      <label>{t("Username")}<input value={username} autoComplete="username" autoCapitalize="none" spellCheck={false} onChange={(event) => setUsername(event.target.value)} required /></label>
      <label>{t("Password")}<input type="password" value={password} autoComplete="current-password" onChange={(event) => setPassword(event.target.value)} required /></label>
      <button disabled={busy}>{busy ? t("Signing in…") : t("Sign in")}</button>
    </form>
    {error && <p role="alert" className="error">{error}</p>}
    <p className="help">{t("Forgot your password? An administrator can reset it from the Team tab.")}</p>
  </section>;
}

export function ChangePassword({ csrf, forced, onDone }: { csrf: string; forced: boolean; onDone: () => void }) {
  const { t } = useT();
  const [current, setCurrent] = useState("");
  const [next, setNext] = useState("");
  const [again, setAgain] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (next !== again) { setError("The two passwords do not match."); return; }
    setBusy(true); setError(""); setSaved(false);
    try { await post("/api/staff/password", { current, new: next }, csrf); setCurrent(""); setNext(""); setAgain(""); setSaved(true); onDone(); }
    catch (failure) { setError(failure instanceof Error ? failure.message : "The password could not be changed."); }
    finally { setBusy(false); }
  }
  return <section aria-labelledby="password-heading" className="auth-card">
    <h2 id="password-heading">{forced ? t("Choose your own password") : t("Change password")}</h2>
    {forced && <p>{t("An administrator gave you a temporary password. Replace it to continue.")}</p>}
    <form onSubmit={submit}>
      <label>{forced ? t("Temporary password") : t("Current password")}<input type="password" autoComplete="current-password" value={current} onChange={(event) => setCurrent(event.target.value)} required /></label>
      <PasswordPair label={t("New password (at least 10 characters)")} value={next} onChange={setNext} />
      <PasswordPair label={t("Repeat new password")} value={again} onChange={setAgain} />
      <button disabled={busy}>{busy ? t("Saving…") : t("Save password")}</button>
    </form>
    {error && <p role="alert" className="error">{error}</p>}
    {saved && !forced && <p role="status" className="success">{t("Password changed. Your other sessions were signed out.")}</p>}
  </section>;
}
