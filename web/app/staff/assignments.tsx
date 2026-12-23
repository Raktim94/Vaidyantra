"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { departmentScopeHint, roleNames } from "./roles";
import { roleSummary } from "./sign-in";
import { reveal, revealAndFocus } from "./worklist-ui";

type Assignment = { id: string; role: string; departmentId: number | null; department: string | null; primary: boolean };
type Department = { id: number; name: string; active: boolean };

export function AssignmentPicker({ csrf, current, name, role }: { csrf: string; current: string; name: string; role: string }) {
  const { t } = useT();
  const [items, setItems] = useState<Assignment[]>([]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => { void fetch("/api/staff/assignments", { cache: "no-store" }).then(async r => { if (!r.ok) throw new Error(); setItems(await r.json()); }).catch(() => setError("Assignments could not be loaded.")); }, []);
  async function select(id: string) {
    setBusy(true); setError("");
    try {
      const r = await fetch("/api/staff/assignments/select", { method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify({ id }) });
      if (!r.ok) throw new Error();
      window.location.reload();
    } catch { setError("The assignment could not be selected. Refresh and try again."); setBusy(false); }
  }
  const active = items.find(item => item.id === current);
  return <section className="staff-role-summary" aria-label={t("Current assignment")}>
    <div><p><strong>{name} · {t(roleNames[active?.role ?? role] ?? (active?.role ?? role).replaceAll("_", " "))} · {active?.department ?? t("No department")}</strong></p>
      <p>{t(roleSummary[active?.role ?? role] ?? "No workspace has been configured for this role.")}</p>
      {active && <small className="help">{t(departmentScopeHint(active.role, active.departmentId !== null))}</small>}</div>
    {items.length > 1 && <label>{t("Switch assignment")}<select value={current} disabled={busy} onChange={event => { if (event.target.value) void select(event.target.value); }}>
      <option value="">{t("Choose an assignment")}</option>{items.map(item => <option key={item.id} value={item.id}>{t(roleNames[item.role] ?? item.role)} · {item.department ?? t("No department")}</option>)}
    </select></label>}{error && <p ref={reveal} role="alert" className="error">{t(error)}</p>}
  </section>;
}

export function ManageAssignments({ csrf, staffId, name, departments, onClose, onChanged }: { csrf: string; staffId: string; name: string; departments: Department[]; onClose: () => void; onChanged: () => Promise<void> }) {
  const { t } = useT();
  const [items, setItems] = useState<Assignment[] | null>(null);
  const [role, setRole] = useState("receptionist");
  const [department, setDepartment] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const path = `/api/staff/accounts/${staffId}/assignments`;
  async function load() { const r = await fetch(path, { cache: "no-store" }); if (!r.ok) throw new Error(); setItems(await r.json()); }
  async function retryLoad() {
    setBusy(true); setError("");
    try { await load(); } catch { setError("Assignments could not be loaded."); }
    finally { setBusy(false); }
  }
  useEffect(() => { void retryLoad(); }, [staffId]);
  async function mutate(method: string, url: string, body?: unknown) {
    setBusy(true); setError("");
    try {
      const r = await fetch(url, { method, headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, ...(body ? { body: JSON.stringify(body) } : {}) });
      if (r.status === 401) { window.location.reload(); return; }
      if (!r.ok) { const issue = await r.json().catch(() => null); throw new Error(issue?.error ?? "Assignment could not be changed."); }
      await onChanged();
      await load();
    } catch (failure) { setError(failure instanceof Error ? failure.message : "Assignment could not be changed."); }
    finally { setBusy(false); }
  }
  function add(event: FormEvent) { event.preventDefault(); void mutate("POST", path, { role, departmentId: department ? Number(department) : null }); }
  return <section ref={revealAndFocus} className="auth-card" aria-label={t("Manage assignments")}>
    <h3>{t("Manage assignments")}</h3>
    <p>{t("Team member")}: <strong>{name}</strong></p>
    <p>{t("Each session uses one assignment at a time. Removing an assignment ends access through it.")}</p>
    {error && <p ref={reveal} role="alert" className="error">{t(error)}</p>}
    {items === null ? (error ? <button type="button" className="secondary" disabled={busy} onClick={() => void retryLoad()}>{t("Retry loading assignments")}</button> : <p role="status">{t("Loading assignments…")}</p>) : <ul>{items.map(item => <li key={item.id}>{t(roleNames[item.role] ?? item.role)} · {item.department ?? t("No department")} {item.primary ? `(${t("Primary")})` : <button type="button" disabled={busy} onClick={() => void mutate("DELETE", `${path}/${item.id}`)}>{t("Remove assignment")}</button>}<p className="help">{t(departmentScopeHint(item.role, item.departmentId !== null))}</p></li>)}</ul>}
    <form onSubmit={add}>
      <label>{t("Additional role")}<select value={role} onChange={event => setRole(event.target.value)}>{Object.entries(roleNames).filter(([id]) => id !== "facility_admin").map(([id,name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label>
      <label>{t("Assignment department")}<select value={department} onChange={event => setDepartment(event.target.value)}><option value="">{t("No department")}</option>{departments.filter(d => d.active).map(d => <option key={d.id} value={d.id}>{d.name}</option>)}</select></label>
      <p className="help">{t(roleSummary[role] ?? "No workspace has been configured for this role.")}</p>
      <p className="help" role="status">{t(departmentScopeHint(role, !!department))}</p>
      <button disabled={busy || items === null}>{t("Add assignment")}</button>
      <button type="button" className="secondary" disabled={busy} onClick={onClose}>{t("Close")}</button>
    </form>
  </section>;
}
