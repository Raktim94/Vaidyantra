"use client";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { InventoryReceipts } from "./inventory-receipts";
import { InventoryTransfers } from "./inventory-transfers";

type Item = { id: number; name: string; form: string; strength: string; baseUnit: string };
type Pending = { actor: string; instance: string; key: string; item: Omit<Item, "id"> };
const storageKey = "vaidyantra.inventory.item.pending.v1";
import { CatalogueImport } from "./catalogue-import";
import { useSite } from "../site";
import { useLiveReload } from "./tabs";

export function Inventory({ actor, instance, csrf, canWrite, onExpired }: { actor: string; instance: string; csrf: string; canWrite: boolean; onExpired: () => void }) {
  const { demo } = useSite();
  const { t } = useT();
  const [message, setMessage] = useState("");
  const [items, setItems] = useState<Item[]>([]), [error, setError] = useState(""), [busy, setBusy] = useState(false);
  const [pending, setPending] = useState<Pending | null>(null), [ready, setReady] = useState(false);
  const [name, setName] = useState(""), [form, setForm] = useState(""), [strength, setStrength] = useState(""), [unit, setUnit] = useState("");
  async function load() { const r = await fetch("/api/inventory/items", { cache: "no-store" }); if (!r.ok) throw new Error("Could not load catalogue."); setItems(await r.json()); }
  useLiveReload(load);
  useEffect(() => { try { const raw = sessionStorage.getItem(storageKey); if (raw) { const p = JSON.parse(raw) as Pending; if (!p.actor || !p.instance || !p.key || !p.item?.name || !p.item.form || !p.item.strength || !p.item.baseUnit) throw new Error(); setPending(p); } setReady(true); } catch { setError("Saved recovery information is unreadable; contact support."); } void load().catch(() => setError("Could not load catalogue.")); }, []);
  async function send(p: Pending, first = false) {
    if (p.actor !== actor || p.instance !== instance) { setError("Sign in as the original staff member on the original database to retry."); return; }
    setBusy(true); setError(""); setMessage("");
    try { const r = await fetch("/api/inventory/items", { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": p.instance, "Idempotency-Key": p.key }, body: JSON.stringify(p.item) });
      if (r.status === 401) { onExpired(); return; }
      if (!r.ok) {
        if (r.status === 400 || (first && (r.status === 409 || r.status === 422))) { sessionStorage.removeItem(storageKey); setPending(null); const data = await r.json().catch(() => ({})); throw new Error(data.error || "The item was not accepted."); }
        throw new Error("Could not confirm the item. Retry the original request or contact support.");
      }
      sessionStorage.removeItem(storageKey); setPending(null); setName(""); setForm(""); setStrength(""); setUnit(""); await load(); setMessage(t("Catalogue item saved."));
    } catch (e) { setError(e instanceof Error ? e.message : "Could not confirm the item."); } finally { setBusy(false); }
  }
  function create() { if (!ready || pending || busy) return; const p: Pending = { actor, instance, key: crypto.randomUUID(), item: { name: name.trim(), form: form.trim(), strength: strength.trim(), baseUnit: unit.trim() } }; try { sessionStorage.setItem(storageKey, JSON.stringify(p)); setPending(p); void send(p, true); } catch { setError("Could not save recovery information. No request was sent."); } }
  return <WorklistSection><h2>{demo ? t("Synthetic inventory catalogue") : t("Inventory catalogue")}</h2><p>{demo ? t("Catalogue entries identify items; approval and physical inspection are separate stores actions. This synthetic workflow is not clinical validation.") : t("Catalogue entries identify items; approval and physical inspection are separate stores actions.")}</p>
    {canWrite && pending && <div><p>{t("An item request needs confirmation.")}</p><button disabled={busy} onClick={() => void send(pending)}>{t("Retry original request")}</button></div>}
    {canWrite && <form onSubmit={e => { e.preventDefault(); create(); }}>
      <label>{t("Name")} <input required maxLength={160} value={name} onChange={e => setName(e.target.value)} /></label>
      <label>{t("Form")} <input required maxLength={80} value={form} onChange={e => setForm(e.target.value)} /></label>
      <label>{t("Strength")} <input required maxLength={80} value={strength} onChange={e => setStrength(e.target.value)} /></label>
      <label>{t("Base unit")} <input required maxLength={40} value={unit} onChange={e => setUnit(e.target.value)} /></label>
      <button disabled={!ready || busy || !!pending || !name.trim() || !form.trim() || !strength.trim() || !unit.trim()}>{t("Add item")}</button>
    </form>}
    <Feedback error={t(error)} message={message} />
    {!error && items.length === 0 && <EmptyState>{canWrite ? t("Add an item to start the catalogue.") : t("Check back after stores updates the records.")}</EmptyState>}
    <ul>{items.map(i => <li key={i.id}>{i.name} · {i.strength} · {i.form} · {i.baseUnit}</li>)}</ul>
    {canWrite && <CatalogueImport instance={instance} csrf={csrf} onExpired={() => setError(t("Your staff session expired. Refresh after signing in."))} onImported={() => void load().catch(() => setError("Could not load catalogue."))} />}
    <InventoryReceipts onExpired={onExpired} actor={actor} instance={instance} csrf={csrf} items={items} canWrite={canWrite} />
    <InventoryTransfers onExpired={onExpired} actor={actor} instance={instance} csrf={csrf} canWrite={canWrite} />
  </WorklistSection>;
}
