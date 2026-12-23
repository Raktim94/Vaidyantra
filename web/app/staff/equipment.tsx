"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { EmptyState, Feedback, WorklistSection } from "./worklist-ui";
import { useLiveReload } from "./tabs";
import { useSite } from "../site";

const utilities = { power: "Power", water: "Water", oxygen: "Oxygen", network: "Network", hvac: "HVAC" };
const states = { needs_check: "Needs check", out_of_service: "Out of service", ready: "Ready" };
type RecordRef = { id: number; revision: number; location: string };
type Asset = RecordRef & { assetTag: string; name: string; state: keyof typeof states; needsOtherChecker: boolean };
type Outage = RecordRef & { utility: keyof typeof utilities; startedAt: string; impact: string };
type Board = { equipment: Asset[]; outages: Outage[] };
type Props = { manager: boolean; instance: string; csrf: string; onExpired: () => void };

export function Equipment({ manager, instance, csrf, onExpired }: Props) {
  const { demo } = useSite();
  const { t } = useT();
  const [board, setBoard] = useState<Board | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  async function load() {
    const response = await fetch("/api/equipment", { cache: "no-store" });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) throw new Error(t("Could not load equipment and outages."));
    const data: unknown = await response.json();
    if (!data || typeof data !== "object" || Array.isArray(data) ||
        !Array.isArray((data as Board).equipment) || !Array.isArray((data as Board).outages)) {
      throw new Error(t("Could not load equipment and outages."));
    }
    setBoard(data as Board);
  }

  async function refresh() {
    setBusy(true);
    setError("");
    setMessage("");
    try { await load(); }
    catch { setError(t("Could not load equipment and outages.")); }
    finally { setBusy(false); }
  }
  useEffect(() => { void refresh(); }, []); // eslint-disable-line react-hooks/exhaustive-deps
  useLiveReload(load, true);

  async function submit(event: FormEvent<HTMLFormElement>, path: string, revision?: number) {
    event.preventDefault();
    const form = event.currentTarget;
    const body = JSON.stringify({ ...Object.fromEntries(new FormData(form)), expectedRevision: revision });
    const headers: Record<string, string> = { "Content-Type": "application/json", "Demo-Instance": instance, "X-CSRF-Token": csrf };
    if (!revision) {
      form.dataset.key ??= crypto.randomUUID();
      headers["Idempotency-Key"] = form.dataset.key;
    }
    setBusy(true);
    setError("");
    setMessage("");
    try {
      const response = await fetch(path, { method: "POST", headers, body });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        const data: unknown = await response.json().catch(() => null);
        const detail = data && typeof data === "object" && "error" in data && typeof data.error === "string"
          ? data.error : "Could not save. Refresh and try again.";
        setError(t(detail));
        return;
      }
      delete form.dataset.key;
      form.reset();
      setMessage(t("Saved."));
      try { await load(); }
      catch { setError(t("Saved. Refresh to load the latest records.")); }
    } catch { setError(t("Could not confirm the save. Retry or refresh.")); }
    finally { setBusy(false); }
  }

  return <WorklistSection>
    <h2>{t("Open outages")}</h2>
    <button type="button" disabled={busy} onClick={() => void refresh()}>{t("Refresh equipment and outages")}</button>
    <Feedback error={error} message={message} />
    {board && !board.outages.length && <EmptyState>{t("No open outages.")}</EmptyState>}
    <ul>{board?.outages.map(o => <li key={o.id}>
      <p><strong>{t(utilities[o.utility])} · {o.location}</strong> {t("since")} <time dateTime={o.startedAt}>{new Date(o.startedAt).toLocaleString()}</time></p>
      <p>{o.impact}</p>
      {manager && <form onSubmit={e => submit(e, `/api/utility-outages/${o.id}/resolve`, o.revision)}>
        <label>{t("Resolution note")}<input name="note" required maxLength={300} disabled={busy} /></label>
        <button disabled={busy}>{t("Resolve outage")}</button>
      </form>}
    </li>)}</ul>
    <h3>{t("Report an outage")}</h3>
    <form onChange={e => { delete e.currentTarget.dataset.key; }} onSubmit={e => submit(e, "/api/utility-outages")}>
      <label>{t("Utility")}<select name="utility" required disabled={busy}><option value="">{t("Choose a utility")}</option>{Object.entries(utilities).map(([key, label]) =>
        <option key={key} value={key}>{t(label)}</option>)}</select></label>
      <label>{t("Outage location")}<input name="location" required maxLength={60} disabled={busy} /></label>
      <label>{t("Impact")}<input name="impact" required maxLength={300} disabled={busy} /></label>
      <button disabled={busy}>{t("Report outage")}</button>
    </form>
    <h2>{t("Equipment readiness")}</h2>
    {board && !board.equipment.length && <EmptyState>{t("No equipment registered.")}</EmptyState>}
    <ul>{board?.equipment.map(item => <li key={item.id}>
      <p><strong>{item.assetTag} · {item.name}</strong> · {item.location} · {t(states[item.state])}</p>
      {item.needsOtherChecker && <p>{t("Another staff member must record the passing check.")}</p>}
      {item.state === "out_of_service" && !manager ? <p>{t("Checks are unavailable until an administrator releases this asset.")}</p> :
        <form key={item.revision} onSubmit={e => submit(e, `/api/equipment/${item.id}/actions`, item.revision)}>
          <label>{t("Equipment action")}<select name="action" required defaultValue="" disabled={busy}>
            <option value="" disabled>{t("Choose an action")}</option>
            {item.state === "out_of_service" ? <option value="returned_to_service">{t("Release for inspection")}</option> : <>
              {!item.needsOtherChecker && <option value="check_passed">{t("Check passed")}</option>}
              <option value="check_failed">{t("Check failed")}</option>
              {manager && <option value="taken_out_of_service">{t("Take out of service")}</option>}
            </>}
          </select></label>
          <label>{t("Equipment note (optional)")}<input name="note" maxLength={300} disabled={busy} /></label>
          <button disabled={busy}>{t("Record action")}</button>
        </form>}
    </li>)}</ul>
    {manager && <>
      <h3>{t("Register equipment")}</h3>
      <form onChange={e => { delete e.currentTarget.dataset.key; }} onSubmit={e => submit(e, "/api/equipment")}>
        <label>{t(demo ? "Synthetic asset tag" : "Asset tag")}<input name="assetTag" required maxLength={40} disabled={busy} /></label>
        <label>{t("Equipment name")}<input name="name" required maxLength={100} disabled={busy} /></label>
        <label>{t("Equipment location")}<input name="location" required maxLength={60} disabled={busy} /></label>
        <button disabled={busy}>{t("Add equipment")}</button>
      </form>
    </>}
  </WorklistSection>;
}
