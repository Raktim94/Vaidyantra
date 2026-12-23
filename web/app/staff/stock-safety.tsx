"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";

type Batch = { receiptId: number; itemName: string; baseUnit: string; lot: string; expiry: string; quantity: number };

export function StockSafety() {
  const { t } = useT();
  const [days, setDays] = useState("30");
  const [batches, setBatches] = useState<Batch[]>([]);
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);
  async function load(windowDays: string) {
    setError(""); setLoaded(false);
    try {
      const response = await fetch(`/api/inventory/expiring?days=${encodeURIComponent(windowDays)}`, { cache: "no-store" });
      if (!response.ok) throw new Error();
      setBatches(await response.json()); setLoaded(true);
    } catch { setError("Could not load expiring batches."); }
  }
  useEffect(() => { void load("30"); }, []);
  return <section>
    <h2>{t("Stock safety")}</h2>
    <p>{t("Physical quantities include stock in transit and wards and are not usable balances. Up to 200 batches are shown.")}</p>
    <form onSubmit={e => { e.preventDefault(); void load(days); }}>
      <label>{t("Expiring within days")} <input type="number" min="0" max="3650" step="1" required value={days} onChange={e => setDays(e.target.value)} /></label>
      <button>{t("Show expiring batches")}</button>
    </form>
    {error && <p role="alert">{t(error)}</p>}
    {loaded && batches.length === 0 && <p>{t("No batches expire within this period.")}</p>}
    <ul>{batches.map(b => <li key={b.receiptId}>{b.itemName} · {t("lot")} {b.lot} · {t("expires")} {b.expiry} · {b.quantity} {b.baseUnit}</li>)}</ul>
  </section>;
}
