"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { patientLabel, patientSearch, type Patient } from "../front-desk/model";

type Bed = { id: number; label: string; capabilities: string[]; staffed: boolean; blockedReason?: string; status: string; admissionId?: number };
type Ward = { id: number; name: string; beds: Bed[] };
type Admission = { id: number; patientName: string; status: string; requiredCapabilities: string[]; note?: string; bedId?: number; bedLabel?: string; wardName?: string };
type Cleaning = { id: number; bedLabel: string; wardName: string };
type Overview = { wards: Ward[]; admissions: Admission[]; cleaning: Cleaning[]; capabilities: string[] };

const stageNames: Record<string, string> = {
  awaiting_bed: "Needs a bed", bed_reserved: "Bed reserved, waiting for the ward to accept", accepted: "Accepted by the ward, patient not yet in the bed",
  placed: "In the bed", discharged: "Discharged, bed to be cleaned", cancelled: "Cancelled",
};
const bedStatusNames: Record<string, string> = { ready: "Ready", reserved: "Reserved", occupied: "Occupied", cleaning: "Needs cleaning" };
const newKey = () => (typeof crypto !== "undefined" && "randomUUID" in crypto ? crypto.randomUUID() : `b-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`);

// Admission, reservation, the receiving ward's acceptance, physical placement and cleaning are
// separate steps with separate people. The bed manager reserves; the ward accepts, places and cleans.
export function Beds({ csrf, manager, onExpired }: { csrf: string; manager: boolean; onExpired: () => void }) {
  const { t } = useT();
  const [data, setData] = useState<Overview | null>(null);
  const [error, setError] = useState(""); const [message, setMessage] = useState("");
  const [ward, setWard] = useState(""); const [bedWard, setBedWard] = useState(""); const [label, setLabel] = useState("");
  const [caps, setCaps] = useState<string[]>([]); const [staffed, setStaffed] = useState(true);
  const [query, setQuery] = useState(""); const [found, setFound] = useState<Patient[]>([]);
  const [need, setNeed] = useState<string[]>([]); const [pick, setPick] = useState<Record<number, string>>({});
  const key = useRef<string | null>(null);

  const load = useCallback(async () => {
    const response = await fetch("/api/beds", { cache: "no-store" });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError(t("Beds could not be loaded.")); return; }
    setData(await response.json());
  }, [onExpired, t]);
  useEffect(() => { void load(); }, [load]);

  async function send(path: string, method: string, body?: unknown, idempotency?: string): Promise<boolean> {
    setError(""); setMessage("");
    const response = await fetch(path, { method, headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, ...(idempotency ? { "Idempotency-Key": idempotency } : {}) }, body: body === undefined ? undefined : JSON.stringify(body) });
    if (response.status === 401) { onExpired(); return false; }
    if (!response.ok) { setError((await response.json().catch(() => ({}))).error ?? t("That did not work.")); await load(); return false; }
    await load(); return true;
  }
  const toggle = (list: string[], set: (v: string[]) => void, c: string) => set(list.includes(c) ? list.filter((x) => x !== c) : [...list, c]);
  async function addWard(e: FormEvent) { e.preventDefault(); if (await send("/api/wards", "POST", { name: ward })) { setWard(""); setMessage(t("Ward added.")); } }
  async function addBed(e: FormEvent) { e.preventDefault(); if (await send("/api/beds", "POST", { wardId: Number(bedWard), label, capabilities: caps, staffed })) { setLabel(""); setCaps([]); setMessage(t("Bed added.")); } }
  async function search(e: FormEvent) {
    e.preventDefault(); setError("");
    const request = patientSearch(query.trim());
    const response = await fetch(`/api/${request.path}`, request.query === undefined ? { cache: "no-store" } : { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ query: request.query }) });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setFound([]); setError((await response.json().catch(() => ({}))).error ?? t("Patients could not be searched.")); return; }
    setFound(await response.json());
  }
  async function admit(p: Patient) {
    key.current ??= newKey();
    if (await send("/api/admissions", "POST", { patientId: p.id, requiredCapabilities: need }, key.current)) { key.current = null; setFound([]); setQuery(""); setNeed([]); setMessage(`${patientLabel(p)} ${t("needs a bed.")}`); }
  }

  const readyBeds = (data?.wards ?? []).flatMap((w) => w.beds.filter((b) => b.status === "ready").map((b) => ({ ...b, ward: w.name })));
  const capLabel = (c: string) => t(c.charAt(0).toUpperCase() + c.slice(1));
  const checks = (list: string[], set: (v: string[]) => void, prefix: string) => (data?.capabilities ?? []).map((c) =>
    <label key={c} className="check"><input type="checkbox" checked={list.includes(c)} onChange={() => toggle(list, set, c)} /> {capLabel(c)}</label>).map((el, i) => <span key={`${prefix}${i}`}>{el} </span>);

  return <section aria-labelledby="beds-h">
    <h2 id="beds-h">{t("Beds")}</h2>
    <p className="help">{t("A reserved bed is only a plan. The receiving ward accepts the handoff, then confirms the patient is physically in the bed. A bed is ready again only after its cleaning task is done.")}</p>
    {error && <p role="alert" className="error">{error}</p>}
    {message && <p role="status" className="help">{message}</p>}
    {data === null ? <p role="status">{t("Loading")}…</p> : <>
      {data.cleaning.length > 0 && <><h3>{t("Cleaning")}</h3><ul className="request-list">{data.cleaning.map((c) => <li key={c.id}>{c.wardName} · {c.bedLabel}{" "}
        {!manager && <button onClick={() => void send(`/api/cleaning/${c.id}/complete`, "POST")}>{t("Cleaning done")}</button>}</li>)}</ul></>}
      <h3>{t("Admissions")}</h3>
      {data.admissions.length === 0 ? <p className="help">{t("No open admissions.")}</p> : <ul className="request-list">{data.admissions.map((a) => <li key={a.id}>
        <strong>{a.patientName}</strong> · {t(stageNames[a.status] ?? a.status)}{a.bedLabel ? ` · ${a.wardName} ${a.bedLabel}` : ""}
        {a.requiredCapabilities.length > 0 && <> · {t("Needs")}: {a.requiredCapabilities.map(capLabel).join(", ")}</>}
        {manager && ["awaiting_bed", "bed_reserved", "accepted"].includes(a.status) && <div className="queue-filters">
          <div className="field"><label htmlFor={`bed-pick-${a.id}`}>{a.bedId ? t("Move to another bed") : t("Bed")}</label>
            <select id={`bed-pick-${a.id}`} value={pick[a.id] ?? ""} onChange={(e) => setPick({ ...pick, [a.id]: e.target.value })}>
              <option value="">{t("Choose a ready bed")}</option>
              {readyBeds.map((b) => <option key={b.id} value={b.id}>{b.ward} · {b.label}{b.capabilities.length ? ` (${b.capabilities.map(capLabel).join(", ")})` : ""}{b.staffed ? "" : ` · ${t("not staffed")}`}</option>)}
            </select></div>
          <button disabled={!pick[a.id]} onClick={() => void send(`/api/admissions/${a.id}/reserve`, "POST", { bedId: Number(pick[a.id]) })}>{t("Reserve bed")}</button>
          <button className="secondary" onClick={() => void send(`/api/admissions/${a.id}/cancel`, "POST")}>{t("Cancel admission")}</button>
        </div>}
        {!manager && a.status === "bed_reserved" && <button onClick={() => void send(`/api/admissions/${a.id}/accept`, "POST")}>{t("Accept patient")}</button>}
        {!manager && a.status === "accepted" && <button onClick={() => void send(`/api/admissions/${a.id}/place`, "POST")}>{t("Patient is in the bed")}</button>}
        {!manager && a.status === "placed" && <button className="secondary" onClick={() => void send(`/api/admissions/${a.id}/discharge`, "POST")}>{t("Patient has left the bed")}</button>}
      </li>)}</ul>}
      <h3>{t("Wards and beds")}</h3>
      {data.wards.length === 0 ? <p className="help">{t("No wards yet.")}</p> : data.wards.map((w) => <fieldset key={w.id}><legend>{w.name}</legend>
        {w.beds.length === 0 ? <p className="help">{t("No beds in this ward.")}</p> : <ul className="request-list">{w.beds.map((b) => <li key={b.id}>
          <strong>{b.label}</strong> · {t(bedStatusNames[b.status] ?? b.status)}{b.staffed ? "" : ` · ${t("Not staffed")}`}{b.blockedReason ? ` · ${t("Restricted")}: ${b.blockedReason}` : ""}
          {b.capabilities.length > 0 && <> · {b.capabilities.map(capLabel).join(", ")}</>}
          {manager && (b.status === "ready" || b.status === "cleaning") && <button className="secondary" onClick={() => void send(`/api/beds/${b.id}`, "PATCH", { staffed: !b.staffed })}>{b.staffed ? t("Mark not staffed") : t("Mark staffed")}</button>}
        </li>)}</ul>}</fieldset>)}
      {manager && <>
        <h3>{t("Admit a patient")}</h3>
        <form onSubmit={search} className="queue-filters">
          <div className="field"><label htmlFor="bed-q">{t("Name or four-digit chart code")}</label><input id="bed-q" value={query} onChange={(e) => setQuery(e.target.value)} maxLength={120} /></div>
          <fieldset><legend>{t("Bed must have")}</legend>{checks(need, setNeed, "n")}</fieldset>
          <button type="submit" className="secondary">{t("Find patient")}</button>
        </form>
        {found.length > 0 && <ul className="request-list">{found.map((p) => <li key={p.id}>{patientLabel(p)} <button onClick={() => void admit(p)}>{t("Admit")}</button></li>)}</ul>}
        <h3>{t("Add a ward")}</h3>
        <form onSubmit={addWard} className="queue-filters"><div className="field"><label htmlFor="bed-ward">{t("Ward name")}</label><input id="bed-ward" value={ward} onChange={(e) => setWard(e.target.value)} maxLength={40} required /></div><button type="submit">{t("Add ward")}</button></form>
        <h3>{t("Add a bed")}</h3>
        <form onSubmit={addBed} className="queue-filters">
          <div className="field"><label htmlFor="bed-in-ward">{t("Ward")}</label><select id="bed-in-ward" value={bedWard} onChange={(e) => setBedWard(e.target.value)} required><option value="">{t("Choose a ward")}</option>{data.wards.map((w) => <option key={w.id} value={w.id}>{w.name}</option>)}</select></div>
          <div className="field"><label htmlFor="bed-label">{t("Bed label")}</label><input id="bed-label" value={label} onChange={(e) => setLabel(e.target.value)} maxLength={40} required /></div>
          <fieldset><legend>{t("Capabilities")}</legend>{checks(caps, setCaps, "c")}</fieldset>
          <label className="check"><input type="checkbox" checked={staffed} onChange={(e) => setStaffed(e.target.checked)} /> {t("Staffed")}</label>
          <button type="submit">{t("Add bed")}</button>
        </form>
      </>}
    </>}
  </section>;
}
