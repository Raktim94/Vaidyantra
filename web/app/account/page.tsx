"use client";

import { useCallback, useEffect, useState, type FormEvent, useRef } from "react";
import { useT } from "../i18n";
import { PasswordField, ThemeToggle } from "../ui";

type Me = { id: string; name: string; email: string; phone: string };
type Dependent = { id: number; name: string; birthDate: string; relationship: string };
type Request = { id: number; for: string; department: string; preferredDate: string; window: string; reason: string; status: string; responseNote: string | null };
type Service = { id: number; name: string };

const windowNames: Record<string, string> = { morning: "Morning", afternoon: "Afternoon", any: "Any time" };
const statusNames: Record<string, string> = { requested: "Waiting for the clinic", confirmed: "Confirmed", declined: "Declined", cancelled: "Cancelled" };
const relationNames: Record<string, string> = { child: "Child", spouse: "Spouse or partner", parent: "Parent", other: "Other" };

async function call(method: string, path: string, body?: unknown) {
  const response = await fetch(path, { method, cache: "no-store", headers: body === undefined ? undefined : { "Content-Type": "application/json" }, body: body === undefined ? undefined : JSON.stringify(body) });
  if (response.status === 204) return null;
  const data = await response.json().catch(() => ({}));
  if (!response.ok) throw Object.assign(new Error(data.error ?? "Something went wrong. Try again."), { status: response.status });
  return data;
}

// Patient account for the single facility that has published its profile. Requests made here are
// answered by reception; nothing is booked until the clinic confirms it.
export default function Account() {
  const { t } = useT();
  const [me, setMe] = useState<Me | null | "loading" | "closed" | "error">("loading");
  const load = useCallback(async () => {
    setMe("loading");
    try { setMe(await call("GET", "/api/customer/me")); }
    catch (e) {
      const status = (e as { status?: number }).status;
      setMe(status === 404 ? "closed" : status === 401 ? null : "error");
    }
  }, []);
  useEffect(() => { void load(); }, [load]);
  return <div className="public-page">
    <header className="public-top"><a className="brand" href="/find/"><img className="brand-mark" src="/logo.png" alt="" width={32} height={32} />Vaidyantra</a><ThemeToggle /></header>
    <main id="main" className="public-main">
      {me === "loading" && <div className="skeleton" role="status" aria-label={t("Loading")}><span className="skeleton-line" style={{ width: "60%" }} /><span className="skeleton-line" style={{ width: "40%" }} /></div>}
      {me === "closed" && <section className="empty-state"><h1>{t("Accounts are not available")}</h1><p>{t("This facility has not opened online accounts.")}</p></section>}
      {me === "error" && <section className="empty-state"><h1>{t("Account unavailable")}</h1><p role="alert">{t("We could not check your account. Please try again.")}</p><button type="button" onClick={() => void load()}>{t("Retry")}</button></section>}
      {me === null && <SignIn onDone={load} />}
      {me && typeof me === "object" && <Signed me={me} onOut={() => setMe(null)} />}
    </main>
    <footer className="public-foot">{t("In an emergency, call your local emergency number. Do not use this page for urgent problems.")}</footer>
  </div>;
}

function SignIn({ onDone }: { onDone: () => void }) {
  const { t } = useT();
  const [mode, setMode] = useState<"in" | "up">("in");
  const [f, setF] = useState({ name: "", email: "", phone: "", password: "" });
  const [error, setError] = useState(""); const [busy, setBusy] = useState(false);
  async function submit(e: FormEvent) {
    e.preventDefault(); setBusy(true); setError("");
    try { await call("POST", mode === "in" ? "/api/customer/login" : "/api/customer/register", mode === "in" ? { email: f.email, password: f.password } : f); onDone(); }
    catch (x) { setError((x as Error).message); } finally { setBusy(false); }
  }
  return <form className="public-card" onSubmit={submit} aria-labelledby="acct-h">
    <h1 id="acct-h">{mode === "in" ? t("Sign in") : t("Create your account")}</h1>
    {mode === "up" && <div className="field"><label htmlFor="acct-name">{t("Your name")}</label><input id="acct-name" required minLength={2} maxLength={80} autoComplete="name" value={f.name} onChange={(e) => setF({ ...f, name: e.target.value })} /></div>}
    <div className="field"><label htmlFor="acct-email">{t("Email")}</label><input id="acct-email" type="email" required autoComplete="email" value={f.email} onChange={(e) => setF({ ...f, email: e.target.value })} /></div>
    {mode === "up" && <div className="field"><label htmlFor="acct-phone">{t("Phone (optional)")}</label><input id="acct-phone" type="tel" autoComplete="tel" value={f.phone} onChange={(e) => setF({ ...f, phone: e.target.value })} /></div>}
    <PasswordField label={t("Password")} value={f.password} onChange={(v) => setF({ ...f, password: v })} autoComplete={mode === "in" ? "current-password" : "new-password"} meter={mode === "up"} />
    {error && <p role="alert" className="error">{error}</p>}
    <button disabled={busy}>{mode === "in" ? t("Sign in") : t("Create account")}</button>
    <button type="button" className="secondary" onClick={() => { setMode(mode === "in" ? "up" : "in"); setError(""); }}>{mode === "in" ? t("New here? Create an account") : t("Already have an account? Sign in")}</button>
  </form>;
}

function Signed({ me, onOut }: { me: Me; onOut: () => void }) {
  const { t } = useT();
  const [deps, setDeps] = useState<Dependent[]>([]);
  const [reqs, setReqs] = useState<Request[]>([]);
  const [services, setServices] = useState<Service[]>([]);
  const [error, setError] = useState(""); const [note, setNote] = useState("");
  const refresh = useCallback(async () => {
    try { const [d, r] = await Promise.all([call("GET", "/api/customer/dependents"), call("GET", "/api/customer/booking-requests")]); setDeps(d); setReqs(r); }
    catch (x) { setError((x as Error).message); }
  }, []);
  useEffect(() => { void refresh(); void fetch("/api/public/facility").then((r) => r.ok ? r.json() : null).then((v) => setServices((v?.services ?? []) as Service[])); }, [refresh]);
  // One change at a time, so a double click cannot send the same request twice.
  const working = useRef(false);
  async function act(work: () => Promise<unknown>, done: string) {
    if (working.current) return false;
    working.current = true; setError(""); setNote("");
    try { await work(); setNote(done); await refresh(); return true; } catch (x) {
      // An ended session goes back to the sign-in form, not a page that cannot save.
      if ((x as { status?: number }).status === 401) onOut(); else setError((x as Error).message);
      return false;
    }
    finally { working.current = false; }
  }
  const [dep, setDep] = useState({ name: "", birthDate: "", relationship: "child" });
  const [req, setReq] = useState({ who: "", departmentId: "", date: "", window: "any", reason: "", phone: "" });
  const today = new Date().toLocaleDateString("en-CA");
  return <>
    <section className="public-card" aria-labelledby="me-h">
      <h1 id="me-h">{t("Hello")}, {me.name}</h1>
      <p className="help">{me.email}</p>
      <div><button className="secondary" onClick={() => void call("POST", "/api/customer/logout").then(onOut)}>{t("Sign out")}</button></div>
      {error && <p role="alert" className="error">{error}</p>}
      {note && <p role="status" className="help">{note}</p>}
    </section>
    <section className="public-card" aria-labelledby="req-h">
      <h2 id="req-h">{t("Request an appointment")}</h2>
      <p className="help">{t("The clinic replies with a confirmed time. Nothing is booked until then.")}</p>
      <form className="booking-form" onSubmit={(e) => { e.preventDefault(); void act(() => call("POST", "/api/customer/booking-requests", { dependentId: req.who ? Number(req.who) : null, departmentId: req.departmentId ? Number(req.departmentId) : null, date: req.date, window: req.window, reason: req.reason, phone: req.phone }), t("Request sent. The clinic will reply here.")).then((ok) => { if (ok) setReq({ ...req, reason: "" }); }); }}>
        <div className="field"><label htmlFor="r-who">{t("Who is it for?")}</label><select id="r-who" value={req.who} onChange={(e) => setReq({ ...req, who: e.target.value })}><option value="">{t("Me")}</option>{deps.map((d) => <option key={d.id} value={d.id}>{d.name}</option>)}</select></div>
        <div className="field"><label htmlFor="r-dep">{t("Department")}</label><select id="r-dep" value={req.departmentId} onChange={(e) => setReq({ ...req, departmentId: e.target.value })}><option value="">{t("Any department")}</option>{services.map((s) => <option key={s.id} value={s.id}>{s.name}</option>)}</select></div>
        <div className="field"><label htmlFor="r-date">{t("Preferred date")}</label><input id="r-date" type="date" required min={today} value={req.date} onChange={(e) => setReq({ ...req, date: e.target.value })} /></div>
        <div className="field"><label htmlFor="r-win">{t("Time of day")}</label><select id="r-win" value={req.window} onChange={(e) => setReq({ ...req, window: e.target.value })}>{Object.entries(windowNames).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}</select></div>
        <div className="field"><label htmlFor="r-reason">{t("Reason for the visit")}</label><textarea id="r-reason" required minLength={3} maxLength={300} rows={3} value={req.reason} onChange={(e) => setReq({ ...req, reason: e.target.value })} /></div>
        <div className="field"><label htmlFor="r-phone">{t("Phone to reach you (optional)")}</label><input id="r-phone" type="tel" value={req.phone} onChange={(e) => setReq({ ...req, phone: e.target.value })} placeholder={me.phone} /></div>
        <button>{t("Send request")}</button>
      </form>
    </section>
    <section className="public-card" aria-labelledby="my-h">
      <h2 id="my-h">{t("Your requests")}</h2>
      {reqs.length === 0 ? <p className="help">{t("No requests yet.")}</p> : <ul className="request-list">{reqs.map((r) => <li key={r.id}>
        <strong>{r.for}</strong> · {r.department} · {r.preferredDate} · {t(windowNames[r.window] ?? r.window)}
        <p>{r.reason}</p>
        <p><span>{t(statusNames[r.status] ?? r.status)}</span>{r.responseNote && <> — {r.responseNote}</>}</p>
        {r.status === "requested" && <button className="secondary" onClick={() => void act(() => call("POST", `/api/customer/booking-requests/${r.id}/cancel`), t("Request cancelled."))}>{t("Cancel request")}</button>}
      </li>)}</ul>}
    </section>
    <section className="public-card" aria-labelledby="dep-h">
      <h2 id="dep-h">{t("Family members")}</h2>
      {deps.length > 0 && <ul className="request-list">{deps.map((d) => <li key={d.id}>{d.name} · {t(relationNames[d.relationship])} · {d.birthDate} <button className="secondary" aria-label={`${t("Remove")} ${d.name}`} onClick={() => void act(() => call("DELETE", `/api/customer/dependents/${d.id}`), t("Removed."))}>{t("Remove")}</button></li>)}</ul>}
      <form className="booking-form" onSubmit={(e) => { e.preventDefault(); void act(() => call("POST", "/api/customer/dependents", dep), t("Family member added.")).then((ok) => { if (ok) setDep({ name: "", birthDate: "", relationship: "child" }); }); }}>
        <div className="field"><label htmlFor="d-name">{t("Name")}</label><input id="d-name" required minLength={2} maxLength={80} value={dep.name} onChange={(e) => setDep({ ...dep, name: e.target.value })} /></div>
        <div className="field"><label htmlFor="d-birth">{t("Date of birth")}</label><input id="d-birth" type="date" required max={today} value={dep.birthDate} onChange={(e) => setDep({ ...dep, birthDate: e.target.value })} /></div>
        <div className="field"><label htmlFor="d-rel">{t("Relationship")}</label><select id="d-rel" value={dep.relationship} onChange={(e) => setDep({ ...dep, relationship: e.target.value })}>{Object.entries(relationNames).map(([k, v]) => <option key={k} value={k}>{t(v)}</option>)}</select></div>
        <button>{t("Add family member")}</button>
      </form>
    </section>
  </>;
}
