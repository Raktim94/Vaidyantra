"use client";

import { useEffect, useState } from "react";

type Account = { subject: string; label: string; role: string };

// Synthetic sign-in exists only when the loopback demo server enables it. It
// does not verify anyone's identity; the server chooses the account's role.
export function DemoSignIn({ onSignedIn }: { onSignedIn: () => void }) {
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
  if (!accounts?.length) return null;
  return <section aria-labelledby="demo-sign-in-heading"><h2 id="demo-sign-in-heading">Sign in with a synthetic staff account</h2>
    <p>Demo only. These accounts are not verified identities and must not be used with real patient information.</p>
    {error && <p role="alert">{error}</p>}
    <div>{accounts.map((account) => <button key={account.subject} disabled={busy} onClick={() => void signIn(account.subject)}>{account.label}</button>)}</div>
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
