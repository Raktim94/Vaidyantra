"use client";

import { useCallback, useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { patientLabel, patientSearch, services, type Patient, type Service } from "../front-desk/model";

type Offer = { id: number; status: string; startsAt: string; expiresAt: string; deliveredAt?: string; appointmentId?: number };
type Entry = { id: number; patientId: number; alias: string; fullName?: string; service: Service; date: string; status: "waiting" | "offered"; position: number; offer?: Offer };

const newKey = () => (typeof crypto !== "undefined" && "randomUUID" in crypto ? crypto.randomUUID() : `w-${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}`);
const today = () => new Date().toLocaleDateString("en-CA");
const clock = (iso: string) => new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });

// People waiting for a day that is full. When a place is released, reception offers one exact
// time to the next person. An invitation holds nothing: accepting it books through the same
// capacity check as any other booking, and an expired one cannot take a place.
export function Waitlist({ csrf, canWrite, onExpired }: { csrf: string; canWrite: boolean; onExpired: () => void }) {
  const { t } = useT();
  const [date, setDate] = useState(today());
  const [service, setService] = useState<Service>("general");
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [loadFailed, setLoadFailed] = useState(false);
  const [released, setReleased] = useState<string[]>([]);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<Patient[]>([]);
  const [time, setTime] = useState("10:00");
  const [minutes, setMinutes] = useState("30");
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  // A retried submit reuses its key, so it cannot add a person or an invitation twice.
  const keys = useRef(new Map<string, string>());
  const loadVersion = useRef(0);
  const filterVersion = useRef(0);
  const [refresh, setRefresh] = useState(0);
  const callbacks = useRef({ onExpired, t });
  callbacks.current = { onExpired, t };
  const keyFor = (name: string) => { if (!keys.current.has(name)) keys.current.set(name, newKey()); return keys.current.get(name)!; };

  const load = useCallback(async () => {
    const version = ++loadVersion.current;
    setEntries(null); setReleased([]); setLoadFailed(false);
    let rowsLoaded = false;
    try {
      const response = await fetch(`/api/waitlist?date=${date}`, { cache: "no-store" });
      if (version !== loadVersion.current) return;
      if (response.status === 401) { callbacks.current.onExpired(); return; }
      if (!response.ok) throw new Error();
      const rows = await response.json();
      if (version !== loadVersion.current) return;
      setEntries(rows);
      rowsLoaded = true;
      // Cancelled times are advisory; the offer rechecks capacity.
      const free = await fetch(`/api/waitlist/released?date=${date}&service=${service}`, { cache: "no-store" });
      if (version !== loadVersion.current) return;
      if (free.status === 401) { callbacks.current.onExpired(); return; }
      const times = free.ok ? await free.json() : [];
      if (version === loadVersion.current) setReleased(times);
    } catch {
      if (version === loadVersion.current) { if (!rowsLoaded) setLoadFailed(true); setError(callbacks.current.t("The waitlist could not be loaded.")); }
    }
  }, [date, service]);
  useEffect(() => { void load(); return () => { loadVersion.current++; }; }, [load, refresh]);
  function clearFilterResults() {
    filterVersion.current++; loadVersion.current++; setEntries(null); setReleased([]); setError(""); setMessage("");
  }

  async function send(path: string, body: unknown, context: number, key?: string): Promise<Response | null> {
    setError(""); setMessage("");
    const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, ...(key ? { "Idempotency-Key": key } : {}) }, body: body === undefined ? undefined : JSON.stringify(body) });
    if (response.status === 401) { onExpired(); return null; }
    if (!response.ok) {
      const detail = (await response.clone().json().catch(() => ({}))).error ?? t("That could not be saved.");
      if (context === filterVersion.current) setError(detail);
      setRefresh((value) => value + 1);
      return null;
    }
    return response;
  }
  async function search(event: FormEvent) {
    event.preventDefault(); setError(""); setMessage(""); 
    const request = patientSearch(query.trim());
    const response = await fetch(`/api/${request.path}`, request.query === undefined ? { cache: "no-store" } : { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ query: request.query }) });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setFound([]); setError((await response.json().catch(() => ({}))).error ?? t("Patients could not be searched.")); return; }
    const matches = await response.json();
    setFound(matches);
    if (!matches.length) setError(t("No matching patient found. Check the name or chart code."));
  }
  async function join(patient: Patient) {
    const context = filterVersion.current;
    const name = `join-${patient.id}-${service}-${date}`;
    if (await send("/api/waitlist", { patientId: patient.id, service, date }, context, keyFor(name))) {
      keys.current.delete(name);
      if (context === filterVersion.current) { setMessage(`${patientLabel(patient)} ${t("was added to the waitlist.")}`); setFound([]); setQuery(""); }
      setRefresh((value) => value + 1);
    }
  }
  async function offer(event: FormEvent) { event.preventDefault(); await inviteAt(time); }
  async function inviteAt(at: string) {
    const context = filterVersion.current;
    const name = `offer-${service}-${date}-${at}`;
    const response = await send("/api/waitlist/offers", { service, localTime: `${date}T${at}`, minutes: Number(minutes) }, context, keyFor(name));
    if (response) { keys.current.delete(name); if (context === filterVersion.current) setMessage(t("The next person in line was invited. Tell them, then record that you did.")); setRefresh((value) => value + 1); }
  }
  async function act(entry: Entry, action: "delivered" | "accept" | "decline" | "withdraw") {
    if (!entry.offer) return;
    const context = filterVersion.current;
    const response = await send(`/api/waitlist/offers/${entry.offer.id}/actions`, { action }, context);
    if (response) {
      if (context === filterVersion.current) setMessage(action === "accept" ? t("Booked from the waitlist.") : action === "delivered" ? t("Recorded that the person was told.") : t("The invitation was closed. The person keeps their place."));
      setRefresh((value) => value + 1);
    }
  }
  async function remove(entry: Entry) {
    const context = filterVersion.current;
    if (await send(`/api/waitlist/${entry.id}/remove`, undefined, context)) { if (context === filterVersion.current) setMessage(t("Removed from the waitlist.")); setRefresh((value) => value + 1); }
  }

  return <section aria-labelledby="waitlist-h">
    <h2 id="waitlist-h">{t("Waitlist")}</h2>
    <p className="help">{t("People waiting for a full day, in arrival order. Offer a released time to the next person; an invitation holds nothing and ends when it expires.")}</p>
    <div className="queue-filters">
      <div className="field"><label htmlFor="wl-date">{t("Date")}</label><input id="wl-date" type="date" value={date} min={today()} onChange={(e) => { clearFilterResults(); setDate(e.target.value); }} /></div>
      <div className="field"><label htmlFor="wl-service">{t("Service")}</label><select id="wl-service" value={service} onChange={(e) => { clearFilterResults(); setService(e.target.value as Service); }}>{Object.entries(services).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></div>
    </div>
    {error && <p role="alert" className="error">{error}</p>}
    {message && <p role="status" className="help">{message}</p>}
    {entries === null ? !loadFailed && <p role="status">{t("Loading")}…</p> : (() => {
      const mine = entries.filter((e) => e.service === service);
      return mine.length === 0 ? <p className="help">{t("Nobody is waiting for this day and service.")}</p> :
        <ol className="request-list">{mine.map((e) => <li key={e.id}>
          <strong>{e.position}. {patientLabel(e)}</strong>
          {e.offer ? <p>{t("Invited for")} {clock(e.offer.startsAt)} · {t("answer by")} {clock(e.offer.expiresAt)} · {e.offer.deliveredAt ? t("patient told") : t("patient not yet told")}</p> : <p className="help">{t("Waiting")}</p>}
          {canWrite && <div>
            {e.offer && !e.offer.deliveredAt && <button onClick={() => void act(e, "delivered")}>{t("Patient told")}</button>}{" "}
            {e.offer && <button onClick={() => void act(e, "accept")}>{t("Patient accepts")}</button>}{" "}
            {e.offer && <button className="secondary" onClick={() => void act(e, "decline")}>{t("Patient declines")}</button>}{" "}
            {e.offer && <button className="secondary" onClick={() => void act(e, "withdraw")}>{t("Withdraw invitation")}</button>}{" "}
            <button className="secondary" onClick={() => void remove(e)}>{t("Remove from waitlist")}</button>
          </div>}
        </li>)}</ol>;
    })()}
    {canWrite && <>
      <h3>{t("Offer a released time")}</h3>
      {released.length > 0 && <p>{t("Cancelled and free again")}: {released.map((at) => <button key={at} className="secondary" onClick={() => void inviteAt(at)}>{t("Invite for")} {at}</button>)}</p>}
      <form onSubmit={offer} className="queue-filters">
        <div className="field"><label htmlFor="wl-time">{t("Time")}</label><input id="wl-time" type="time" step={900} value={time} onChange={(e) => setTime(e.target.value)} required /></div>
        <div className="field"><label htmlFor="wl-min">{t("Minutes to answer")}</label><input id="wl-min" type="number" min={5} max={240} value={minutes} onChange={(e) => setMinutes(e.target.value)} required /></div>
        <button type="submit">{t("Invite next person")}</button>
      </form>
      <h3>{t("Add a patient")}</h3>
      <form onSubmit={search} className="queue-filters">
        <div className="field"><label htmlFor="wl-q">{t("Name or four-digit chart code")}</label><input id="wl-q" value={query} onChange={(e) => setQuery(e.target.value)} maxLength={120} /></div>
        <button type="submit" className="secondary">{t("Find patient")}</button>
      </form>
      {found.length > 0 && <ul className="request-list">{found.map((p) => <li key={p.id}>{patientLabel(p)} <button onClick={() => void join(p)}>{t("Add to waitlist")}</button></li>)}</ul>}
    </>}
  </section>;
}
