"use client";

import { useEffect, useState, type FormEvent } from "react";
import { useT } from "../i18n";
import { departmentKindNames, facilityTypeNames } from "./setup-wizard";

export type Department = { id: number; name: string; kind: string; active: boolean; members: number };import { reveal, SessionExpired } from "./worklist-ui";

type Profile = { name: string; type: string; address: string; phone: string; email: string; registrationId: string; publicListing: boolean };
type Facility = { profile: Profile; departments: Department[]; operatingTimeZone: string };

async function send(method: string, path: string, csrf: string, body: unknown) {
  const response = await fetch(path, { method, headers: { "Content-Type": "application/json", "X-CSRF-Token": csrf }, body: JSON.stringify(body) });
  if (response.ok) return;
  if (response.status === 401) throw new SessionExpired();
  const issue = await response.json().catch(() => null);
  throw new Error(issue?.error ?? "That change could not be saved.");
}

// Administrator-only: the hospital's profile and its departments. Changes are audited on the server.
export function Organization({ csrf, onExpired, onChanged, onViewTeam }: { csrf: string; onExpired: () => void; onChanged?: () => void; onViewTeam: (id: number) => void }) {
  const { t } = useT();
  const [facility, setFacility] = useState<Facility | null>(null);
  const [profile, setProfile] = useState<Profile | null>(null);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [added, setAdded] = useState({ name: "", kind: "outpatient" });
  const [renaming, setRenaming] = useState<{ id: number; name: string } | null>(null);

  async function load() {
    const response = await fetch("/api/facility", { cache: "no-store" });
    if (response.status === 401) { onExpired(); return; }
    if (!response.ok) { setError(t("The hospital settings could not be loaded.")); return; }
    const value = (await response.json()) as Facility;
    setFacility(value); setProfile(value.profile);
  }
  async function loadInitial() {
    setLoading(true); setError("");
    try { await load(); }
    catch { setError(t("The hospital settings could not be loaded.")); }
    finally { setLoading(false); }
  }
  useEffect(() => { void loadInitial(); }, []);
  async function act(work: () => Promise<void>, done: string) {
    setBusy(true); setError(""); setNotice("");
    try { await work(); setNotice(done); await load(); onChanged?.(); return true; }
    catch (failure) { if (failure instanceof SessionExpired) { onExpired(); return false; } setError(failure instanceof Error ? failure.message : t("That change could not be saved.")); return false; }
    finally { setBusy(false); }
  }
  function saveProfile(event: FormEvent) {
    event.preventDefault();
    if (profile) void act(() => send("PUT", "/api/facility", csrf, profile), t("Hospital details saved."));
  }
  function addDepartment(event: FormEvent) {
    event.preventDefault();
    void act(() => send("POST", "/api/facility/departments", csrf, added), t("Department added.")).then((ok) => { if (ok) setAdded({ name: "", kind: "outpatient" }); });
  }
  const set = (key: keyof Profile) => (value: string) => setProfile((current) => current && { ...current, [key]: value });

  return <section aria-labelledby="organization-heading">
    <h2 id="organization-heading">{t("Organization")}</h2>
    {error && <p ref={reveal} role="alert" className="error">{error}</p>}
    {notice && <p ref={reveal} role="status" className="success">{notice}</p>}
    {!facility || !profile ? (loading ? <p role="status">{t("Loading hospital settings…")}</p> : <button type="button" className="secondary" onClick={() => void loadInitial()}>{t("Retry")}</button>) : <>
      <h3>{t("Hospital details")}</h3>
      <form className="auth-card" onSubmit={saveProfile}>
        <label>{t("Hospital or clinic name")}<input value={profile.name} maxLength={120} onChange={(event) => set("name")(event.target.value)} required /></label>
        <label>{t("Type")}<select value={profile.type} onChange={(event) => set("type")(event.target.value)}><option value="">{t("Not set")}</option>{Object.entries(facilityTypeNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label>
        <label>{t("Address (optional)")}<textarea rows={2} maxLength={300} value={profile.address} onChange={(event) => set("address")(event.target.value)} /></label>
        <label>{t("Phone (optional)")}<input type="tel" maxLength={40} value={profile.phone} onChange={(event) => set("phone")(event.target.value)} /></label>
        <label>{t("Contact email (optional)")}<input type="email" maxLength={120} value={profile.email} onChange={(event) => set("email")(event.target.value)} /></label>
        <label>{t("Registration number (optional)")}<input maxLength={60} value={profile.registrationId} onChange={(event) => set("registrationId")(event.target.value)} /></label>
        <label className="listing-toggle"><input type="checkbox" checked={profile.publicListing} onChange={(event) => setProfile({ ...profile, publicListing: event.target.checked })} /><span>{t("Publish a public profile")}<small>{t("Shows the name, type, address, phone, email and clinical departments at /find/ to anyone. Staff, patients and registration numbers are never shown. Off by default.")}</small></span></label>
        <p className="help">{t("Time zone")}: {facility.operatingTimeZone}. {t("Appointments, queues and stock dates all use this zone. It is fixed in this version and cannot be changed here.")}</p>
        <div className="row-actions"><button disabled={busy}>{t("Save hospital details")}</button></div>
      </form>

      <h3>{t("Departments")}</h3>
      <p>{t("Departments group your staff. Assign people to one from the Team tab. Switching one off keeps its history and hides it from new assignments.")}</p>
      <div className="table-wrap"><table>
        <thead><tr><th>{t("Name")}</th><th>{t("Kind")}</th><th>{t("Staff")}</th><th>{t("Status")}</th><th><span className="sr-only">{t("Actions")}</span></th></tr></thead>
        <tbody>{facility.departments.length === 0 ? <tr><td colSpan={5}>{t("No departments yet. Add the first one below.")}</td></tr> : facility.departments.map((item) => <tr key={item.id}>
          <td>{renaming?.id === item.id
            ? <form className="row-actions" onSubmit={(event) => { event.preventDefault(); void act(() => send("PATCH", `/api/facility/departments/${item.id}`, csrf, { name: renaming.name }), t("Department renamed.")).then((ok) => { if (ok) setRenaming(null); }); }}>
              <input aria-label={`${t("New name for")} ${item.name}`} value={renaming.name} maxLength={60} onChange={(event) => setRenaming({ id: item.id, name: event.target.value })} required />
              <button disabled={busy}>{t("Save")}</button><button type="button" className="secondary" onClick={() => setRenaming(null)}>{t("Cancel")}</button></form>
            : item.name}</td>
          <td>{t(departmentKindNames[item.kind] ?? "Other")}</td>
          <td>{item.members} <button type="button" className="secondary" aria-label={`${t("View staff in")} ${item.name}`} onClick={() => onViewTeam(item.id)}>{t("View staff")}</button></td>
          <td>{item.active ? t("Active") : t("Switched off")}</td>
          <td><div className="row-actions">
            <button type="button" className="secondary" disabled={busy} onClick={() => setRenaming({ id: item.id, name: item.name })}>{t("Rename")}</button>
            <button type="button" className="secondary" disabled={busy} onClick={() => void act(() => send("PATCH", `/api/facility/departments/${item.id}`, csrf, { active: !item.active }), item.active ? t("Department switched off.") : t("Department switched on."))}>{item.active ? t("Switch off") : t("Switch on")}</button>
          </div></td>
        </tr>)}</tbody>
      </table></div>
      <h3>{t("Add a department")}</h3>
      <form className="auth-card" onSubmit={addDepartment}>
        <label>{t("Name")}<input value={added.name} maxLength={60} onChange={(event) => setAdded({ ...added, name: event.target.value })} required /></label>
        <label>{t("Kind")}<select value={added.kind} onChange={(event) => setAdded({ ...added, kind: event.target.value })}>{Object.entries(departmentKindNames).map(([id, name]) => <option key={id} value={id}>{t(name)}</option>)}</select></label>
        <div className="row-actions"><button disabled={busy}>{t("Add department")}</button></div>
      </form>
    </>}
  </section>;
}
