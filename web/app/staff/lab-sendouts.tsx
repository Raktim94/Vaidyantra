"use client";

import { useEffect, useId, useState } from "react";
import { useT } from "../i18n";
import { EmptyState, InlineError, WorklistSection } from "./worklist-ui";

type Sendout = { id: number; labOrderId: number; externalLabName: string; trackingRef: string; state: string; expectedBy: string; revision: number; overdue: boolean };
type Ack = { id: number; labOrderId: number; recordedBy: string; acknowledgedAt: string | null; overdue: boolean };
type Props = { orders: { id: number; patient: string; testCode: string; status: string }[]; doctor: boolean; instance: string; csrf: string; onExpired: () => void };

export function LabSendouts({ orders, doctor, instance, csrf, onExpired }: Props) {
  const heading = useId();
  const { t } = useT();
  const [items, setItems] = useState<Sendout[]>([]);
  const [acks, setAcks] = useState<Ack[]>([]);
  const [known, setKnown] = useState<{ orderId: number; patient: string; testCode: string; result: string; resultedBy: string }[]>([]);
  const about = (id: number) => known.find((item) => item.orderId === id);
  const [order, setOrder] = useState("");
  const [lab, setLab] = useState("");
  const [tracking, setTracking] = useState("");
  const [date, setDate] = useState("");
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  async function load() {
    try {
      const response = await fetch("/api/lab/sendouts", { cache: "no-store" });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) throw new Error();
      const data = await response.json(); setItems(data.sendouts ?? []); setAcks(data.criticalAcks ?? []); setKnown(data.orders ?? []);
    } catch { setMessage(t("Send-outs could not be loaded.")); }
  }
  // A new critical result must appear without the doctor reloading the page.
  useEffect(() => {
    void load();
    const timer = window.setInterval(() => { if (document.visibilityState === "visible") void load(); }, 30_000);
    return () => window.clearInterval(timer);
  }, []);
  async function send(path: string, body: object) {
    setBusy(true); setMessage("");
    try {
      const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance, "Idempotency-Key": crypto.randomUUID() }, body: JSON.stringify(body) });
      if (response.status === 401) { onExpired(); return; }
      if (response.status === 409) { await load(); setMessage(t("This item changed. The list has been refreshed.")); return; }
      if (!response.ok) throw new Error();
      if (path === "/api/lab/sendouts") { setOrder(""); setLab(""); setTracking(""); setDate(""); }
      await load();
    } catch { setMessage(t("The send-out action could not be completed.")); }
    finally { setBusy(false); }
  }
  const pendingAcks = acks.filter((item) => !item.acknowledgedAt).sort((a, b) => Number(b.overdue) - Number(a.overdue));
  return <WorklistSection labelledBy={heading}>
    <h3 id={heading}>{t(doctor ? "Critical results" : "Lab send-outs")}</h3>
    {message && <InlineError>{message}</InlineError>}
    {doctor ? (pendingAcks.length ? <ul>{pendingAcks.map((item) => <li key={item.id}><p>{about(item.labOrderId) && <><strong>{about(item.labOrderId)!.patient}</strong> · {about(item.labOrderId)!.testCode} · {about(item.labOrderId)!.result} · </>}{t("Lab order")} {item.labOrderId} · {t("Recorded by")} {about(item.labOrderId)?.resultedBy || item.recordedBy}</p>{item.overdue && <p>{t("Overdue after 30 minutes")}</p>}<button disabled={busy} onClick={() => void send(`/api/lab/critical-acks/${item.id}/acknowledge`, {})}>{t("Acknowledge")}</button></li>)}</ul> : <EmptyState>{t("No unacknowledged critical results.")}</EmptyState>) : <>
      <form onSubmit={(event) => { event.preventDefault(); void send("/api/lab/sendouts", { labOrderId: Number(order), externalLabName: lab, trackingRef: tracking, expectedBy: date }); }}>
        <label>{t("Lab order")}<select required value={order} onChange={(event) => setOrder(event.target.value)}><option value="">{t("Select an order")}</option>{orders.filter((item) => item.status !== "resulted").map((item) => <option key={item.id} value={item.id}>{item.patient} · {item.testCode} · #{item.id}</option>)}</select></label>
        <label>{t("External lab name")}<input required maxLength={100} value={lab} onChange={(event) => setLab(event.target.value)} /></label>
        <label>{t("Tracking reference")}<input maxLength={60} value={tracking} onChange={(event) => setTracking(event.target.value)} /></label>
        <label>{t("Expected by")}<input required type="date" min={new Date().toLocaleDateString("en-CA", { timeZone: "Asia/Kolkata" })} value={date} onChange={(event) => setDate(event.target.value)} /></label>
        <button disabled={busy || !order}>{t("Create send-out")}</button>
      </form>
      {items.length === 0 && <EmptyState>{t("No send-outs yet.")}</EmptyState>}
      {([ ["pending_dispatch", "Pending dispatch"], ["dispatched", "Dispatched"], ["result_received", "Result received"] ] as const).map(([state, label]) => {
        const group = items.filter((item) => item.state === state).sort((a, b) => Number(b.overdue) - Number(a.overdue));
        return group.length ? <div key={state}><h4>{t(label)}</h4><ul>{group.map((item) => <li key={item.id}><p>{about(item.labOrderId) && <><strong>{about(item.labOrderId)!.patient}</strong> · </>}{t("Lab order")} {item.labOrderId} · {item.externalLabName} · {item.trackingRef}</p><p>{item.overdue ? t("Overdue since") : t("Expected by")} {item.expectedBy}</p>{state !== "result_received" && <button type="button" disabled={busy} onClick={() => void send(`/api/lab/sendouts/${item.id}/${state === "pending_dispatch" ? "dispatch" : "receive"}`, { expectedRevision: item.revision })}>{t(state === "pending_dispatch" ? "Mark dispatched" : "Record result received")}</button>}</li>)}</ul></div> : null;
      })}
    </>}
  </WorklistSection>;
}
