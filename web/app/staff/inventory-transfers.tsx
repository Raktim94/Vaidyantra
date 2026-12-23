"use client";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { useLiveReload } from "./tabs";
import { useDirectory } from "./directory";
type Stock = { receiptId: number; itemName: string; baseUnit: string; lot: string; expiry: string; location: string; quantity: number; expired: boolean; quarantined?: boolean };
type Transfer = { dispatchId: number; receiptId: number; itemName: string; baseUnit: string; lot: string; destination: string; dispatched: number; received: number | null; missing: number | null };
type Discrepancy = { id: number; dispatchId: number; itemName: string; lot: string; destination: string; missing: number; baseUnit: string; owner: string | null; ownerEnabled: boolean | null; claimNote: string | null; resolutionNote: string | null };
type Pending = { actor: string; instance: string; key: string; path: string; body: Record<string, string | number> };
const storageKey = "vaidyantra.inventory.transfer.pending.v1";
const paths = ["/api/inventory/dispatches", "/api/inventory/transfer-receipts", "/api/inventory/discrepancy-events"];
export function InventoryTransfers({ actor, instance, csrf, canWrite, onExpired }: { actor: string; instance: string; csrf: string; canWrite: boolean; onExpired: () => void }) {
  const { t: tr } = useT();
  const [message, setMessage] = useState("");
  const [discrepancies, setDiscrepancies] = useState<Discrepancy[]>([]), [followup, setFollowup] = useState<Record<number, string>>({});
  const { nameOf } = useDirectory();
  const [stock, setStock] = useState<Stock[]>([]), [stockMore, setStockMore] = useState(false), [transfers, setTransfers] = useState<Transfer[]>([]), [error, setError] = useState(""), [busy, setBusy] = useState(false), [ready, setReady] = useState(false), [pending, setPending] = useState<Pending | null>(null);
  const [receipt, setReceipt] = useState(""), [destination, setDestination] = useState(""), [quantity, setQuantity] = useState(""), [selected, setSelected] = useState(""), [received, setReceived] = useState("");
  async function load() { const [s, t, d] = await Promise.all([fetch("/api/inventory/stock", { cache: "no-store" }), fetch("/api/inventory/transfers", { cache: "no-store" }), fetch("/api/inventory/discrepancies", { cache: "no-store" })]); if (!s.ok || !t.ok || !d.ok) throw new Error("Could not load transfers and stock."); const page = await s.json() as { lines: Stock[]; hasMore: boolean }; setStock(page.lines); setStockMore(page.hasMore); setTransfers(await t.json()); setDiscrepancies(await d.json()); }
  useLiveReload(load);
  async function loadMoreStock() { const last = stock[stock.length - 1]; if (!last || busy) return; setBusy(true); try { const query = new URLSearchParams({ afterReceiptId: String(last.receiptId), afterLocation: last.location }); const response = await fetch(`/api/inventory/stock?${query}`, { cache: "no-store" }); if (!response.ok) throw new Error(); const page = await response.json() as { lines: Stock[]; hasMore: boolean }; setStock(current => [...current, ...page.lines]); setStockMore(page.hasMore); } catch { setError("Could not load more stock."); } finally { setBusy(false); } }
  useEffect(() => { try { const raw = sessionStorage.getItem(storageKey); if (raw) { const p = JSON.parse(raw) as Pending; if (!p.actor || !p.instance || !p.key || !paths.includes(p.path) || !p.body || typeof p.body !== "object") throw new Error(); setPending(p); } setReady(true); } catch { setError("Saved transfer recovery information is unreadable; contact support."); } void load().catch(() => setError("Could not load transfers and stock.")); }, []);
  async function send(p: Pending, first = false) {
    if (p.actor !== actor || p.instance !== instance) { setError("Sign in as the original staff member on the original database to retry."); return; }
    setBusy(true); setError(""); setMessage("");
    try { const r = await fetch(p.path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": p.instance, "Idempotency-Key": p.key }, body: JSON.stringify(p.body) });
      if (r.status === 401) { onExpired(); return; }
      if (!r.ok) { if (r.status === 400 || (r.status === 409 && p.path === paths[2]) || (first && (r.status === 409 || r.status === 422))) { sessionStorage.removeItem(storageKey); setPending(null); const data = await r.json().catch(() => ({})); throw new Error(data.error || "Request rejected; review details."); } throw new Error("Could not confirm the transfer. Retry the original request or contact support."); }
      sessionStorage.removeItem(storageKey); setPending(null); setSelected("");
      // A second press must not send the same stock again.
      if (p.path === paths[0]) { setReceipt(""); setDestination(""); setQuantity(""); }
      if (p.path === paths[2]) setFollowup((current) => ({ ...current, [Number(p.body.discrepancyId)]: "" }));
      await load(); setMessage(tr("Transfer record saved."));
    } catch (e) { setError(e instanceof Error ? e.message : "Could not confirm the transfer."); } finally { setBusy(false); }
  }
  function submit(path: string, body: Record<string, string | number>) { if (!ready || busy || pending) return; const p = { actor, instance, key: crypto.randomUUID(), path, body }; try { sessionStorage.setItem(storageKey, JSON.stringify(p)); setPending(p); void send(p, true); } catch { setError("Could not save recovery information. No request was sent."); } }
  const locked = !ready || busy || !!pending;
  return <WorklistSection><h3>{tr("Stock and transfers")}</h3><p>{tr("Stock is paged and can change between pages; refresh to start again. Transfers show the latest 200 records. Expired stock is not eligible for dispatch. Missing units require follow-up.")}</p>
    {canWrite && pending && <div><p>{tr("A transfer request needs confirmation.")}</p><button disabled={busy} onClick={() => void send(pending)}>{tr("Retry transfer request")}</button></div>}
    <button className="secondary" type="button" disabled={busy} onClick={() => void load().catch(() => setError("Could not load transfers and stock."))}>{tr("Refresh stock and transfers")}</button>
    <h4>{tr("Recorded stock")}</h4>{!error && stock.length === 0 && <EmptyState>{canWrite ? tr("Inspect a receipt to add accepted stock.") : tr("Check back after stores updates the records.")}</EmptyState>}
    <ul>{stock.map(s => <li key={`${s.receiptId}-${s.location}`}>{s.itemName} · {tr("lot")} {s.lot} · {tr("expires")} {s.expiry} · {tr(s.location)} · {s.quantity} {s.baseUnit}{s.expired ? " · " + tr("expired") : ""}{s.quarantined ? " · " + tr("quarantined, not for dispatch") : ""}</li>)}</ul>{stockMore && <button className="secondary" type="button" disabled={busy} onClick={() => void loadMoreStock()}>{tr("Load more stock")}</button>}
    {canWrite && <form onSubmit={e => { e.preventDefault(); submit(paths[0], { receiptId: Number(receipt), destination: destination.trim(), quantity: Number(quantity) }); }}>
      <label>{tr("Dispatch from central")} <select required value={receipt} onChange={e => setReceipt(e.target.value)}><option value="">{tr("Choose lot")}</option>{stock.filter(s => s.location === "central" && !s.expired && !s.quarantined).map(s => <option key={s.receiptId} value={s.receiptId}>{s.itemName} · {s.lot} · {s.quantity} {s.baseUnit}</option>)}</select></label>
      <label>{tr("Destination")} <input required maxLength={120} value={destination} onChange={e => setDestination(e.target.value)} /></label>
      <label>{tr("Dispatch quantity")} <input required type="number" inputMode="numeric" min="1" max="1000000000" step="1" value={quantity} onChange={e => setQuantity(e.target.value)} /></label><button disabled={locked}>{tr("Dispatch stock")}</button>
    </form>}
    <h4>{tr("Discrepancy follow-up")}</h4><p>{tr("Resolving records the investigation outcome; it does not restore missing stock.")}</p>{!error && discrepancies.length === 0 && <EmptyState>{tr("Check here after a short delivery to follow up on missing units.")}</EmptyState>}
    <ul>{discrepancies.map(d => <li key={d.id}>{d.itemName} · {tr("lot")} {d.lot} · {d.destination} · {tr("missing")} {d.missing} {d.baseUnit} · {d.resolutionNote ? tr("resolved: {note}", { note: d.resolutionNote }) : d.owner ? tr("claimed by {owner}: {note}", { owner: nameOf(d.owner), note: d.claimNote ?? "" }) : tr("unclaimed")}
      {canWrite && !d.resolutionNote && (!d.owner || d.owner === actor || d.ownerEnabled === false) && <form onSubmit={e => { e.preventDefault(); submit(paths[2], { discrepancyId: d.id, action: !d.owner ? "claim" : d.owner === actor ? "resolve" : "reclaim", note: (followup[d.id] ?? "").trim() }); }}><label>{d.owner === actor ? tr("Resolution note") : tr("Follow-up note")} <input required maxLength={500} value={followup[d.id] ?? ""} onChange={e => setFollowup({ ...followup, [d.id]: e.target.value })} /></label><button disabled={locked || !(followup[d.id] ?? "").trim()}>{!d.owner ? tr("Claim discrepancy") : d.owner === actor ? tr("Resolve discrepancy") : tr("Take over from disabled owner")}</button></form>}</li>)}</ul>
    <h4>{tr("Recent transfers")}</h4>{!error && transfers.length === 0 && <EmptyState>{canWrite ? tr("Dispatch stock to start a transfer.") : tr("Check back after stores updates the records.")}</EmptyState>}
    <ul>{transfers.map(t => <li key={t.dispatchId}>{t.itemName} · {tr("lot")} {t.lot} · {t.destination} · {tr("dispatched")} {t.dispatched} {t.baseUnit} · {t.received === null ? tr("in transit") : tr("received {r}, missing {m}", { r: t.received, m: t.missing ?? 0 })}{canWrite && t.received === null && <button disabled={locked} onClick={() => { setSelected(String(t.dispatchId)); setReceived(""); }}>{tr("Receive transfer")} {t.dispatchId}</button>}</li>)}</ul>
    {canWrite && selected && <form onSubmit={e => { e.preventDefault(); submit(paths[1], { dispatchId: Number(selected), quantity: Number(received) }); }}><h4>{tr("Receive transfer")} {selected}</h4><label>{tr("Actually received")} <input required type="number" inputMode="numeric" min="0" max="1000000000" step="1" value={received} onChange={e => setReceived(e.target.value)} /></label><button disabled={locked}>{tr("Record transfer receipt")}</button><button className="secondary" type="button" onClick={() => setSelected("")}>{tr("Close transfer")}</button></form>}
    <Feedback error={tr(error)} message={message} />
  </WorklistSection>;
}
