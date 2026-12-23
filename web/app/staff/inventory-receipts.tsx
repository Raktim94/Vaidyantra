"use client";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { useLiveReload, workspaceRefresh } from "./tabs";

type Item = { id: number; name: string; form: string; strength: string; baseUnit: string };
type Line = { receiptId: number; itemId: number; itemName: string; baseUnit: string; approved: boolean; supplier: string; deliveryRef: string; lot: string; expiry: string; quantity: number; condition: string; accepted: number | null; quarantined: number | null; rejected: number | null };
type Pending = { actor: string; instance: string; key: string; path: string; body: Record<string, string | number> };
const storageKey = "vaidyantra.inventory.receipt.pending.v1";
const paths = ["/api/inventory/receipts", "/api/inventory/approvals", "/api/inventory/inspections"];
export function InventoryReceipts({ actor, instance, csrf, items, canWrite, onExpired }: { actor: string; instance: string; csrf: string; items: Item[]; canWrite: boolean; onExpired: () => void }) {
  const { t: tr } = useT();
  const [message, setMessage] = useState("");
  const [lines, setLines] = useState<Line[]>([]), [error, setError] = useState(""), [busy, setBusy] = useState(false), [ready, setReady] = useState(false), [pending, setPending] = useState<Pending | null>(null);
  const [item, setItem] = useState(""), [supplier, setSupplier] = useState(""), [ref, setRef] = useState(""), [lot, setLot] = useState(""), [expiry, setExpiry] = useState(""), [quantity, setQuantity] = useState(""), [condition, setCondition] = useState("intact");
  const [selected, setSelected] = useState(""), [accepted, setAccepted] = useState("0"), [quarantined, setQuarantined] = useState("0"), [rejected, setRejected] = useState("0"), [note, setNote] = useState("");
  async function load() { const r = await fetch("/api/inventory/worklist", { cache: "no-store" }); if (!r.ok) throw new Error("Could not load receipts."); setLines(await r.json()); }
  useLiveReload(load);
  useEffect(() => { try { const raw = sessionStorage.getItem(storageKey); if (raw) { const p = JSON.parse(raw) as Pending; if (!p.actor || !p.instance || !p.key || !paths.includes(p.path) || !p.body || typeof p.body !== "object") throw new Error(); setPending(p); } setReady(true); } catch { setError("Saved receipt recovery information is unreadable; contact support."); } void load().catch(() => setError("Could not load receipts.")); }, []);
  async function send(p: Pending, first = false) {
    if (p.actor !== actor || p.instance !== instance) { setError("Sign in as the original staff member on the original database to retry."); return; }
    setBusy(true); setError(""); setMessage("");
    try {
      const r = await fetch(p.path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": p.instance, "Idempotency-Key": p.key }, body: JSON.stringify(p.body) });
      if (r.status === 401) { onExpired(); return; }
      if (!r.ok) {
        if (r.status === 400 || (first && (r.status === 409 || r.status === 422))) { sessionStorage.removeItem(storageKey); setPending(null); const data = await r.json().catch(() => ({})); throw new Error(data.error || "Request was rejected; review the details."); }
        throw new Error("Could not confirm the request. Retry the original request.");
      }
      sessionStorage.removeItem(storageKey); setPending(null); await load();
      // Accepted stock must show in the list below without a manual refresh.
      window.dispatchEvent(new Event(workspaceRefresh)); setMessage(tr("Receipt record saved."));
    } catch (e) { setError(e instanceof Error ? e.message : "Could not confirm the request."); } finally { setBusy(false); }
  }
  function submit(path: string, body: Record<string, string | number>) { if (!ready || busy || pending) return; const p = { actor, instance, key: crypto.randomUUID(), path, body }; try { sessionStorage.setItem(storageKey, JSON.stringify(p)); setPending(p); void send(p, true); } catch { setError("Could not save recovery information. No request was sent."); } }
  const locked = !ready || busy || !!pending;
  return <WorklistSection><h3>{tr("Supplier receipts and inspection")}</h3><p>{tr("Quantities are whole base units. Intake enters inspection; inspection outcomes are historical and are not a current stock balance.")}</p>
    {canWrite && pending && <div><p>{tr("A receipt request needs confirmation.")}</p><button disabled={busy} onClick={() => void send(pending)}>{tr("Retry receipt request")}</button></div>}
    {canWrite && <form onSubmit={e => { e.preventDefault(); submit(paths[0], { itemId: Number(item), supplier: supplier.trim(), deliveryRef: ref.trim(), lot: lot.trim(), expiry, quantity: Number(quantity), condition }); }}>
      <label>{tr("Receipt item")} <select required value={item} onChange={e => setItem(e.target.value)}><option value="">{tr("Choose item")}</option>{items.map(i => <option key={i.id} value={i.id}>{items.some(other => other.id !== i.id && other.name.toLowerCase() === i.name.toLowerCase()) ? `${i.name} ${i.strength} (${i.form}, ${i.baseUnit})` : `${i.name} (${i.baseUnit})`}</option>)}</select></label>
      <label>{tr("Supplier")} <input required maxLength={120} value={supplier} onChange={e => setSupplier(e.target.value)} /></label>
      <label>{tr("Delivery reference")} <input required maxLength={120} value={ref} onChange={e => setRef(e.target.value)} /></label>
      <label>{tr("Lot")} <input required maxLength={120} value={lot} onChange={e => setLot(e.target.value)} /></label>
      <label>{tr("Expiry")} <input required type="date" value={expiry} onChange={e => setExpiry(e.target.value)} /></label>
      <label>{tr("Received quantity")} <input required type="number" inputMode="numeric" min="1" max="1000000000" step="1" value={quantity} onChange={e => setQuantity(e.target.value)} /></label>
      <label>{tr("Condition")} <select value={condition} onChange={e => setCondition(e.target.value)}><option value="intact">{tr("Intact")}</option><option value="damaged">{tr("Damaged")}</option><option value="unknown">{tr("Unknown")}</option></select></label>
      <button disabled={locked}>{tr("Record receipt")}</button>
    </form>}
    {!error && lines.length === 0 && <EmptyState>{canWrite ? tr("Record a supplier delivery to start inspection.") : tr("Check back after stores updates the records.")}</EmptyState>}
    <ul>{lines.map(l => <li key={l.receiptId}>{l.itemName} · {l.supplier} · {l.deliveryRef} · {tr("lot")} {l.lot} · {tr("expiry")} {l.expiry} · {l.quantity} {l.baseUnit} · {tr(l.condition)} · {l.approved ? tr("item approved") : tr("item unapproved")} · {l.accepted === null ? tr("awaiting inspection") : tr("accepted {a}, quarantined {q}, rejected {r}", { a: l.accepted, q: l.quarantined ?? 0, r: l.rejected ?? 0 })}
      {canWrite && !l.approved && <button disabled={locked} onClick={() => submit(paths[1], { itemId: l.itemId })}>{tr("Approve")} {l.itemName}</button>}
      {canWrite && l.accepted === null && <button className={l.approved ? undefined : "secondary"} disabled={locked} onClick={() => { setSelected(String(l.receiptId)); setAccepted("0"); setQuarantined("0"); setRejected("0"); setNote(""); }}>{tr("Inspect receipt")} {l.receiptId}</button>}</li>)}</ul>
    {canWrite && selected && <form onSubmit={e => { e.preventDefault(); submit(paths[2], { receiptId: Number(selected), accepted: Number(accepted), quarantined: Number(quarantined), rejected: Number(rejected), note: note.trim() }); }}><h4>{tr("Inspect receipt")} {selected}</h4>
      <label>{tr("Accepted")} <input required type="number" inputMode="numeric" min="0" max="1000000000" step="1" value={accepted} onChange={e => setAccepted(e.target.value)} /></label>
      <label>{tr("Quarantined")} <input required type="number" inputMode="numeric" min="0" max="1000000000" step="1" value={quarantined} onChange={e => setQuarantined(e.target.value)} /></label>
      <label>{tr("Rejected")} <input required type="number" inputMode="numeric" min="0" max="1000000000" step="1" value={rejected} onChange={e => setRejected(e.target.value)} /></label>
      <label>{tr("Inspection note")} <input required maxLength={500} value={note} onChange={e => setNote(e.target.value)} /></label>
      <button disabled={locked}>{tr("Save inspection")}</button><button className="secondary" type="button" onClick={() => setSelected("")}>{tr("Close inspection")}</button></form>}
    <Feedback error={tr(error)} message={message} />
  </WorklistSection>;
}
