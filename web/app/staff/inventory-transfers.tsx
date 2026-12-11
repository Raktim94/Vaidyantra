"use client";
import { useEffect, useState } from "react";
type Stock = { receiptId: number; itemName: string; baseUnit: string; lot: string; expiry: string; location: string; quantity: number; expired: boolean };
type Transfer = { dispatchId: number; receiptId: number; itemName: string; baseUnit: string; lot: string; destination: string; dispatched: number; received: number | null; missing: number | null };
type Discrepancy = { id: number; dispatchId: number; itemName: string; lot: string; destination: string; missing: number; baseUnit: string; owner: string | null; claimNote: string | null; resolutionNote: string | null };
type Pending = { actor: string; instance: string; key: string; path: string; body: Record<string, string | number> };
const storageKey = "vaidyantra.inventory.transfer.pending.v1";
const paths = ["/api/inventory/dispatches", "/api/inventory/transfer-receipts", "/api/inventory/discrepancy-events"];
export function InventoryTransfers({ actor, instance, csrf }: { actor: string; instance: string; csrf: string }) {
  const [discrepancies, setDiscrepancies] = useState<Discrepancy[]>([]), [followup, setFollowup] = useState("");
  const [stock, setStock] = useState<Stock[]>([]), [transfers, setTransfers] = useState<Transfer[]>([]), [error, setError] = useState(""), [busy, setBusy] = useState(false), [ready, setReady] = useState(false), [pending, setPending] = useState<Pending | null>(null);
  const [receipt, setReceipt] = useState(""), [destination, setDestination] = useState(""), [quantity, setQuantity] = useState(""), [selected, setSelected] = useState(""), [received, setReceived] = useState("");
  async function load() { const [s, t, d] = await Promise.all([fetch("/api/inventory/stock", { cache: "no-store" }), fetch("/api/inventory/transfers", { cache: "no-store" }), fetch("/api/inventory/discrepancies", { cache: "no-store" })]); if (!s.ok || !t.ok || !d.ok) throw new Error("Could not load transfers and stock."); setStock(await s.json()); setTransfers(await t.json()); setDiscrepancies(await d.json()); }
  useEffect(() => { try { const raw = sessionStorage.getItem(storageKey); if (raw) { const p = JSON.parse(raw) as Pending; if (!p.actor || !p.instance || !p.key || !paths.includes(p.path) || !p.body || typeof p.body !== "object") throw new Error(); setPending(p); } setReady(true); } catch { setError("Saved transfer recovery information is unreadable; contact support."); } void load().catch(() => setError("Could not load transfers and stock.")); }, []);
  async function send(p: Pending) {
    if (p.actor !== actor || p.instance !== instance) { setError("Sign in as the original staff member on the original database to retry."); return; }
    setBusy(true); setError("");
    try { const r = await fetch(p.path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": p.instance, "Idempotency-Key": p.key }, body: JSON.stringify(p.body) });
      if (!r.ok) { if (r.status === 400 || (r.status === 409 && p.path === paths[2])) { sessionStorage.removeItem(storageKey); setPending(null); const data = await r.json().catch(() => ({})); throw new Error(data.error || "Request rejected; review details."); } throw new Error("Could not confirm the transfer. Retry the original request or contact support."); }
      sessionStorage.removeItem(storageKey); setPending(null); setSelected(""); await load();
    } catch (e) { setError(e instanceof Error ? e.message : "Could not confirm the transfer."); } finally { setBusy(false); }
  }
  function submit(path: string, body: Record<string, string | number>) { if (!ready || busy || pending) return; const p = { actor, instance, key: crypto.randomUUID(), path, body }; try { sessionStorage.setItem(storageKey, JSON.stringify(p)); setPending(p); void send(p); } catch { setError("Could not save recovery information. No request was sent."); } }
  const locked = !ready || busy || !!pending;
  return <section><h3>Stock and transfers</h3><p>These views show at most 500 stock rows and the latest 200 transfers; they are not complete reports. Expired stock is not eligible for dispatch. Missing units require follow-up.</p>
    {error && <p role="alert">{error}</p>}{pending && <div><p>A transfer request needs confirmation.</p><button disabled={busy} onClick={() => void send(pending)}>Retry transfer request</button></div>}
    <button type="button" disabled={busy} onClick={() => void load().catch(() => setError("Could not load transfers and stock."))}>Refresh stock and transfers</button>
    <h4>Recorded stock</h4><ul>{stock.map(s => <li key={`${s.receiptId}-${s.location}`}>{s.itemName} · lot {s.lot} · expires {s.expiry} · {s.location} · {s.quantity} {s.baseUnit}{s.expired ? " · expired" : ""}</li>)}</ul>
    <form onSubmit={e => { e.preventDefault(); submit(paths[0], { receiptId: Number(receipt), destination: destination.trim(), quantity: Number(quantity) }); }}>
      <label>Dispatch from central <select required value={receipt} onChange={e => setReceipt(e.target.value)}><option value="">Choose lot</option>{stock.filter(s => s.location === "central" && !s.expired).map(s => <option key={s.receiptId} value={s.receiptId}>{s.itemName} · {s.lot} · {s.quantity} {s.baseUnit}</option>)}</select></label>
      <label>Destination <input required maxLength={120} value={destination} onChange={e => setDestination(e.target.value)} /></label>
      <label>Dispatch quantity <input required type="number" min="1" max="1000000000" step="1" value={quantity} onChange={e => setQuantity(e.target.value)} /></label><button disabled={locked}>Dispatch stock</button>
    </form>
    <h4>Discrepancy follow-up</h4><p>Resolving records the investigation outcome; it does not restore missing stock.</p><ul>{discrepancies.map(d => <li key={d.id}>{d.itemName} · lot {d.lot} · {d.destination} · missing {d.missing} {d.baseUnit} · {d.resolutionNote ? `resolved: ${d.resolutionNote}` : d.owner ? `claimed by ${d.owner}: ${d.claimNote}` : "unclaimed"}
      {!d.resolutionNote && (!d.owner || d.owner === actor) && <form onSubmit={e => { e.preventDefault(); submit(paths[2], { discrepancyId: d.id, action: d.owner ? "resolve" : "claim", note: followup.trim() }); }}><label>{d.owner ? "Resolution note" : "Follow-up note"} <input required maxLength={500} value={followup} onChange={e => setFollowup(e.target.value)} /></label><button disabled={locked || !followup.trim()}>{d.owner ? "Resolve discrepancy" : "Claim discrepancy"}</button></form>}</li>)}</ul>
    <h4>Recent transfers</h4><ul>{transfers.map(t => <li key={t.dispatchId}>{t.itemName} · lot {t.lot} · {t.destination} · dispatched {t.dispatched} {t.baseUnit} · {t.received === null ? "in transit" : `received ${t.received}, missing ${t.missing}`}{t.received === null && <button disabled={locked} onClick={() => { setSelected(String(t.dispatchId)); setReceived(""); }}>Receive transfer {t.dispatchId}</button>}</li>)}</ul>
    {selected && <form onSubmit={e => { e.preventDefault(); submit(paths[1], { dispatchId: Number(selected), quantity: Number(received) }); }}><h4>Receive transfer {selected}</h4><label>Actually received <input required type="number" min="0" max="1000000000" step="1" value={received} onChange={e => setReceived(e.target.value)} /></label><button disabled={locked}>Record transfer receipt</button><button type="button" onClick={() => setSelected("")}>Close transfer</button></form>}
  </section>;
}
