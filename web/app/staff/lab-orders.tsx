"use client";

import { useEffect, useState, useRef } from "react";
import { useT } from "../i18n";
import { useSite } from "../site";
import { LabSendouts } from "./lab-sendouts";
import { useLiveReload } from "./tabs";

type Test = { code: string; name: string };
type Order = { id: number; appointmentId: number; patient: string; linkedPatient: string | null; testCode: string; department: string | null; status: string; result: string | null; orderedAt: string; collectedAt: string | null; resultedAt: string | null; rejectionId: number | null; rejectionReason: string | null; rejectionNote: string | null; rejectionOwner: string | null; rejectionOwnerName: string | null; rejectionOwnerEnabled: boolean | null };
type Pending = { actor: string; instance: string; key: string; path: string; body: Record<string, string | number> };
const storageKey = "vaidyantra.lab.recollection.pending.v1";
type Props = { actor?: string; instance: string; csrf: string; onExpired: () => void; appointmentId?: number };

// The API controls who can order, collect and result. This view never accepts a role from the browser.
export function LabOrders({ actor, instance, csrf, onExpired, appointmentId }: Props) {
  const { demo } = useSite();
  const { t } = useT();
  const [catalogue, setCatalogue] = useState<Test[]>([]);
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [departments, setDepartments] = useState<{ id: number; name: string }[]>([]);
  const [department, setDepartment] = useState("");
  const preset = useRef(false);
  const [choice, setChoice] = useState("");
  const [result, setResult] = useState<Record<number, string>>({});
  const [critical, setCritical] = useState<Record<number, boolean>>({});
  const [sampleAliases, setSampleAliases] = useState<Record<number, string>>({});
  const [reasons, setReasons] = useState<Record<number, string>>({});
  const [notes, setNotes] = useState<Record<number, string>>({});
  const [pending, setPending] = useState<Pending | null>(null);
  const [recoveryReady, setRecoveryReady] = useState(false);
  const [busy, setBusy] = useState(false);
  const [offset, setOffset] = useState(0);
  const [status, setStatus] = useState("");
  const [patient, setPatient] = useState("");
  const [appliedPatient, setAppliedPatient] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const doctor = appointmentId !== undefined;

  async function load(pageOffset = offset, requestedStatus = status, requestedPatient = appliedPatient) {
    try {
      const [catalogueResponse, orderResponse, departmentResponse] = await Promise.all([
        fetch("/api/lab/catalogue", { cache: "no-store" }),
        fetch(`/api/lab/orders?${new URLSearchParams({ ...(doctor ? { appointmentId: String(appointmentId) } : {}), offset: String(pageOffset), ...(requestedStatus ? { status: requestedStatus } : {}), ...(requestedPatient ? { patient: requestedPatient } : {}) })}`, { cache: "no-store" }),
        fetch("/api/lab/departments", { cache: "no-store" }),
      ]);
      if ([catalogueResponse, orderResponse, departmentResponse].some((response) => response.status === 401)) { onExpired(); return; }
      if (!catalogueResponse.ok || !orderResponse.ok || !departmentResponse.ok) throw new Error();
      const tests: Test[] = await catalogueResponse.json();
      setCatalogue(tests); const found: { id: number; name: string }[] = await departmentResponse.json(); setDepartments(found);
      if (!preset.current && found.length === 1) { preset.current = true; setDepartment(String(found[0].id)); } setChoice((current) => current || tests[0]?.code || ""); setOrders(await orderResponse.json()); setOffset(pageOffset); setStatus(requestedStatus); setAppliedPatient(requestedPatient); setError("");
    } catch { setError(t("Lab orders could not be loaded. Try again.")); }
  }
  useLiveReload(() => load(), true);
  useEffect(() => {
    if (!doctor) {
      try {
        const raw = sessionStorage.getItem(storageKey);
        if (raw) {
          const item = JSON.parse(raw) as Pending;
          if (!item.actor || !item.instance || !item.key || !/^\/api\/lab\/orders\/\d+\/recollection$/.test(item.path) || !item.body || typeof item.body !== "object") throw new Error();
          setPending(item);
        }
        setRecoveryReady(true);
      } catch { setError(t("Saved lab recovery information is unreadable; contact support.")); }
    }
    void load(0);
  }, [appointmentId]);

  async function sendPending(item: Pending) {
    if (item.actor !== actor || item.instance !== instance) { setError(t("Sign in as the original staff member on the original database to retry.")); return; }
    setBusy(true); setError(""); setNotice("");
    try {
      const response = await fetch(item.path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": item.instance, "Idempotency-Key": item.key }, body: JSON.stringify(item.body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) {
        if (response.status === 400 || response.status === 409) { sessionStorage.removeItem(storageKey); setPending(null); const issue = await response.json().catch(() => null); throw new Error(issue?.error ?? t("The lab action could not be completed.")); }
        throw new Error(t("Could not confirm the lab request. Retry the original request."));
      }
      sessionStorage.removeItem(storageKey); setPending(null); setNotice(t("Lab follow-up recorded.")); await load();
    } catch (failure) { setError(failure instanceof Error ? failure.message : t("Could not confirm the lab request.")); }
    finally { setBusy(false); }
  }
  function submitFollowUp(path: string, body: Record<string, string | number>) {
    if (!actor || !recoveryReady || busy || pending) return;
    const item: Pending = { actor, instance, key: crypto.randomUUID(), path, body };
    try { sessionStorage.setItem(storageKey, JSON.stringify(item)); setPending(item); void sendPending(item); }
    catch { setError(t("Could not save recovery information. No request was sent.")); }
  }
  async function send(path: string, body: unknown, success: string) {
    if (busy || pending) return;
    setBusy(true); setError(""); setNotice("");
    try {
      const response = await fetch(path, { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf, "Demo-Instance": instance }, body: JSON.stringify(body) });
      if (response.status === 401) { onExpired(); return; }
      if (!response.ok) { const issue = await response.json().catch(() => null); throw new Error(issue?.error ?? t("The lab action could not be completed.")); }
      setNotice(t(success)); await load();
    } catch (failure) { setError(failure instanceof Error ? failure.message : t("The lab action could not be completed.")); }
    finally { setBusy(false); }
  }
  async function changePage(pageOffset: number, requestedStatus = status, requestedPatient = appliedPatient) {
    if (busy) return;
    setBusy(true);
    try { await load(pageOffset, requestedStatus, requestedPatient); } finally { setBusy(false); }
  }
  const testName = (code: string) => catalogue.find((item) => item.code === code)?.name ?? code;
  return <section className="lab-orders" aria-label={t(doctor ? "Visit lab orders" : "Laboratory worklist")}>
    <div className="overview-head"><div>{doctor ? <h3>{t("Lab orders")}</h3> : <h2>{t("Laboratory worklist")}</h2>}<p className="help">{t(doctor ? "Order a test for this handed-off visit." : "Collect samples and record results in order.")}</p></div>
      <button type="button" className="secondary" disabled={busy} onClick={() => void changePage(0)}>{t("Refresh")}</button></div>
    {error && <p role="alert" className="error">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    {!doctor && pending && <div><p>{t("A lab follow-up request needs confirmation.")}</p><button type="button" disabled={busy} onClick={() => void sendPending(pending)}>{t("Retry lab request")}</button></div>}
    {!doctor && busy && <p role="status">{t("Updating worklist…")}</p>}
    {!doctor && <label>{t("Order status")} <select value={status} disabled={busy || orders === null} onChange={(event) => void changePage(0, event.target.value)}>
      <option value="">{t("All orders")}</option><option value="ordered">{t("Awaiting collection")}</option><option value="recollection">{t("Recollection reviews")}</option><option value="collected">{t("Awaiting result")}</option><option value="resulted">{t("Resulted")}</option>
    </select></label>}
    {!doctor && <form onSubmit={(event) => { event.preventDefault(); void changePage(0, status, patient.trim()); }} className="lab-search">
      <label>{t("Patient alias")}<input aria-describedby="lab-search-hint" value={patient} maxLength={100} onChange={(event) => setPatient(event.target.value)} /></label>
      <button type="submit" disabled={busy || orders === null}>{t("Search")}</button>
      <small className="help" id="lab-search-hint">{t("A permanent chart search also finds orders on linked temporary charts. Each order shows its original chart alias.")}</small>
    </form>}
    {doctor && <><div className="inline-fields"><label>{t("Test")}<select value={choice} onChange={(event) => setChoice(event.target.value)}>{catalogue.map((item) => <option key={item.code} value={item.code}>{t(item.name)}</option>)}</select></label><label>{t("Laboratory department")}<select value={department} onChange={(event) => setDepartment(event.target.value)}><option value="">{t("Unassigned laboratory")}</option>{departments.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select>{departments.length > 0 && !department && <span className="help">{t("Only technicians without a department will see this order.")}</span>}</label><button type="button" disabled={busy || !choice || orders === null} onClick={() => void send(`/api/appointments/${appointmentId}/lab-orders`, { testCode: choice, ...(department ? { departmentId: Number(department) } : {}) }, "Lab test ordered.")}>{busy ? t("Saving…") : t("Order test")}</button></div><p className="help">{t("Unassigned orders are visible to laboratory staff without a department.")}</p></>}
    {orders === null ? (!error && <p role="status">{t("Loading lab orders…")}</p>) : orders.length === 0 ? <p className="empty-state">{t(status || appliedPatient ? "No lab orders match these filters. Adjust the filters to see other orders." : "No lab orders yet. Create an order to see it here.")}</p> : <ul className="lab-order-list">{orders.map((order) => <li key={order.id}>
      <div className="lab-order-header"><div><strong>{t(testName(order.testCode))}</strong><span className="cell-meta">{order.department ?? t("Unassigned laboratory")}</span>{!doctor && <span className="cell-meta">{order.patient} · {t("Visit")} {order.appointmentId}</span>}</div><span className="lab-status">{t(order.status)}</span></div>
      {order.linkedPatient && <p className="help">Original chart: {order.patient}. Linked permanent chart: {order.linkedPatient}. The order and sample label remain on the original chart.</p>}
      <p className="help">{t("Ordered")} {new Date(order.orderedAt).toLocaleString()}{order.collectedAt ? ` · ${t("Collected")} ${new Date(order.collectedAt).toLocaleString()}` : ""}{order.resultedAt ? ` · ${t("Resulted")} ${new Date(order.resultedAt).toLocaleString()}` : ""}</p>
      {order.result && <p className="lab-result"><strong>{t("Result")}</strong><br />{order.result}</p>}
      {!doctor && order.status === "ordered" && order.rejectionId && <div><p role="status">{t("Recollection review open")} · {t(({ wrong_label: "Wrong label", wrong_container: "Wrong container", insufficient_volume: "Insufficient volume", delayed_transport: "Delayed transport", other: "Other" } as Record<string, string>)[order.rejectionReason ?? ""] ?? "Sample problem")} · {order.rejectionNote} · {t("Owner")} {order.rejectionOwnerName || order.rejectionOwner}</p><label>{t("Review note")}<textarea maxLength={500} value={notes[order.id] ?? ""} onChange={(event) => setNotes({ ...notes, [order.id]: event.target.value })} /></label>{order.rejectionOwner === actor && <button type="button" disabled={busy || !!pending || !recoveryReady || !(notes[order.id] ?? "").trim()} onClick={() => submitFollowUp(`/api/lab/orders/${order.id}/recollection`, { action: "resolve", rejectionId: order.rejectionId!, note: notes[order.id].trim() })}>{t("Complete review")}</button>}{order.rejectionOwnerEnabled === false && <button type="button" disabled={busy || !!pending || !recoveryReady || !(notes[order.id] ?? "").trim()} onClick={() => submitFollowUp(`/api/lab/orders/${order.id}/recollection`, { action: "takeover", rejectionId: order.rejectionId!, note: notes[order.id].trim() })}>{t("Take over from disabled owner")}</button>}</div>}
      {!doctor && (order.status === "ordered" || order.status === "collected") && !order.rejectionId && <div><label>{t("Sample problem")}<select value={reasons[order.id] ?? ""} onChange={(event) => setReasons({ ...reasons, [order.id]: event.target.value })}><option value="">{t("Select a problem")}</option><option value="wrong_label">{t("Wrong label")}</option><option value="wrong_container">{t("Wrong container")}</option><option value="insufficient_volume">{t("Insufficient volume")}</option><option value="delayed_transport">{t("Delayed transport")}</option><option value="other">{t("Other")}</option></select></label><label>{t("Problem note")}<textarea maxLength={500} value={notes[order.id] ?? ""} onChange={(event) => setNotes({ ...notes, [order.id]: event.target.value })} /></label><button type="button" disabled={busy || !!pending || !recoveryReady || !reasons[order.id] || !(notes[order.id] ?? "").trim()} onClick={() => submitFollowUp(`/api/lab/orders/${order.id}/recollection`, { action: "reject", reason: reasons[order.id], note: notes[order.id].trim() })}>{t("Report sample problem")}</button></div>}
      {!doctor && order.status === "ordered" && !order.rejectionId && <div><p className="help">{t(demo ? "Compare the patient alias on the sample label with this order. This synthetic check does not verify specimen identity." : "Compare the patient alias on the sample label with this order. This check does not verify specimen identity.")}</p><label>{t("Patient alias on sample")}<input maxLength={100} value={sampleAliases[order.id] ?? ""} onChange={(event) => setSampleAliases({ ...sampleAliases, [order.id]: event.target.value })} /></label><button type="button" disabled={busy || !!pending || !(sampleAliases[order.id] ?? "").trim()} onClick={() => void send(`/api/lab/orders/${order.id}/actions`, { action: "collect", patientAlias: sampleAliases[order.id] }, "Sample marked collected.")}>{t("Mark collected")}</button></div>}
      {!doctor && order.status === "collected" && <div className="lab-result-entry"><label>{t("Result")}<textarea maxLength={500} rows={3} value={result[order.id] ?? ""} onChange={(event) => setResult({ ...result, [order.id]: event.target.value })} /></label><label className="checkbox-row"><input type="checkbox" checked={critical[order.id] ?? false} onChange={(event) => setCritical({ ...critical, [order.id]: event.target.checked })} /> {t("Mark as critical (a doctor must acknowledge)")}</label><button type="button" disabled={busy || !!pending || !(result[order.id] ?? "").trim()} onClick={() => void send(`/api/lab/orders/${order.id}/actions`, { action: "result", result: result[order.id], critical: critical[order.id] ?? false }, "Result recorded.")}>{t("Record result")}</button></div>}
    </li>)}</ul>}
    {orders && <>
      <p className="help">{t("Orders can change between pages. Refresh to see the latest orders.")}</p>
      <div className="lab-pagination">
        <button type="button" className="secondary" disabled={busy || offset === 0} onClick={() => void changePage(Math.max(0, offset - 200))}>{t("Previous page")}</button>
        <span>{t("Page")} {Math.floor(offset / 200) + 1}</span>
        <button type="button" className="secondary" disabled={busy || orders.length < 200} onClick={() => void changePage(offset + 200)}>{t("Next page")}</button>
      </div>
    </>}
    {!doctor && <LabSendouts orders={orders ?? []} doctor={doctor} instance={instance} csrf={csrf} onExpired={onExpired} />}
  </section>;
}
