"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { roleSummary } from "./sign-in";
import { ChangePassword } from "./auth";

type Account = { staffId: string; displayName: string; username: string | null; role: string; enabled: boolean; mustChangePassword: boolean; lockedUntil: string | null; departmentId: number | null; department: string | null };
type Dept = { id: number; name: string; active: boolean };

export { roleNames } from "./roles";
import { roleNames, departmentScopeHint } from "./roles";
import { reveal, SessionExpired } from "./worklist-ui";
import { ManageAssignments } from "./assignments";

function temporaryPassword() {
  const alphabet = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789";
  const bytes = crypto.getRandomValues(new Uint8Array(14));
  return Array.from(bytes, (byte) => alphabet[byte % alphabet.length]).join("");
}

async function send(method: string, path: string, csrf: string, body: unknown) {
  const response = await fetch(path, { method, headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify(body) });
  if (response.ok) return;
  if (response.status === 401) throw new SessionExpired();
  const issue = await response.json().catch(() => null);
  throw new Error(issue?.error ?? "That change could not be saved.");
}

export function Team({ csrf, me, departmentRequest, onExpired, onPasswordChanged }: { csrf: string; me: string; departmentRequest: { id: number } | null; onExpired: () => void; onPasswordChanged: () => void }) {
  const { t } = useT();
  const [accounts, setAccounts] = useState<Account[] | null>(null);
  const loadVersion = useRef(0);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(true);
  const [departments, setDepartments] = useState<Dept[]>([]);
  const [offset, setOffset] = useState(0);
  const [search, setSearch] = useState("");
  const [appliedSearch, setAppliedSearch] = useState("");
  const [roleFilter, setRoleFilter] = useState("");
  const [departmentFilter, setDepartmentFilter] = useState("");
  const [scopeFilter, setScopeFilter] = useState("primary");
  const [appliedScope, setAppliedScope] = useState("primary");
  const [appliedRole, setAppliedRole] = useState("");
  const [appliedDepartment, setAppliedDepartment] = useState("");
  const [form, setForm] = useState({ name: "", username: "", role: "receptionist", password: "", departmentId: "" });
  // A row's role or department is only chosen until Save: saving signs the person out.
  const [draft, setDraft] = useState<{ id: string; role?: string; departmentId?: number } | null>(null);
  const [assignmentStaff, setAssignmentStaff] = useState<{ id: string; name: string } | null>(null);
  const [created, setCreated] = useState<{ username: string; password: string } | null>(null);
  const [reset, setReset] = useState<{ id: string; name: string; username: string; password: string } | null>(null);
  const [resetDetails, setResetDetails] = useState<{ username: string; password: string } | null>(null);
  async function load(pageOffset = offset, query = appliedSearch, role = appliedRole, department = appliedDepartment, scope = appliedScope, version = ++loadVersion.current) {
    const response = await fetch(`/api/staff/accounts?${new URLSearchParams({ offset: String(pageOffset), search: query, role, department, assignmentScope: scope })}`, { cache: "no-store" });
    if (version !== loadVersion.current) return;
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError("The team list could not be loaded."); return; }
    const result = await response.json();
    if (version !== loadVersion.current) return;
    setAccounts(result); setOffset(pageOffset); setAppliedSearch(query); setAppliedRole(role); setAppliedDepartment(department); setAppliedScope(scope);
    const facility = await fetch("/api/facility", { cache: "no-store" });
    if (facility.ok) { const data = (await facility.json()) as { departments: Dept[] }; if (version === loadVersion.current) setDepartments(data.departments); }
  }
  useEffect(() => { void changePage(0, ""); }, []);
  useEffect(() => {
    if (!departmentRequest) return;
    const department = String(departmentRequest.id);
    setSearch(""); setRoleFilter(""); setDepartmentFilter(department); setScopeFilter("any");
    setAccounts(null); setOffset(0); setAppliedSearch(""); setAppliedRole(""); setAppliedDepartment(department); setAppliedScope("any");
    void changePage(0, "", "", department, "any");
  }, [departmentRequest]);
  async function changePage(pageOffset: number, query = appliedSearch, role = appliedRole, department = appliedDepartment, scope = appliedScope) {
    const version = ++loadVersion.current;
    setBusy(true); setError("");
    try { await load(pageOffset, query, role, department, scope, version); }
    catch { if (version === loadVersion.current) setError("The team list could not be loaded."); }
    finally { if (version === loadVersion.current) setBusy(false); }
  }
  async function act(work: () => Promise<void>, done: string) {
    setBusy(true); setError(""); setNotice("");
    try { await work(); setNotice(done); await load(); }
    catch (failure) { if (failure instanceof SessionExpired) { onExpired(); return; } setError(failure instanceof Error ? failure.message : "That change could not be saved."); }
    finally { setBusy(false); }
  }
  function add(event: FormEvent) {
    event.preventDefault();
    const credentials = { username: form.username.trim().toLowerCase(), password: form.password };
    setCreated(null);
    void act(async () => { await send("POST", "/api/staff/accounts", csrf, { ...form, departmentId: form.departmentId ? Number(form.departmentId) : undefined }); setCreated(credentials); setForm({ name: "", username: "", role: "receptionist", password: "", departmentId: "" }); },
      `${t("Account created. Give the person the username and temporary password; they choose their own at first sign-in.")}`);
  }
  return <section aria-labelledby="team-heading">
    <h2 id="team-heading">{t("Team")}</h2>
    <p>{t("Everyone signs in with their own username and password. Pick the role that matches their job; each role sees only its own tools.")}</p>
    {error && <p ref={reveal} role="alert" className="error">{error}</p>}
    {notice && <p ref={reveal} role="status" className="success">{notice}</p>}
    {created && <section className="auth-card" aria-label={t("New account sign-in details")}><h3>{t("New account sign-in details")}</h3><p>{t("Give these details directly to the team member. The password is temporary and must be changed at first sign-in.")}</p><dl className="summary"><dt>{t("Username")}</dt><dd>{created.username}</dd><dt>{t("Temporary password")}</dt><dd><code>{created.password}</code></dd></dl><button type="button" className="secondary" onClick={() => setCreated(null)}>{t("Hide sign-in details")}</button></section>}
    {resetDetails && <section className="auth-card" aria-label={t("Reset sign-in details")}><h3>{t("Reset sign-in details")}</h3><p>{t("Give these details directly to the team member. The password is temporary and must be changed at first sign-in.")}</p><dl className="summary"><dt>{t("Username")}</dt><dd>{resetDetails.username}</dd><dt>{t("Temporary password")}</dt><dd><code>{resetDetails.password}</code></dd></dl><button type="button" className="secondary" onClick={() => setResetDetails(null)}>{t("Hide reset details")}</button></section>}
    <form className="inline-fields" onSubmit={(event) => { event.preventDefault(); void changePage(0, search.trim(), roleFilter, departmentFilter, scopeFilter); }}>
      <label>{t("Search team by name or username")}<input value={search} maxLength={80} onChange={(event) => setSearch(event.target.value)} /></label>
      <label>{t("Assignment scope")}<select value={scopeFilter} onChange={(event) => setScopeFilter(event.target.value)}><option value="primary">{t("Primary assignment")}</option><option value="any">{t("Any active assignment")}</option></select></label>
      <label>{t("Role filter")}<select value={roleFilter} onChange={(event) => setRoleFilter(event.target.value)}><option value="">{t("All roles")}</option>{Object.entries(roleNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label>
      <label>{t("Department filter")}<select value={departmentFilter} onChange={(event) => setDepartmentFilter(event.target.value)}><option value="">{t("All departments")}</option><option value="none">{t("No department")}</option>{departments.map((item) => <option key={item.id} value={item.id}>{item.name}{item.active ? "" : ` (${t("switched off")})`}</option>)}</select></label>
      <button disabled={busy || accounts === null}>{t("Search")}</button>
    </form>
    <p className="help">{t("The table shows each primary assignment. Filters match the same assignment; choose any active assignment to include additional roles. Team members can change between pages; search or refresh to see the latest list.")}</p>
    <button type="button" className="secondary" disabled={busy || accounts === null || offset === 0} onClick={() => void changePage(Math.max(0, offset - 50))}>{t("Previous page")}</button>
    <span> {t("Page")} {Math.floor(offset / 50) + 1} </span>
    <button type="button" className="secondary" disabled={busy || accounts === null || accounts.length < 50} onClick={() => void changePage(offset + 50)}>{t("Next page")}</button>
    <button type="button" className="secondary" disabled={busy} onClick={() => void changePage(offset)}>{t("Refresh")}</button>
    <div className="table-wrap"><table className="team-table">
      <thead><tr><th>{t("Name")}</th><th>{t("Username")}</th><th>{t("Role")}</th><th>{t("Department")}</th><th>{t("Status")}</th><th><span className="sr-only">{t("Actions")}</span></th></tr></thead>
      <tbody>{accounts === null ? <tr><td colSpan={6}>{t("Loading team…")}</td></tr> : accounts.length === 0 ? <tr><td colSpan={6}>{t("No team members found on this page.")}</td></tr> : accounts.map((account) => <tr key={account.staffId}>
        <td data-label="Name">{account.displayName || "—"}{account.staffId === me && <span className="cell-meta"> ({t("you")})</span>}</td>
        <td data-label="Username">{account.username}</td>
        <td data-label="Role"><select aria-label={`${t("Role")}: ${account.displayName}`} value={(draft?.id === account.staffId && draft.role) || account.role} disabled={busy} onChange={(event) => setDraft(event.target.value === account.role ? null : { id: account.staffId, role: event.target.value })}>
          {Object.entries(roleNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select>
          {draft?.id === account.staffId && draft.role && <div className="row-actions"><button type="button" disabled={busy} onClick={() => void act(async () => { await send("PATCH", `/api/staff/accounts/${account.staffId}`, csrf, { role: draft.role }); setDraft(null); }, t("Role updated. They sign in again to use it."))}>{t("Save role")}</button><button type="button" className="secondary" onClick={() => setDraft(null)}>{t("Cancel")}</button></div>}</td>
        <td data-label="Department"><select aria-label={`${t("Department")}: ${account.displayName}`} value={draft?.id === account.staffId && draft.departmentId !== undefined ? draft.departmentId : account.departmentId ?? 0} disabled={busy} onChange={(event) => setDraft(Number(event.target.value) === (account.departmentId ?? 0) ? null : { id: account.staffId, departmentId: Number(event.target.value) })}>
          <option value={0}>{t("None")}</option>
          {departments.filter((item) => item.active || item.id === account.departmentId).map((item) => <option key={item.id} value={item.id}>{item.name}{item.active ? "" : ` (${t("switched off")})`}</option>)}</select>
          {draft?.id === account.staffId && draft.departmentId !== undefined && <div className="row-actions"><button type="button" disabled={busy} onClick={() => void act(async () => { await send("PATCH", `/api/staff/accounts/${account.staffId}`, csrf, { departmentId: draft.departmentId }); setDraft(null); }, t("Department updated."))}>{t("Save department")}</button><button type="button" className="secondary" onClick={() => setDraft(null)}>{t("Cancel")}</button></div>}<span className="cell-meta">{t(departmentScopeHint(account.role, account.departmentId !== null))}</span></td>
        <td data-label="Status">{account.enabled ? (account.lockedUntil && new Date(account.lockedUntil) > new Date() ? t("Locked") : account.mustChangePassword ? t("Temporary password") : t("Active")) : t("Disabled")}</td>
        <td><div className="row-actions">
          <button type="button" className="secondary" disabled={busy} onClick={() => setAssignmentStaff({ id: account.staffId, name: account.displayName || account.username || account.staffId })}>{t("Assignments")}</button>
          <button type="button" className="secondary" disabled={busy} onClick={() => setReset({ id: account.staffId, name: account.displayName || "—", username: account.username ?? "—", password: temporaryPassword() })}>{t("Reset password")}</button>
          <button type="button" className="secondary" disabled={busy} onClick={() => void act(() => send("PATCH", `/api/staff/accounts/${account.staffId}`, csrf, { enabled: !account.enabled }), account.enabled ? t("Account disabled and signed out.") : t("Account enabled."))}>{account.enabled ? t("Disable") : t("Enable")}</button>
        </div></td>
      </tr>)}</tbody>
    </table></div>
    {assignmentStaff && <ManageAssignments key={assignmentStaff.id} csrf={csrf} staffId={assignmentStaff.id} name={assignmentStaff.name} departments={departments} onClose={() => setAssignmentStaff(null)} onChanged={() => changePage(offset)} />}
    {reset && <form ref={reveal} className="auth-card" onSubmit={(event) => { event.preventDefault(); void act(async () => { await send("PATCH", `/api/staff/accounts/${reset.id}`, csrf, { password: reset.password }); setResetDetails({ username: reset.username, password: reset.password }); setReset(null); }, t("Password reset. Give the person the sign-in details shown above.")); }}>
      <h3>{t("Reset password")}</h3>
      <dl className="summary"><dt>{t("Name")}</dt><dd>{reset.name}</dd><dt>{t("Username")}</dt><dd>{reset.username}</dd></dl>
      <label>{t("Temporary password")}<input value={reset.password} minLength={10} maxLength={128} onChange={(event) => setReset({ ...reset, password: event.target.value })} required /></label>
      <div className="row-actions"><button disabled={busy}>{t("Reset and sign them out")}</button><button type="button" className="secondary" onClick={() => setReset(null)}>{t("Cancel")}</button></div>
    </form>}
    <h3>{t("Add a team member")}</h3>
    <form onSubmit={add} className="auth-card">
      <label>{t("Name")}<input value={form.name} maxLength={80} onChange={(event) => setForm({ ...form, name: event.target.value })} required /></label>
      <label>{t("Username")}<input value={form.username} maxLength={40} autoCapitalize="none" spellCheck={false} pattern="[A-Za-z0-9._\-]{3,40}" onChange={(event) => setForm({ ...form, username: event.target.value })} required /></label>
      <label>{t("Role")}<select value={form.role} onChange={(event) => setForm({ ...form, role: event.target.value })}>{Object.entries(roleNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label>
      <label>{t("Department")}<select value={form.departmentId} onChange={(event) => setForm({ ...form, departmentId: event.target.value })}><option value="">{t("None")}</option>{departments.filter((item) => item.active).map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}</select></label>
      <p className="help">{t(roleSummary[form.role] ?? "Runs the facility: staff, policy, reception and stores.")}</p>
      <p className="help" role="status">{t(departmentScopeHint(form.role, !!form.departmentId))}</p>
      <label>{t("Temporary password")}<input value={form.password} minLength={10} maxLength={128} onChange={(event) => setForm({ ...form, password: event.target.value })} required /></label>
      <div className="row-actions"><button type="button" className="secondary" onClick={() => setForm({ ...form, password: temporaryPassword() })}>{t("Generate")}</button><button disabled={busy}>{t("Create account")}</button></div>
    </form>
    <h3>{t("Your password")}</h3>
    <ChangePassword csrf={csrf} forced={false} onDone={onPasswordChanged} />
  </section>;
}
