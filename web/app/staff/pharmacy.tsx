"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useT } from "../i18n";

type Item = { id: number; name: string; form: string; strength: string; baseUnit: string };

// The stores-approved catalogue is informational: it does not establish that an
// item is a medication, is in stock, or is appropriate to dispense.
export function Pharmacy({ onExpired }: { onExpired: () => void }) {
  const { t } = useT();
  const [query, setQuery] = useState("");
  const [items, setItems] = useState<Item[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function load(search: string) {
    setBusy(true); setError("");
    try {
      const response = await fetch(`/api/pharmacy/catalogue?query=${encodeURIComponent(search.trim())}`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      setItems(await response.json());
    } catch { setError(t("The catalogue could not be loaded. Try again.")); }
    finally { setBusy(false); }
  }
  useEffect(() => { void load(""); }, []);
  function search(event: FormEvent) { event.preventDefault(); void load(query); }
  return <section className="pharmacy" aria-labelledby="pharmacy-heading">
    <div className="overview-head"><div><h2 id="pharmacy-heading">{t("Pharmacy catalogue")}</h2><p>{t("Find items approved by stores.")}</p></div><button type="button" className="secondary" disabled={busy} onClick={() => void load(query)}>{t("Refresh")}</button></div>
    <p className="help">{t("Catalogue approval does not confirm stock availability, suitability, or clinical approval. Prescribing and dispensing are not available yet.")}</p>
    <p className="help">{t("Search by item name, form, or strength.")}</p>
    <form className="pharmacy-search" onSubmit={search}><label>{t("Search catalogue")}<input value={query} maxLength={120} onChange={(event) => setQuery(event.target.value)} /></label><button disabled={busy}>{busy ? t("Searching…") : t("Search")}</button></form>
    {error && <p role="alert" className="error">{error}</p>}
    {busy && !items && <p role="status">{t("Loading catalogue…")}</p>}
    {items && (items.length === 0 ? <p className="empty-state">{t("No approved catalogue items match this search.")}</p> : <ul className="pharmacy-list">{items.map((item) => <li key={item.id}><strong>{item.name}</strong><span>{item.strength} · {item.form} · {item.baseUnit}</span></li>)}</ul>)}
    {items?.length === 100 && <p className="help">{t("Showing the first 100 matches. Refine your search to see more.")}</p>}
  </section>;
}
