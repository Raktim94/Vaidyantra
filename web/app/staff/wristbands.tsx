"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { patientLabel, services, type Appointment } from "../front-desk/model";

type Label = { id: number; code: string; status: string; replacesId?: number; fullName?: string; chartCode: string; birthDate?: string; temporary: boolean; visitStartsAt: string };
type Verdict = { outcome: string; verified: boolean; message?: string };

const reasons = { lost: "Lost", damaged: "Damaged", print_failed: "Print failed", wrong_patient: "Put on the wrong patient" } as const;
const newKey = () => (typeof crypto !== "undefined" && "randomUUID" in crypto ? crypto.randomUUID() : `w-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`);
const today = () => new Date().toLocaleDateString("en-CA");
const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });

// A band carries a random code, never a person. Applying or checking a band always also needs two
// identifiers read from the patient or the chart, and a conflicting identifier fails the check.
export function Wristbands({ csrf, canWrite, onExpired }: { csrf: string; canWrite: boolean; onExpired: () => void }) {
  const { t } = useT();
  const [date, setDate] = useState(today());
  const [visits, setVisits] = useState<Appointment[] | null>(null);
  const [labels, setLabels] = useState<Record<number, Label>>({});
  const [reason, setReason] = useState<Record<number, string>>({});
  const [error, setError] = useState(""); const [message, setMessage] = useState("");
  const keys = useRef(new Map<string, string>());
  const keyFor = (name: string) => { if (!keys.current.has(name)) keys.current.set(name, newKey()); return keys.current.get(name)!; };
  // Check form
  const [method, setMethod] = useState<"scan" | "manual">("scan");
  const [purpose, setPurpose] = useState<"apply" | "care">("apply");
  const [code, setCode] = useState(""); const [visit, setVisit] = useState(""); const [why, setWhy] = useState("");
  const [name, setName] = useState(""); const [birth, setBirth] = useState(""); const [chart, setChart] = useState("");
  const [verdict, setVerdict] = useState<Verdict | null>(null);

  // A verdict belongs to exactly what was checked; any edit removes it.
  useEffect(() => { setVerdict(null); }, [method, purpose, code, visit, why, name, birth, chart]);

  // Only the answer for the date now shown may replace the list.
  const latest = useRef(0);
  const load = useCallback(async () => {
    const turn = ++latest.current;
    const response = await fetch(`/api/appointments?date=${date}`, { cache: "no-store" });
    if (turn !== latest.current) return;
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError(t("Visits could not be loaded.")); return; }
    const rows = await response.json() as Appointment[];
    if (turn !== latest.current) return;
    setVisits(rows.filter((v) => v.status !== "cancelled" && v.status !== "no_show"));
  }, [date, onExpired, t]);
  useEffect(() => { void load(); }, [load]);

  // Only the band prints, and only while this class is on the page.
  function printBand() {
    document.body.classList.add("printing-band");
    window.addEventListener("afterprint", () => document.body.classList.remove("printing-band"), { once: true });
    window.print();
  }
  async function issue(v: Appointment) {
    setError(""); setMessage("");
    const needed = reason[v.id] ?? "";
    const name = `issue-${v.id}-${needed}-${Object.keys(labels).length}`;
    const response = await fetch(`/api/appointments/${v.id}/wristbands`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Idempotency-Key": keyFor(name) }, body: JSON.stringify(needed ? { reason: needed } : {}) });
    if (response.status === 401) { onExpired(); return; }
    const data = await response.json().catch(() => ({}));
    if (!response.ok) { setError(data.error ?? t("The band could not be issued.")); return; }
    keys.current.delete(name);
    setLabels((current) => ({ ...current, [v.id]: data })); setReason((current) => ({ ...current, [v.id]: "" }));
    setMessage(t("Print the band, then check it on the patient with two identifiers."));
  }
  async function check(event: FormEvent) {
    event.preventDefault(); setError(""); setVerdict(null);
    const identifiers = { fullName: name.trim(), birthDate: birth, chartCode: chart.trim() };
    const body = method === "scan" ? { method, purpose, code: code.trim(), identifiers } : { method, purpose: "care", appointmentId: Number(visit), reason: why.trim(), identifiers };
    const response = await fetch("/api/wristbands/verify", { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify(body) });
    if (response.status === 401) { onExpired(); return; }
    const data = await response.json().catch(() => ({}));
    if (data.outcome) setVerdict(data); else setError(data.error ?? t("The check could not be recorded."));
  }

  return <section aria-labelledby="band-h">
    <h2 id="band-h">{t("Wristbands")}</h2>
    <p className="help">{t("A band holds only a random code. It never signs anyone in and never replaces checking two identifiers against the patient.")}</p>
    <div className="field"><label htmlFor="band-date">{t("Date")}</label><input id="band-date" type="date" value={date} onChange={(e) => setDate(e.target.value)} /></div>
    {error && <p role="alert" className="error">{error}</p>}
    {message && <p role="status" className="help">{message}</p>}
    {visits === null ? <p role="status">{t("Loading")}…</p> : visits.length === 0 ? <p className="help">{t("No visits on this day.")}</p> :
      <ul className="request-list">{visits.map((v) => <li key={v.id}>
        <strong>{clock(v.startsAt)} · {patientLabel(v)}</strong> · {t(services[v.service])}
        {labels[v.id] && <div className="band-label" aria-label={t("Wristband label")}>
          <p><strong>{labels[v.id].fullName ?? t("Name not recorded")}</strong></p>
          <p>{t("Chart")} {labels[v.id].chartCode}{labels[v.id].birthDate ? ` · ${labels[v.id].birthDate}` : ""}{labels[v.id].temporary ? ` · ${t("temporary chart")}` : ""}</p>
          <p className="band-code">{labels[v.id].code}</p>
          <button type="button" className="secondary" onClick={printBand}>{t("Print")}</button>
        </div>}
        {canWrite && <div className="queue-filters">
          <div className="field"><label htmlFor={`band-why-${v.id}`}>{t("Reason for a new band")}</label>
            <select id={`band-why-${v.id}`} value={reason[v.id] ?? ""} onChange={(e) => setReason({ ...reason, [v.id]: e.target.value })}>
              <option value="">{t("First band for this visit")}</option>
              {Object.entries(reasons).map(([id, label]) => <option key={id} value={id}>{t(label)}</option>)}
            </select></div>
          <button type="button" onClick={() => void issue(v)}>{t("Issue band")}</button>
        </div>}
      </li>)}</ul>}
    <h3>{t("Check a band on a patient")}</h3>
    <form onSubmit={check}>
      <div className="queue-filters">
        <div className="field"><label htmlFor="band-method">{t("How")}</label><select id="band-method" value={method} onChange={(e) => setMethod(e.target.value as "scan" | "manual")}><option value="scan">{t("Scan the band")}</option><option value="manual">{t("Scanner unavailable (manual)")}</option></select></div>
        {method === "scan" ? <>
          <div className="field"><label htmlFor="band-code">{t("Band code")}</label><input id="band-code" value={code} onChange={(e) => setCode(e.target.value)} maxLength={32} autoComplete="off" required /></div>
          <div className="field"><label htmlFor="band-purpose">{t("Purpose")}</label><select id="band-purpose" value={purpose} onChange={(e) => setPurpose(e.target.value as "apply" | "care")}><option value="apply">{t("Putting the band on")}</option><option value="care">{t("Checking before care")}</option></select></div>
        </> : <>
          <div className="field"><label htmlFor="band-visit">{t("Visit")}</label><select id="band-visit" value={visit} onChange={(e) => setVisit(e.target.value)} required><option value="">{t("Choose a visit")}</option>{(visits ?? []).map((v) => <option key={v.id} value={v.id}>{clock(v.startsAt)} · {patientLabel(v)}</option>)}</select></div>
          <div className="field"><label htmlFor="band-reason">{t("Why a manual check")}</label><input id="band-reason" value={why} onChange={(e) => setWhy(e.target.value)} maxLength={200} required /></div>
        </>}
      </div>
      <p className="help">{t("Enter at least two things read from the patient or chart, not from the band.")}</p>
      <div className="queue-filters">
        <div className="field"><label htmlFor="band-name">{t("Full name")}</label><input id="band-name" value={name} onChange={(e) => setName(e.target.value)} maxLength={120} autoComplete="off" /></div>
        <div className="field"><label htmlFor="band-birth">{t("Date of birth")}</label><input id="band-birth" type="date" value={birth} onChange={(e) => setBirth(e.target.value)} /></div>
        <div className="field"><label htmlFor="band-chart">{t("Chart code")}</label><input id="band-chart" value={chart} onChange={(e) => setChart(e.target.value)} maxLength={4} inputMode="numeric" autoComplete="off" /></div>
      </div>
      <button type="submit">{t("Check")}</button>
    </form>
    {verdict && <p role={verdict.verified ? "status" : "alert"} className={verdict.verified ? "help" : "error"}>{verdict.verified ? t("Verified. Two identifiers match this band's patient.") : verdict.message}</p>}
  </section>;
}
