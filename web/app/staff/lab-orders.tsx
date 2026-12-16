"use client";

import { useEffect, useState } from "react";
import { useT } from "../i18n";

type Test = { code: string; name: string };
type Order = { id: number; appointmentId: number; patient: string; testCode: string; department: string | null; status: string; result: string | null; orderedAt: string; collectedAt: string | null; resultedAt: string | null };
type Props = { instance: string; csrf: string; onExpired: () => void; appointmentId?: number };

// The API controls who can order, collect and result. This view never accepts a role from the browser.
export function LabOrders({ instance, csrf, onExpired, appointmentId }: Props) {
  const { t } = useT();
  const [catalogue, setCatalogue] = useState<Test[]>([]);
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [departments, setDepartments] = useState<{ id: number; name: string }[]>([]);
  const [department, setDepartment] = useState("");
  const [choice, setChoice] = useState("");
  const [result, setResult] = useState<Record<number, string>>({});
  const [sampleAliases, setSampleAliases] = useState<Record<number, string>>({});
  const [busy, setBusy] = useState(false);
  const [offset, setOffset] = useState(0);
  const [status, setStatus] = useState("");
  const [patient, setPatient] = useState("");
  const [appliedPatient, setAppliedPatient] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const doctor = appointmentId !== undefined;

  async function load(pageOffset = offset, requestedStatus = status, requestedPatient = appliedPatient) {
    setError("");
    try {
      const [catalogueResponse, orderResponse, departmentResponse] = await Promise.all([
        fetch("/api/lab/catalogue", { cache: "no-store" }),
        fetch(`/api/lab/orders?${new URLSearchParams({ ...(doctor ? { appointmentId: String(appointmentId) } : {}), offset: String(pageOffset), ...(requestedStatus ? { status: requestedStatus } : {}), ...(requestedPatient ? { patient: requestedPatient } : {}) })}`, { cache: "no-store" }),
        fetch("/api/lab/departments", { cache: "no-store" }),
      ]);
      if ([catalogueResponse, orderResponse, departmentResponse].some((response) => response.status === 401)) { onExpired(); return; }
      if (!catalogueResponse.ok || !orderResponse.ok || !departmentResponse.ok) throw new Error();
      const tests: Test[] = await catalogueResponse.json();
      setCatalogue(tests); setDepartments(await departmentResponse.json()); setChoice((current) => current || tests[0]?.code || ""); setOrders(await orderResponse.json()); setOffset(pageOffset); setStatus(requestedStatus); setAppliedPatient(requestedPatient);
    } catch { setError(t("Lab orders could not be loaded. Try again.")); }
  }
  useEffect(() => { void load(0); }, [appointmentId]);

  async function send(path: string, body: unknown, success: string) {
    if (busy) return;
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
    <div className="overview-head"><div><h3>{t(doctor ? "Lab orders" : "Laboratory worklist")}</h3><p className="help">{t(doctor ? "Order a test for this handed-off visit." : "Collect samples and record results in order.")}</p></div>
      <button type="button" className="secondary" disabled={busy} onClick={() => void changePage(0)}>{t("Refresh")}</button></div>
    {error && <p role="alert" className="error">{error}</p>}
    {notice && <p role="status">{notice}</p>}
    {!doctor && busy && <p role="status">{t("Updating worklist…")}</p>}
    {!doctor && <label>{t("Order status")} <select value={status} disabled={busy || orders === null} onChange={(event) => void changePage(0, event.target.value)}>
      <option value="">{t("All orders")}</option><option value="ordered">{t("Awaiting collection")}</option><option value="collected">{t("Awaiting result")}</option><option value="resulted">{t("Resulted")}</option>
    </select></label>}
    {!doctor && <form onSubmit={(event) => { event.preventDefault(); void changePage(0, status, patient.trim()); }} className="inline-fields">
      <label>{t("Patient alias")}<input value={patient} maxLength={100} onChange={(event) => setPatient(event.target.value)} /></label>
      <button type="submit" disabled={busy || orders === null}>{t("Search")}</button>
    </form>}
    {doctor && <><div className="inline-fields"><label>{t("Test")}<select value={choice} onChange={(event) => setChoice(event.target.value)}>{catalogue.map((item) => <option key={item.code} value={item.code}>{t(item.name)}</option>)}</select></label><label>{t("Laboratory department")}<select value={department} onChange={(event) => setDepartment(event.target.value)}><option value="">{t("Unassigned laboratory")}</option>{departments.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label><button type="button" disabled={busy || !choice || orders === null} onClick={() => void send(`/api/appointments/${appointmentId}/lab-orders`, { testCode: choice, ...(department ? { departmentId: Number(department) } : {}) }, "Lab test ordered.")}>{busy ? t("Saving…") : t("Order test")}</button></div><p className="help">{t("Unassigned orders are visible to laboratory staff without a department.")}</p></>}
    {orders === null ? <p role="status">{t("Loading lab orders…")}</p> : orders.length === 0 ? <p className="empty-state">{t(status || appliedPatient ? "No lab orders match these filters." : "No lab orders yet.")}</p> : <ul className="lab-order-list">{orders.map((order) => <li key={order.id}>
      <div className="lab-order-header"><div><strong>{t(testName(order.testCode))}</strong><span className="cell-meta">{order.department ?? t("Unassigned laboratory")}</span>{!doctor && <span className="cell-meta">{order.patient} · {t("Visit")} {order.appointmentId}</span>}</div><span className="lab-status">{t(order.status)}</span></div>
      <p className="help">{t("Ordered")} {new Date(order.orderedAt).toLocaleString()}{order.collectedAt ? ` · ${t("Collected")} ${new Date(order.collectedAt).toLocaleString()}` : ""}{order.resultedAt ? ` · ${t("Resulted")} ${new Date(order.resultedAt).toLocaleString()}` : ""}</p>
      {order.result && <p className="lab-result"><strong>{t("Result")}</strong><br />{order.result}</p>}
      {!doctor && order.status === "ordered" && <div><p className="help">{t("Compare the patient alias on the sample label with this order. This synthetic check does not verify specimen identity.")}</p><label>{t("Patient alias on sample")}<input maxLength={100} value={sampleAliases[order.id] ?? ""} onChange={(event) => setSampleAliases({ ...sampleAliases, [order.id]: event.target.value })} /></label><button type="button" disabled={busy || !(sampleAliases[order.id] ?? "").trim()} onClick={() => void send(`/api/lab/orders/${order.id}/actions`, { action: "collect", patientAlias: sampleAliases[order.id] }, "Sample marked collected.")}>{t("Mark collected")}</button></div>}
      {!doctor && order.status === "collected" && <div className="lab-result-entry"><label>{t("Result")}<textarea maxLength={500} rows={3} value={result[order.id] ?? ""} onChange={(event) => setResult({ ...result, [order.id]: event.target.value })} /></label><button type="button" disabled={busy || !(result[order.id] ?? "").trim()} onClick={() => void send(`/api/lab/orders/${order.id}/actions`, { action: "result", result: result[order.id] }, "Result recorded.")}>{t("Record result")}</button></div>}
    </li>)}</ul>}
    {orders && <div>
      <p className="help">{t("Orders can change between pages. Refresh to see the latest orders.")}</p>
      <button type="button" className="secondary" disabled={busy || offset === 0} onClick={() => void changePage(Math.max(0, offset - 200))}>{t("Previous page")}</button>
      <span> {t("Page")} {Math.floor(offset / 200) + 1} </span>
      <button type="button" className="secondary" disabled={busy || orders.length < 200} onClick={() => void changePage(offset + 200)}>{t("Next page")}</button>
    </div>}
  </section>;
}
