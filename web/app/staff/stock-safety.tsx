"use client";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";

import { useEffect, useState } from "react";
import { useT } from "../i18n";
import { useLiveReload } from "./tabs";

type Batch = { receiptId: number; itemName: string; baseUnit: string; lot: string; expiry: string; quantity: number; central: number; quarantined: boolean };

type Pending = Pick<Batch, "itemName" | "baseUnit" | "lot" | "quantity"> & { id: number; reason: string; note: string; canApprove: boolean };
const reasons: Record<string, string> = { expired: "Expired", damaged: "Damaged", recalled: "Recalled", cold_chain: "Cold chain", other: "Other" };
const writeoffs = "/api/inventory/writeoffs";

export function StockSafety({ instance, csrf, canWrite, onExpired }: { instance: string; csrf: string; canWrite: boolean; onExpired: () => void }) {
  const { t } = useT();
  const [message, setMessage] = useState("");
  const [days, setDays] = useState("30");
  const [batches, setBatches] = useState<Batch[]>([]);
  const [selected, setSelected] = useState<number | null>(null);
  const [writingOff, setWritingOff] = useState<number | null>(null);
  const [pending, setPending] = useState<Pending[]>([]);
  const [kind, setKind] = useState("recall");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [loaded, setLoaded] = useState(false);
  async function load(windowDays: string) {
    setBusy(true); setError(""); setMessage(""); setLoaded(false);
    try {
      const response = await fetch(`/api/inventory/expiring?days=${encodeURIComponent(windowDays)}`, { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      setBatches(await response.json()); setLoaded(true);
      if (canWrite) {
        const requests = await fetch(writeoffs, { cache: "no-store" });
        if (!requests.ok) { setPending([]); setError("Could not load write-off requests."); return; }
        setPending(await requests.json());
      }
    } catch { setError("Could not load expiring batches."); }
    finally { setBusy(false); }
  }
  useEffect(() => { void load("30"); }, []);
  useLiveReload(() => load(days));
  async function saveWriteoff(path: string, body: object) {
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch(path, {
        method: "POST",
        headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": crypto.randomUUID() },
        body: JSON.stringify(body)
      });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "The change could not be saved.");
      setWritingOff(null);
      await load(days); setMessage(t("Stock update saved."));
    } catch (e) { setError(e instanceof Error ? e.message : "Could not save write-off."); }
    finally { setBusy(false); }
  }
  async function submit(batch: Batch) {
    setBusy(true); setError(""); setMessage("");
    try {
      const response = await fetch("/api/inventory/quarantine-events", { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify({ receiptId: batch.receiptId, kind: batch.quarantined ? "released" : kind, note }) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error((await response.json().catch(() => null))?.error ?? "The change could not be saved.");
      setSelected(null); setNote(""); await load(days); setMessage(t("Stock update saved."));
    } catch (e) { setError(e instanceof Error ? e.message : "Could not save quarantine event."); } finally { setBusy(false); }
  }
  return <WorklistSection>
    <h2>{t("Stock safety")}</h2>
    <p>{t("Physical quantities include stock in transit and wards and are not usable balances. Up to 200 batches are shown.")}</p>
    <p>{t("Quarantined batches and expired central stock are included regardless of the expiry window.")}</p>
    <form onSubmit={e => { e.preventDefault(); void load(days); }}>
      <label>{t("Expiring within days")} <input type="number" inputMode="numeric" min="0" max="3650" step="1" required value={days} onChange={e => setDays(e.target.value)} /></label>
      <button disabled={busy}>{t("Show expiring batches")}</button>
    </form>
    {pending.length > 0 && <WorklistSection>
      <h3>{t("Awaiting approval")}</h3>
      <ul>{pending.map(q => <li key={q.id}>
        {q.itemName} · {t("lot")} {q.lot} · {q.quantity} {q.baseUnit} · {t(reasons[q.reason])} {q.note}
        {!q.canApprove && <span className="help">{t("Another stores manager must approve this.")}</span>}
        {q.canApprove && <button type="button" disabled={busy} onClick={() => void saveWriteoff(`${writeoffs}/${q.id}/approve`, {})}>{t("Approve")}</button>}
      </li>)}</ul>
    </WorklistSection>}
    {loaded && batches.length === 0 && <EmptyState>{t("Increase the expiry window to check for more batches.")}</EmptyState>}
    <ul>{batches.map(b => <li key={b.receiptId}>
      {b.itemName} · {t("lot")} {b.lot} · {t("expires")} {b.expiry} · {b.quantity} {b.baseUnit} · {b.quarantined ? t("Quarantined") : t("Not quarantined")}
      {canWrite && <button type="button" className={writingOff === b.receiptId || selected === b.receiptId ? "secondary" : undefined} disabled={busy} onClick={() => { setWritingOff(null); setSelected(b.receiptId); setNote(""); }}>{b.quarantined ? t("Release") : t("Quarantine")}</button>}
      {canWrite && <button type="button" className="secondary" disabled={busy || b.central <= 0} onClick={() => { setSelected(null); setWritingOff(b.receiptId); }}>{t("Write off")}</button>}
      {writingOff === b.receiptId && <form onSubmit={e => {
        e.preventDefault();
        const data = new FormData(e.currentTarget);
        void saveWriteoff(writeoffs, { receiptId: b.receiptId, quantity: Number(data.get("quantity")), reason: data.get("reason"), note: data.get("note") });
      }}>
        <p>{t("Accepted in central stores")} · {b.central} {b.baseUnit}</p>
        <label>{t("Quantity")} <input name="quantity" type="number" inputMode="numeric" min="1" max={b.central} required /></label>
        <label>{t("Reason")} <select name="reason" required defaultValue="">
          <option value="">{t("Choose a reason")}</option>
          {Object.entries(reasons).map(([key, label]) => <option key={key} value={key}>{t(label)}</option>)}
        </select></label>
        <label>{t("Note")} <input name="note" maxLength={300} /></label>
        <button disabled={busy}>{t("Request write-off")}</button>
        <button type="button" className="secondary" disabled={busy} onClick={() => setWritingOff(null)}>{t("Cancel")}</button>
      </form>}
      {selected === b.receiptId && <form onSubmit={e => { e.preventDefault(); void submit(b); }}>
        {!b.quarantined && <label>{t("Reason")} <select value={kind} onChange={e => setKind(e.target.value)}><option value="recall">{t("Recall")}</option><option value="cold_chain_exception">{t("Cold chain exception")}</option></select></label>}
        <label>{t("Note")} <input required maxLength={300} value={note} onChange={e => setNote(e.target.value)} /></label>
        <button disabled={busy}>{b.quarantined ? t("Confirm release") : t("Confirm quarantine")}</button>
        <button type="button" className="secondary" disabled={busy} onClick={() => setSelected(null)}>{t("Cancel")}</button>
      </form>}
    </li>)}</ul>
    <Feedback error={t(error)} message={message} />
  </WorklistSection>;
}
