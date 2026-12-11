"use client";
import { useEffect, useState } from "react";

type Item = { id: number; name: string; baseUnit: string };
type Line = { receiptId: number; itemId: number; itemName: string; baseUnit: string; approved: boolean; supplier: string; deliveryRef: string; lot: string; expiry: string; quantity: number; condition: string; accepted: number | null; quarantined: number | null; rejected: number | null };
type Pending = { actor: string; instance: string; key: string; path: string; body: Record<string, string | number> };
const storageKey = "vaidyantra.inventory.receipt.pending.v1";
const paths = ["/api/inventory/receipts", "/api/inventory/approvals", "/api/inventory/inspections"];
export function InventoryReceipts({ actor, instance, csrf, items, canWrite }: { actor: string; instance: string; csrf: string; items: Item[]; canWrite: boolean }) {
  const [lines, setLines] = useState<Line[]>([]), [error, setError] = useState(""), [busy, setBusy] = useState(false), [ready, setReady] = useState(false), [pending, setPending] = useState<Pending | null>(null);
  const [item, setItem] = useState(""), [supplier, setSupplier] = useState(""), [ref, setRef] = useState(""), [lot, setLot] = useState(""), [expiry, setExpiry] = useState(""), [quantity, setQuantity] = useState(""), [condition, setCondition] = useState("intact");
  const [selected, setSelected] = useState(""), [accepted, setAccepted] = useState("0"), [quarantined, setQuarantined] = useState("0"), [rejected, setRejected] = useState("0"), [note, setNote] = useState("");
  async function load() { const r = await fetch("/api/inventory/worklist", { cache: "no-store" }); if (!r.ok) throw new Error("Could not load receipts."); setLines(await r.json()); }
  useEffect(() => { try { const raw = sessionStorage.getItem(storageKey); if (raw) { const p = JSON.parse(raw) as Pending; if (!p.actor || !p.instance || !p.key || !paths.includes(p.path) || !p.body || typeof p.body !== "object") throw new Error(); setPending(p); } setReady(true); } catch { setError("Saved receipt recovery information is unreadable; contact support."); } void load().catch(() => setError("Could not load receipts.")); }, []);
  async function send(p: Pending) {
    if (p.actor !== actor || p.instance !== instance) { setError("Sign in as the original staff member on the original database to retry."); return; }
    setBusy(true); setError("");
    try {
      const r = await fetch(p.path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": p.instance, "Idempotency-Key": p.key }, body: JSON.stringify(p.body) });
      if (!r.ok) {
        if (r.status === 400) { sessionStorage.removeItem(storageKey); setPending(null); const data = await r.json().catch(() => ({})); throw new Error(data.error || "Request was rejected; review the details."); }
        throw new Error("Could not confirm the request. Retry the original request.");
      }
      sessionStorage.removeItem(storageKey); setPending(null); await load();
    } catch (e) { setError(e instanceof Error ? e.message : "Could not confirm the request."); } finally { setBusy(false); }
  }
  function submit(path: string, body: Record<string, string | number>) { if (!ready || busy || pending) return; const p = { actor, instance, key: crypto.randomUUID(), path, body }; try { sessionStorage.setItem(storageKey, JSON.stringify(p)); setPending(p); void send(p); } catch { setError("Could not save recovery information. No request was sent."); } }
  const locked = !ready || busy || !!pending;
  return <section><h3>Supplier receipts and inspection</h3><p>Quantities are whole base units. Intake enters inspection; inspection outcomes are historical and are not a current stock balance.</p>
    {error && <p role="alert">{error}</p>}{canWrite && pending && <div><p>A receipt request needs confirmation.</p><button disabled={busy} onClick={() => void send(pending)}>Retry receipt request</button></div>}
    {canWrite && <form onSubmit={e => { e.preventDefault(); submit(paths[0], { itemId: Number(item), supplier: supplier.trim(), deliveryRef: ref.trim(), lot: lot.trim(), expiry, quantity: Number(quantity), condition }); }}>
      <label>Receipt item <select required value={item} onChange={e => setItem(e.target.value)}><option value="">Choose item</option>{items.map(i => <option key={i.id} value={i.id}>{i.name} ({i.baseUnit})</option>)}</select></label>
      <label>Supplier <input required maxLength={120} value={supplier} onChange={e => setSupplier(e.target.value)} /></label>
      <label>Delivery reference <input required maxLength={120} value={ref} onChange={e => setRef(e.target.value)} /></label>
      <label>Lot <input required maxLength={120} value={lot} onChange={e => setLot(e.target.value)} /></label>
      <label>Expiry <input required type="date" value={expiry} onChange={e => setExpiry(e.target.value)} /></label>
      <label>Received quantity <input required type="number" min="1" max="1000000000" step="1" value={quantity} onChange={e => setQuantity(e.target.value)} /></label>
      <label>Condition <select value={condition} onChange={e => setCondition(e.target.value)}><option value="intact">Intact</option><option value="damaged">Damaged</option><option value="unknown">Unknown</option></select></label>
      <button disabled={locked}>Record receipt</button>
    </form>}
    <ul>{lines.map(l => <li key={l.receiptId}>{l.itemName} · {l.supplier} · {l.deliveryRef} · lot {l.lot} · expiry {l.expiry} · {l.quantity} {l.baseUnit} · {l.condition} · {l.approved ? "item approved" : "item unapproved"} · {l.accepted === null ? "awaiting inspection" : `accepted ${l.accepted}, quarantined ${l.quarantined}, rejected ${l.rejected}`}
      {canWrite && !l.approved && <button disabled={locked} onClick={() => submit(paths[1], { itemId: l.itemId })}>Approve {l.itemName}</button>}
      {canWrite && l.accepted === null && <button disabled={locked} onClick={() => { setSelected(String(l.receiptId)); setAccepted("0"); setQuarantined("0"); setRejected("0"); setNote(""); }}>Inspect receipt {l.receiptId}</button>}</li>)}</ul>
    {canWrite && selected && <form onSubmit={e => { e.preventDefault(); submit(paths[2], { receiptId: Number(selected), accepted: Number(accepted), quarantined: Number(quarantined), rejected: Number(rejected), note: note.trim() }); }}><h4>Inspect receipt {selected}</h4>
      <label>Accepted <input required type="number" min="0" max="1000000000" step="1" value={accepted} onChange={e => setAccepted(e.target.value)} /></label>
      <label>Quarantined <input required type="number" min="0" max="1000000000" step="1" value={quarantined} onChange={e => setQuarantined(e.target.value)} /></label>
      <label>Rejected <input required type="number" min="0" max="1000000000" step="1" value={rejected} onChange={e => setRejected(e.target.value)} /></label>
      <label>Inspection note <input required maxLength={500} value={note} onChange={e => setNote(e.target.value)} /></label>
      <button disabled={locked}>Save inspection</button><button type="button" onClick={() => setSelected("")}>Close inspection</button></form>}
  </section>;
}
