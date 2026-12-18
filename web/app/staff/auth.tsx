"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { AuthStage, PasswordField, Skeleton } from "../ui";
import { DemoSignIn } from "./sign-in";
import { SetupWizard } from "./setup-wizard";

type Status = { setupRequired: boolean; facilityName: string; demo: boolean };

async function post(path: string, body: unknown, csrf?: string) {
  const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", ...(csrf ? { "X-CSRF-Token": csrf } : {}) }, body: JSON.stringify(body) });
  if (response.ok) return;
  const issue = await response.json().catch(() => null);
  throw new Error(issue?.error ?? "That did not work. Try again.");
}

// What a signed-out visitor sees: first-run setup on a new install, otherwise sign-in.
export function AuthGate({ onSignedIn }: { onSignedIn: () => void }) {
  const { t } = useT();
  const [status, setStatus] = useState<Status | null>(null);
  const [failed, setFailed] = useState(false);
  async function checkStatus() {
    setFailed(false);
    try {
      const response = await fetch("/api/setup/status", { cache: "no-store" });
      if (!response.ok) throw new Error();
      setStatus(await response.json());
    } catch { setFailed(true); }
  }
  useEffect(() => { void checkStatus(); }, []);
  if (status?.demo) return <DemoSignIn onSignedIn={onSignedIn} />;
  return <AuthStage facility={status && !status.setupRequired ? status.facilityName : undefined}>
    {failed ? <div><p role="alert" className="error">{t("The server could not be reached. Try again.")}</p><button type="button" onClick={() => void checkStatus()}>{t("Retry")}</button></div>
      : !status ? <Skeleton rows={4} label={t("Checking this server…")} />
      : status.setupRequired ? <SetupWizard onDone={onSignedIn} /> : <LoginForm facility={status.facilityName} onSignedIn={onSignedIn} />}
  </AuthStage>;
}

function PasswordPair({ value, onChange, label }: { value: string; onChange: (value: string) => void; label: string }) {
  return <PasswordField label={label} value={value} onChange={onChange} meter />;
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
      <PasswordField label={t("Password")} value={password} onChange={setPassword} autoComplete="current-password" />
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
