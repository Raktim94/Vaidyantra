"use client";

import { useCallback, useEffect, useState, useRef } from "react";
import { useT } from "../i18n";

type Item = { id: number; for: string; department: string; preferredDate: string; window: string; reason: string; status: string; responseNote: string | null; version: number; requester: string; email: string; phone: string | null; birthDate: string | null; createdAt: string };
const windowNames: Record<string, string> = { morning: "Morning", afternoon: "Afternoon", any: "Any time" };

// Requests sent from the public account page. Answering one tells the patient what to do next;
// the appointment itself is still booked in the Queue tab so capacity rules apply.
export function BookingRequests({ csrf, canWrite, onExpired }: { csrf: string; canWrite: boolean; onExpired: () => void }) {
  const { t } = useT();
  const [items, setItems] = useState<Item[] | null>(null);
  const [notes, setNotes] = useState<Record<number, string>>({});
  const [error, setError] = useState(""); const [done, setDone] = useState("");
  const load = useCallback(async () => {
    const response = await fetch("/api/booking-requests", { cache: "no-store" });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError(t("Online requests could not be loaded.")); return; }
    setItems(await response.json());
  }, [onExpired, t]);
  useEffect(() => { void load(); }, [load]);
  const inFlight = useRef(false);
  async function decide(item: Item, action: "confirm" | "decline") {
    if (inFlight.current) return;
    inFlight.current = true;
    try { await reply(item, action); } finally { inFlight.current = false; }
  }
  async function reply(item: Item, action: "confirm" | "decline") {
    setError(""); setDone("");
    const response = await fetch(`/api/booking-requests/${item.id}/decision`, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ action, note: (notes[item.id] ?? "").trim(), version: item.version }) });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError((await response.json().catch(() => ({}))).error ?? t("The reply could not be saved.")); await load(); return; }
    setDone(action === "confirm" ? t("Confirmed. The patient can see your reply.") : t("Declined. The patient can see your reply."));
    await load();
  }
  return <section aria-labelledby="online-h">
    <h2 id="online-h">{t("Online requests")}</h2>
    <p className="help">{t("Patients ask for a visit from the public page. Reply with the confirmed time or a reason, then book the visit on the")} <a href="/">{t("front desk")}</a>.</p>
    {error && <p role="alert" className="error">{error}</p>}
    {done && <p role="status" className="help">{done}</p>}
    {items === null ? <p role="status">{t("Loading")}…</p> : items.length === 0 ? <p className="help">{t("No requests are waiting.")}</p> :
      <ul className="request-list">{items.map((i) => <li key={i.id}>
        <strong>{i.for}</strong>{i.for !== i.requester && <> ({t("requested by")} {i.requester})</>} · {i.department} · {i.preferredDate} · {t(windowNames[i.window] ?? i.window)}
        <p>{i.reason}</p>
        <p className="help">{i.email}{i.phone ? ` · ${i.phone}` : ""}{i.birthDate ? ` · ${t("born")} ${i.birthDate}` : ""}</p>
        {canWrite && <div className="field"><label htmlFor={`note-${i.id}`}>{t("Reply to the patient")}</label><input id={`note-${i.id}`} maxLength={300} value={notes[i.id] ?? ""} onChange={(e) => setNotes({ ...notes, [i.id]: e.target.value })} placeholder={t("For example: Tomorrow 10:30, bring your card")} /></div>}
        {canWrite && <div><button onClick={() => void decide(i, "confirm")}>{t("Confirm")}</button> <button className="secondary" onClick={() => void decide(i, "decline")}>{t("Decline")}</button></div>}
      </li>)}</ul>}
  </section>;
}
