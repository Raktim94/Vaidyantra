"use client";

import { useEffect, useState } from "react";
import { WorkspaceShell } from "../workspace-shell";
import { FollowUp } from "./follow-up";
import { QueueWorkspace } from "./queue";
import { PolicyAdmin } from "./policy-admin";
import { ReviewHistory } from "./review-history";
import { SignOut } from "./sign-in";
import { AuthGate, ChangePassword } from "./auth";
import { Team } from "./team";
import { AssignmentPicker } from "./assignments";
import { Organization } from "./organization";
import { BookingRequests } from "./booking-requests";
import { Waitlist } from "./waitlist";
import { Wristbands } from "./wristbands";
import { Beds } from "./beds";
import { CleaningWorklist } from "./cleaning";
import { DepartmentDashboard } from "./department-dashboard";
import { PatientRecords } from "./patient-records";
import { Tasks } from "./tasks";
import { Emergency } from "./emergency";
import { Incidents } from "./incidents";
import { Equipment } from "./equipment";
import { canRecordEquipment } from "./roles";
import { ServiceWorklist } from "./service-worklist";
import { useT } from "../i18n";
import { Overview } from "./overview";
import { IntakeAssistant } from "./intake-assistant";
import { Inventory } from "./inventory";
import { StockSafety } from "./stock-safety";
import { Procurement } from "./procurement";
import { Pharmacy } from "./pharmacy";
import { LabOrders } from "./lab-orders";
import { DoctorView } from "./doctor-view";
import { NursingWorklist } from "./nursing-worklist";
import { NursingObs } from "./nursing-obs";
import { PersonSelect, useDirectory } from "./directory";
import { TabList, TabPanel, type Tab, workspaceRefresh } from "./tabs";
import { CommandPalette, PaletteButton, ThemeToggle, Skeleton, type Command } from "../ui";

type Session = { staffId: string; role: string; assignmentId: string; csrfToken: string; instance: string; mustChangePassword?: boolean; facilityName?: string | null; displayName?: string | null };
type Review = { id: number; instance: string; alias: string; reason: string; ownerId: string; receiverId: string | null; status: string; revision: number; lastEscalation: string | null; policyVersion?: number | null; dueAt?: string | null; overdue?: boolean | null; escalationStaffId?: string | null; escalationEligible?: boolean | null; escalationWorkId?: number | null; escalationWorkState?: string | null; notificationIntentStatus?: string | null };
type Intent = { id: number; instance: string; actor: string; key: string; action: "accepted" | "declined" | "resolved" | "offered" | "unavailable" | "escalation_noted" | "escalation_acknowledged"; detail: string; receiverId?: string; expectedRevision?: number };
const storageKey = "vaidyantra.staff.review.pending.v1";

export default function StaffWorkspace() {
  const { t } = useT();
  const [session, setSession] = useState<Session | null>(null);
  const [demoMode, setDemoMode] = useState(false);
  const [demoInstance, setDemoInstance] = useState(false);
  const [siteKnown, setSiteKnown] = useState(false);
  const [reviews, setReviews] = useState<Review[]>([]);
  const [error, setError] = useState("");
  const [loading, setLoading] = useState(true);
  const [detail, setDetail] = useState("");
  const [receiverId, setReceiverId] = useState("");
  const [pending, setPending] = useState<Intent | null>(null);
  const [storageReady, setStorageReady] = useState(false);
  const [storageError, setStorageError] = useState("");
  const [rejected, setRejected] = useState(false);
  const [tab, setTab] = useState("");
  const [teamDepartment, setTeamDepartment] = useState<{ id: number } | null>(null);
  // An administrator may do everything reception and identity stewards do; the server enforces it.
  const uiRole = session?.role === "facility_admin" ? "identity_steward" : session?.role ?? "";
  const { people, nameOf } = useDirectory(Boolean(session));
  const baseTabs: Tab[] = !session ? [] : session.mustChangePassword ? [] : session.role === "facility_admin" ? [
    { id: "overview", label: "Overview" }, { id: "intake", label: "AI intake" }, { id: "team", label: "Team" }, { id: "organization", label: "Organization" }, { id: "departments", label: "Departments" }, { id: "queue", label: "Queue" }, { id: "follow-up", label: "Follow-up" }, { id: "patients", label: "Patients" }, { id: "tasks", label: "Tasks" },
    { id: "policy", label: "Policy and absences" }, { id: "inventory", label: "Inventory" }, { id: "stock-safety", label: "Stock safety" }, { id: "procurement", label: "Purchasing" }, { id: "reviews", label: "Cancellation reviews" },
  ] : session.role === "bed_manager" ? [] : session.role === "housekeeping" ? [{ id: "cleaning", label: "Cleaning" }] : session.role === "nurse" ? [{ id: "nursing", label: "Nursing worklist" }] : session.role === "doctor" ? [{ id: "overview", label: "Overview" }, { id: "doctor", label: "Doctor view" }] : session.role === "pharmacist" ? [{ id: "pharmacy", label: "Pharmacy" }] : session.role === "lab_technician" ? [{ id: "lab", label: "Laboratory" }] : session.role === "scheduling_admin" ? [{ id: "overview", label: "Overview" }, { id: "policy", label: "Policy and absences" }] : (session.role === "stores_manager" || session.role === "stores_viewer") ? [{ id: "overview", label: "Overview" }, { id: "inventory", label: "Inventory" }, { id: "stock-safety", label: "Stock safety" }, { id: "procurement", label: "Purchasing" }] : [
    { id: "overview", label: "Overview" }, ...(session.role !== "reception_viewer" ? [{ id: "intake", label: "AI intake" }] : []), { id: "queue", label: "Queue" }, { id: "follow-up", label: "Follow-up" }, { id: "patients", label: "Patients" },
    ...(session.role === "receptionist" || session.role === "identity_steward" ? [{ id: "tasks", label: "Tasks" }] : []),
    { id: "reviews", label: "Cancellation reviews" },
  ];
  const onlineRequests = Boolean(session) && !demoInstance && !session?.mustChangePassword && ["facility_admin", "receptionist", "identity_steward", "reception_viewer"].includes(session?.role ?? "");
  const bandStaff = session?.role === "receptionist" || session?.role === "facility_admin";
  const bedStaff = Boolean(session) && !demoInstance && !session?.mustChangePassword && (session?.role === "facility_admin" || session?.role === "bed_manager" || session?.role === "nurse");
  const receptionWorkspace = ["facility_admin", "receptionist", "reception_viewer", "identity_steward"].includes(session?.role ?? "");
  const overviewWorkspace = ["facility_admin", "receptionist", "reception_viewer", "identity_steward", "doctor", "scheduling_admin", "stores_manager", "stores_viewer"].includes(session?.role ?? "");
  const bedTab: Tab[] = bedStaff ? [{ id: "beds", label: "Beds" }] : [];
  const equipmentStaff = !!session && !session.mustChangePassword && canRecordEquipment(session.role);
  const serviceStaff = !!session && !session.mustChangePassword && ["doctor", "nurse", "housekeeping"].includes(session.role);
  const normalTabs: Tab[] = onlineRequests ? [...baseTabs, ...bedTab, { id: "waitlist", label: "Waitlist" }, ...(bandStaff ? [{ id: "wristbands", label: "Wristbands" }] : []), { id: "online", label: "Online requests" }] : [...baseTabs, ...bedTab];
  const emergencyStaff = !!session && !session.mustChangePassword && ["doctor", "nurse", "receptionist", "facility_admin"].includes(session.role);
  const tabs: Tab[] = session && !session.mustChangePassword ? [...normalTabs, ...(serviceStaff ? [{ id: "service-requests", label: "Service requests" }] : []), ...(emergencyStaff ? [{ id: "emergency", label: "Emergency" }] : []), ...(equipmentStaff ? [{ id: "equipment", label: "Equipment" }] : []), { id: "incidents", label: "Incidents" }] : normalTabs;
  const active = tabs.some((item) => item.id === tab) ? tab : tabs[0]?.id ?? "";
  function select(id: string) { setTab(id); if (window.location.hash !== `#${id}`) window.location.hash = id; }
  useEffect(() => { const read = () => { const hash = window.location.hash.slice(1); if (hash) setTab(hash); }; read(); window.addEventListener("hashchange", read); return () => window.removeEventListener("hashchange", read); }, []);
  async function refresh() {
    setLoading(true); setError("");
    try {
      const response = await fetch("/api/staff/session", { cache: "no-store" });
      setDemoMode(response.status === 204);
      if (response.status === 204 || response.status === 401) { setSession(null); setReviews([]); return; }
      if (!response.ok) throw new Error("Staff access could not be checked. Try refreshing the workspace.");
      const current: Session = await response.json();
      let items: Review[] = [];
      if (!current.mustChangePassword && ["receptionist", "reception_viewer", "identity_steward", "facility_admin"].includes(current.role)) {
        const list = await fetch("/api/cancellation-reviews", { cache: "no-store" });
        if (!list.ok) throw new Error("The cancellation worklist is unavailable for this session.");
        items = await list.json();
      }
      setSession(current); setReviews(items);
    } catch (failure) {
      setSession(null); setReviews([]);
      setError(failure instanceof Error ? failure.message : "Could not load the staff workspace.");
    } finally { setLoading(false); }
  }
  useEffect(() => { void fetch("/api/setup/status", { cache: "no-store" }).then((r) => r.ok ? r.json() : null).then((v) => setDemoInstance(Boolean(v?.demo))).catch(() => undefined).finally(() => setSiteKnown(true)); }, []);
  useEffect(() => {
    try {
      const raw = sessionStorage.getItem(storageKey);
      if (raw) {
        const value = JSON.parse(raw) as Intent;
        if (!Number.isInteger(value.id) || !value.instance || !value.actor || !value.key || !value.detail || !["accepted", "declined", "resolved", "offered", "unavailable", "escalation_noted", "escalation_acknowledged"].includes(value.action) || (value.action === "offered" && !value.receiverId)) throw new Error();
        setPending(value);
      }
      setStorageReady(true);
    } catch { setStorageError("Saved review recovery is unreadable. Keep this browser data and contact support."); }
    void refresh();
  }, []);
  async function send(intent: Intent) {
    if (!session || session.staffId !== intent.actor) { setError("Sign in as the staff member who started this action to retry it."); return; }
    setLoading(true); setError(""); setRejected(false);
    try {
      const response = await fetch(`/api/cancellation-reviews/${intent.id}/actions`, {
        method: "POST", headers: { "Content-Type": "application/json", "X-CSRF-Token": session.csrfToken, "Demo-Instance": intent.instance, "Idempotency-Key": intent.key },
        body: JSON.stringify({ action: intent.action, detail: intent.detail, ...(intent.expectedRevision !== undefined ? { expectedRevision: intent.expectedRevision } : {}), ...(intent.action === "offered" ? { receiverId: intent.receiverId } : {}) }),
      });
      if (!response.ok) {
        if (response.status === 401) { setSession(null); setReviews([]); }
        if (response.status >= 400 && response.status < 500 && response.status !== 401) setRejected(true);
        const issue = await response.json().catch(() => null);
        throw new Error(issue?.error ?? "The action could not be confirmed. Retry the original request.");
      }
      // A failed cleanup retains a replayable intent rather than losing recovery.
      sessionStorage.removeItem(storageKey); setPending(null); setDetail(""); setReceiverId("");
      await refresh();
    } catch (failure) { setError(failure instanceof Error ? failure.message : "The result is unknown. Retry the original request."); }
    finally { setLoading(false); }
  }
  function start(review: Review, action: Intent["action"]) {
    if (!session || !storageReady || pending || loading || !detail.trim() || !Number.isSafeInteger(review.revision) || review.revision < 1) return;
    if (action === "offered" && !receiverId.trim()) return;
    const intent: Intent = { id: review.id, instance: review.instance, actor: session.staffId, key: crypto.randomUUID(), action, detail: detail.trim(), expectedRevision: review.revision, ...(action === "offered" ? { receiverId: receiverId.trim() } : {}) };
    try { sessionStorage.setItem(storageKey, JSON.stringify(intent)); setPending(intent); void send(intent); }
    catch { setError("Could not save recovery information. No action was sent."); }
  }
  // Signed out on a real install: a focused, full-screen sign-in or first-run setup instead of the workspace chrome.
  if (siteKnown && !loading && !session && !demoMode && !demoInstance && !error) return <AuthGate onSignedIn={() => void refresh()} />;
  return <WorkspaceShell staff><main id="staff-workspace">
    <header className="staff-header">
      <div>{session?.facilityName && <p className="eyebrow">{session.facilityName}</p>}<h1>{t("Staff workspace")}</h1></div>
      <div className="staff-session-actions">{session && !session.mustChangePassword && <PaletteButton />}<ThemeToggle /><button className="secondary" onClick={() => { window.dispatchEvent(new Event(workspaceRefresh)); void refresh(); }} disabled={loading}>{t("Refresh workspace")}</button>
        {session && <SignOut csrf={session.csrfToken} onSignedOut={() => { setSession(null); setReviews([]); void refresh(); }} />}</div>
    </header>
    {session && !session.mustChangePassword && <AssignmentPicker csrf={session.csrfToken} current={session.assignmentId} name={session.displayName || nameOf(session.staffId)} role={session.role} />}
    {!session && !loading && (demoMode ? <p>Open the front desk to use this demo. Staff workspaces require a staff-mode server.</p> : (demoInstance || error) && <AuthGate onSignedIn={() => void refresh()} />)}
    {session?.mustChangePassword && <ChangePassword csrf={session.csrfToken} forced onDone={() => void refresh()} />}
    {(loading || (!session && !siteKnown && !demoMode && !error)) && <Skeleton rows={3} label={t("Checking staff access…")} />}
    {error && <p role="alert">{error}</p>}
    {storageError && <p role="alert">{storageError}</p>}
    {pending && <section aria-label="Unconfirmed review action"><h2>Confirm review action</h2><p>Retry the original action to confirm its result. Keep this tab open until it is resolved.</p><button disabled={loading || !session} onClick={() => void send(pending)}>Retry original action</button>{rejected && <><p>Check the <a href={`/api/cancellation-reviews/${pending.id}/events`} target="_blank" rel="noreferrer">review history</a> before clearing this request: an earlier attempt may have succeeded.</p><button disabled={loading} onClick={() => { if (!window.confirm("Have you checked the review history and want to clear this saved request?")) return; try { sessionStorage.removeItem(storageKey); setPending(null); setRejected(false); } catch { setError("Could not clear saved recovery information."); } }}>Clear checked request</button></>}</section>}
    {session && !session.mustChangePassword && <>
    <CommandPalette commands={[...tabs.map((item): Command => ({ id: `go-${item.id}`, label: item.label, hint: "Go to", run: () => select(item.id) })), { id: "front-desk", label: "Front desk", hint: "Open", run: () => { window.location.href = "/"; } }, { id: "refresh", label: "Refresh workspace", hint: "Action", run: () => void refresh() }]} />
    <div className="workspace-body">
    <TabList tabs={tabs} active={active} onSelect={select} />
    {session && emergencyStaff && <TabPanel id="emergency" active={active}><Emergency role={session.role} instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && !session.mustChangePassword && <TabPanel id="incidents" active={active}><Incidents role={session.role} actor={session.staffId} instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && serviceStaff && <TabPanel id="service-requests" active={active}><ServiceWorklist role={session.role} instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && equipmentStaff && <TabPanel id="equipment" active={active}><Equipment key={session.staffId} manager={session.role === "facility_admin"} instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && overviewWorkspace && <TabPanel id="overview" active={active}><Overview role={uiRole} csrf={session.csrfToken} reviews={reviews} active={active === "overview"} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} onOpen={select} /></TabPanel>}
    {session && receptionWorkspace && session.role !== "reception_viewer" && <TabPanel id="intake" active={active}><IntakeAssistant csrf={session.csrfToken} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} onOpen={select} /></TabPanel>}
    {session?.role === "facility_admin" && !session.mustChangePassword && <TabPanel id="departments" active={active}><DepartmentDashboard onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && bedStaff && <TabPanel id="beds" active={active}><Beds csrf={session.csrfToken} manager={session.role === "facility_admin" || session.role === "bed_manager"} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session?.role === "housekeeping" && <TabPanel id="cleaning" active={active}><CleaningWorklist csrf={session.csrfToken} onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && onlineRequests && <TabPanel id="waitlist" active={active}><Waitlist csrf={session.csrfToken} canWrite={session.role === "receptionist" || session.role === "facility_admin"} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && onlineRequests && bandStaff && <TabPanel id="wristbands" active={active}><Wristbands csrf={session.csrfToken} canWrite onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && onlineRequests && <TabPanel id="online" active={active}><BookingRequests csrf={session.csrfToken} canWrite={session.role !== "reception_viewer"} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session?.role === "facility_admin" && !session.mustChangePassword && <TabPanel id="organization" active={active}><Organization csrf={session.csrfToken} onViewTeam={(id) => { setTeamDepartment({ id }); select("team"); document.getElementById("tab-team")?.focus(); }} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session?.role === "facility_admin" && !session.mustChangePassword && <TabPanel id="team" active={active}><Team csrf={session.csrfToken} me={session.staffId} departmentRequest={teamDepartment} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} onPasswordChanged={() => void refresh()} /></TabPanel>}
    {session?.role === "pharmacist" && <TabPanel id="pharmacy" active={active}><Pharmacy onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session?.role === "lab_technician" && <TabPanel id="lab" active={active}><LabOrders actor={session.staffId} instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session?.role === "nurse" && <TabPanel id="nursing" active={active}><NursingObs instance={session.instance} csrf={session.csrfToken} actor={session.staffId} onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /><NursingWorklist onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session?.role === "doctor" && <TabPanel id="doctor" active={active}><DoctorView instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && (session.role === "stores_manager" || session.role === "stores_viewer" || session.role === "facility_admin") && !session.mustChangePassword && <TabPanel id="inventory" active={active}><Inventory onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} actor={session.staffId} instance={session.instance} csrf={session.csrfToken} canWrite={session.role === "stores_manager" || session.role === "facility_admin"} /></TabPanel>}
    {session && (session.role === "stores_manager" || session.role === "stores_viewer" || session.role === "facility_admin") && !session.mustChangePassword && <TabPanel id="stock-safety" active={active}><StockSafety onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} instance={session.instance} csrf={session.csrfToken} canWrite={session.role === "stores_manager" || session.role === "facility_admin"} /></TabPanel>}
    {session && (session.role === "stores_manager" || session.role === "stores_viewer" || session.role === "facility_admin") && !session.mustChangePassword && <TabPanel id="procurement" active={active}><Procurement onExpired={() => { setSession(null); setError("Your staff session expired. Refresh after signing in."); }} actor={session.staffId} instance={session.instance} csrf={session.csrfToken} canWrite={session.role === "stores_manager" || session.role === "facility_admin"} /></TabPanel>}
    {(session?.role === "scheduling_admin" || session?.role === "facility_admin") && !session.mustChangePassword && <TabPanel id="policy" active={active}><PolicyAdmin actor={session.staffId} csrf={session.csrfToken} instance={session.instance} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && (uiRole === "receptionist" || uiRole === "identity_steward") && !session.mustChangePassword && <TabPanel id="tasks" active={active}><Tasks staffId={session.staffId} instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && receptionWorkspace && <TabPanel id="patients" active={active}><PatientRecords role={uiRole} actor={session.staffId} instance={session.instance} csrf={session.csrfToken} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && receptionWorkspace && <TabPanel id="queue" active={active}><QueueWorkspace actor={session.staffId} role={uiRole} csrf={session.csrfToken} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && receptionWorkspace && <TabPanel id="follow-up" active={active}><FollowUp actor={session.staffId} role={uiRole} csrf={session.csrfToken} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} /></TabPanel>}
    {session && receptionWorkspace && <TabPanel id="reviews" active={active}><section aria-labelledby="review-heading">
      <h2 id="review-heading">Cancellation reviews</h2>
      <p>Escalation notes record staff-entered details; they do not send notifications or change ownership.</p>
      {session.role !== "reception_viewer" && <><PersonSelect label="Receiver" value={receiverId} onChange={setReceiverId} people={people} exclude={session.staffId} emptyLabel="Choose a colleague" />
      <label>Action reason or evidence <input value={detail} maxLength={500} onChange={(event) => setDetail(event.target.value)} /></label></>}
      {reviews.length === 0 ? <p>No unresolved reviews.</p> : <ul>{reviews.map((review) => <li key={review.id}>
        <strong>{review.alias}</strong> · {review.reason} · {review.status} · owner {nameOf(review.ownerId)}
        {review.receiverId && <> · offered to {nameOf(review.receiverId)}</>}
        {review.dueAt ? <p>Response target: {new Date(review.dueAt).toLocaleString()} {review.overdue ? "(overdue)" : ""} · policy {review.policyVersion}</p> : <p>No response target assigned.</p>}
        {review.escalationWorkId && <p>Escalation work #{review.escalationWorkId}: {review.escalationWorkState}. The review owner remains responsible; no notification has been sent.</p>}
        {review.notificationIntentStatus && <p>Notification intent: {review.notificationIntentStatus}. Delivery is not configured.</p>}
        {review.escalationStaffId && <p>Escalation contact: {nameOf(review.escalationStaffId)} {review.escalationEligible ? "(eligible)" : "(unavailable)"}. Contact is not notified automatically.</p>}
        {review.lastEscalation && <p>Latest escalation note: {review.lastEscalation}</p>}
        <ReviewHistory key={`${session.staffId}:${session.instance}:${review.id}`} reviewId={review.id} onExpired={() => { setSession(null); setReviews([]); setError("Your staff session expired. Refresh after signing in."); }} />
        {(uiRole === "receptionist" || uiRole === "identity_steward") && review.receiverId === session.staffId && <><button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "accepted")}>Accept</button><button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "declined")}>Decline</button></>}
        {(uiRole === "receptionist" || uiRole === "identity_steward") && review.ownerId === session.staffId && !review.receiverId && <button disabled={loading || !storageReady || Boolean(pending) || !detail.trim() || !receiverId.trim()} onClick={() => start(review, "offered")}>Offer to receiver</button>}
        {(uiRole === "receptionist" || uiRole === "identity_steward") && review.ownerId === session.staffId && review.receiverId && <button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "unavailable")}>Mark receiver unavailable</button>}
        {(uiRole === "receptionist" || uiRole === "identity_steward") && review.escalationStaffId === session.staffId && review.escalationWorkState === "actionable" && <button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "escalation_acknowledged")}>Acknowledge escalation work</button>}
        {(uiRole === "receptionist" || uiRole === "identity_steward") && review.ownerId === session.staffId && <button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "escalation_noted")}>Record escalation note</button>}
        {(uiRole === "receptionist" || uiRole === "identity_steward") && review.ownerId === session.staffId && !review.receiverId && <button disabled={loading || !storageReady || Boolean(pending) || !detail.trim()} onClick={() => start(review, "resolved")}>Resolve</button>}
      </li>)}</ul>}
    </section></TabPanel>}
    </div>
    </>}
  </main></WorkspaceShell>;
}
