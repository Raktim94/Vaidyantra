"use client";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { useLiveReload } from "./tabs";

type Item = { id: number; name: string; form: string; strength: string; baseUnit: string };
type Line = { itemId: number; quantity: number; name?: string };
type Purchase = { id: number; requesterStaffId: string; supplierName: string; state: string; revision: number; lines: Line[]; rejectionNote?: string };
const states = ["requested", "approved", "rejected", "ordered", "received_linked"] as const;

export function Procurement({ actor, instance, csrf, canWrite, onExpired }: { actor: string; instance: string; csrf: string; canWrite: boolean; onExpired: () => void }) {
  const { t } = useT();
  const [message, setMessage] = useState("");
  const [items, setItems] = useState<Item[]>([]), [requests, setRequests] = useState<Purchase[]>([]);
  const [supplier, setSupplier] = useState(""), [lines, setLines] = useState<Line[]>([{ itemId: 0, quantity: 1 }]);
  const [notes, setNotes] = useState<Record<number, string>>({}), [error, setError] = useState(""), [busy, setBusy] = useState(false);
  async function load() {
    const [catalogue, list] = await Promise.all([fetch("/api/inventory/items", { cache: "no-store" }), fetch("/api/procurement/requests", { cache: "no-store" })]);
    if (!catalogue.ok || !list.ok) throw new Error("Could not load purchase requests.");
    setItems(await catalogue.json()); setRequests(await list.json());
  }
  useEffect(() => { void load().catch(() => setError("Could not load purchase requests.")); }, []);
  useLiveReload(load);
  async function submit(path: string, body: object, key?: string) {
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, ...(key ? { "Idempotency-Key": key } : {}) }, body: JSON.stringify(body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error("Could not save the purchase request. Refresh and try again.");
      await load(); setMessage(t("Purchase request saved.")); return true;
    } catch { setError("Could not save the purchase request. Refresh and try again."); return false; } finally { setBusy(false); }
  }
  async function create() {
    if (await submit("/api/procurement/requests", { supplierName: supplier.trim(), lines }, crypto.randomUUID())) { setSupplier(""); setLines([{ itemId: 0, quantity: 1 }]); }
  }
  function changeLine(index: number, update: Partial<Line>) { setLines(current => current.map((line, i) => i === index ? { ...line, ...update } : line)); }
  const valid = supplier.trim() && lines.every(l => l.itemId > 0 && Number.isInteger(l.quantity) && l.quantity > 0) && new Set(lines.map(l => l.itemId)).size === lines.length;
  return <WorklistSection><h2>{t("Purchase requests")}</h2>
    {canWrite && <form onSubmit={e => { e.preventDefault(); void create(); }}>
      <label>{t("Vendor")} <input required maxLength={120} value={supplier} onChange={e => setSupplier(e.target.value)} /></label>
      {lines.map((line, i) => <fieldset key={i}><legend>{t("Purchase line")} {i + 1}</legend>
        <label>{t("Item")} <select required value={line.itemId} onChange={e => changeLine(i, { itemId: Number(e.target.value) })}><option value={0}>{t("Select an item")}</option>{items.map(item => <option key={item.id} value={item.id}>{item.name} · {item.strength} · {item.form} · {item.baseUnit}</option>)}</select></label>
        <label>{t("Quantity")} <input required type="number" inputMode="numeric" min={1} max={1000000000} value={line.quantity} onChange={e => changeLine(i, { quantity: Number(e.target.value) })} /></label>
        {lines.length > 1 && <button className="secondary" type="button" onClick={() => setLines(current => current.filter((_, n) => n !== i))}>{t("Remove line")}</button>}
      </fieldset>)}
      <button className="secondary" type="button" disabled={lines.length >= 100} onClick={() => setLines(current => [...current, { itemId: 0, quantity: 1 }])}>{t("Add line")}</button>
      <button disabled={busy || !valid}>{t("Create purchase request")}</button>
    </form>}
    <Feedback error={t(error)} message={message} />
    {requests.length === 0 ? <EmptyState>{t("No purchase requests.")} {canWrite ? t("Enter a vendor and choose an item to create one.") : t("Check back after a request is created.")}</EmptyState> : states.map(state => { const group = requests.filter(p => p.state === state); return group.length > 0 && <section key={state}><h3>{t(({ requested: "Requested", approved: "Approved", rejected: "Rejected", ordered: "Ordered", received_linked: "Receipt linked" })[state])}</h3><ul>{group.map(p => <li key={p.id}><p>{p.supplierName}</p>{p.rejectionNote && <p>{t("Rejection reason")}: {p.rejectionNote}</p>}<ul>{p.lines.map(line => <li key={line.itemId}>{line.name} — {line.quantity}</li>)}</ul>
      {canWrite && p.state === "requested" && <div>{p.requesterStaffId === actor && <p className="help">{t("Another stores manager must approve this request.")}</p>}{p.requesterStaffId !== actor && <button disabled={busy} onClick={() => void submit(`/api/procurement/requests/${p.id}/approve`, { expectedRevision: p.revision })}>{t("Approve")}</button>}
        <label>{t("Rejection reason")} <input maxLength={300} value={notes[p.id] || ""} onChange={e => setNotes(current => ({ ...current, [p.id]: e.target.value }))} /></label><button className={p.requesterStaffId === actor ? undefined : "secondary"} disabled={busy || !notes[p.id]?.trim()} onClick={() => void submit(`/api/procurement/requests/${p.id}/reject`, { expectedRevision: p.revision, note: notes[p.id] })}>{t("Reject")}</button></div>}
      {canWrite && p.state === "approved" && <button disabled={busy} onClick={() => void submit(`/api/procurement/requests/${p.id}/order`, { expectedRevision: p.revision })}>{t("Mark ordered")}</button>}
    </li>)}</ul></section>; })}
  </WorklistSection>;
}
