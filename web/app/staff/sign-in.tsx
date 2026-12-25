"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";

type Account = { subject: string; label: string; role: string };

export const roleSummary: Record<string, string> = {
  facility_admin: "Runs the facility: adds staff, publishes policy, and can do any reception or stores task.",
  receptionist: "Manage the queue, patient records, follow-up and shared work.",
  identity_steward: "Manage reception work and review patient identity decisions.",
  reception_viewer: "View reception work. Changes require an authorized staff member.",
  pharmacist: "Browse the stores-approved catalogue.",
  lab_technician: "Collect samples and record results for ordered laboratory tests.",
  nurse: "View today’s reception handoffs for your department.",
  doctor: "See today's patients as reception hands them off. Sign one visit note for each handed-off visit.",
  scheduling_admin: "Publish reception policies and record clinician absences.",
  stores_manager: "Manage the item catalogue, receipts and transfers.",
  stores_viewer: "View the item catalogue, receipts, stock and transfers.",
  bed_manager: "Manage admissions, bed reservations and ward capacity.",
  housekeeping: "Complete cleaning tasks for your inpatient department.",
};

// Synthetic sign-in exists only when the loopback demo server enables it. It
// does not verify anyone's identity; the server chooses the account's role.
export function DemoSignIn({ onSignedIn }: { onSignedIn: () => void }) {
  const { t } = useT();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    void fetch("/api/staff/demo-accounts", { cache: "no-store" })
      .then((response) => (response.ok ? response.json() : []))
      .then((rows: Account[]) => setAccounts(rows))
      .catch(() => setAccounts([]));
  }, []);
  async function signIn(subject: string) {
    setBusy(true); setError("");
    try {
      const response = await fetch("/api/staff/demo-login", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ subject }) });
      if (!response.ok) throw new Error("Sign-in failed. Check that the demo server enables synthetic staff sign-in.");
      onSignedIn();
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Sign-in failed."); }
    finally { setBusy(false); }
  }
  if (accounts === null) return <p role="status">Checking available sign-in options…</p>;
  if (!accounts.length) return <p>Staff sign-in is unavailable on this server.</p>;
  return <section aria-labelledby="demo-sign-in-heading"><h2 id="demo-sign-in-heading">{t("Sign in with a synthetic staff account")}</h2>
    <p>Demo only. These accounts are not verified identities and must not be used with real patient information.</p>
    <p>No password needed. Start with the hospital administrator to see the most screens. Patient side: <a href="/find/">clinic page</a>, <a href="/account/">patient account</a>.</p>
    {error && <p role="alert">{error}</p>}
    <ul className="staff-account-list">{accounts.map((account) => <li key={account.subject}>
      <div><strong>{account.label}</strong><p>{t(roleSummary[account.role])}</p></div>
      <button className="secondary" aria-label={account.label} disabled={busy} onClick={() => void signIn(account.subject)}>{t("Sign in")}</button>
    </li>)}</ul>
  </section>;
}

export function SignOut({ csrf, onSignedOut }: { csrf: string; onSignedOut: () => void }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function signOut() {
    setBusy(true); setError("");
    try {
      const response = await fetch("/api/staff/session", { method: "DELETE", headers: { "X-CSRF-Token": csrf } });
      if (!response.ok && response.status !== 401) throw new Error();
      onSignedOut();
    } catch { setError("Sign-out could not be confirmed. Try again."); }
    finally { setBusy(false); }
  }
  return <div><button className="secondary" disabled={busy} onClick={() => void signOut()}>Sign out</button>{error && <p role="alert">{error}</p>}</div>;
}
