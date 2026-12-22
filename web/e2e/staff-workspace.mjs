// Run against a server started with FRONT_DESK_ACCESS_MODE=staff and
// FRONT_DESK_DEMO_STAFF_LOGIN=1 and FRONT_DESK_ATTACHMENT_DIR set to a disposable
// directory on a fresh database.
import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";

const baseURL = "http://127.0.0.1:8080";
const json = { "Content-Type": "application/json" };

async function openTab(page, name) {
  await page.getByRole("tab", { name, exact: true }).click();
  await page.getByRole("tabpanel", { name, exact: true }).waitFor();
}
async function signIn(page, label, tab) {
  await page.goto(`${baseURL}/staff/`);
  await page.getByRole("button", { name: label, exact: true }).click();
  await page.getByRole("button", { name: "Sign out" }).waitFor();
  if (tab) await openTab(page, tab);
}
async function signOut(page) {
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.getByRole("heading", { name: "Sign in with a synthetic staff account" }).waitFor();
}

test("staff sign in, declare an absence, and draft an absence notice", { timeout: 90_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(10_000);
    const date = "2031-03-03";

    // The signed-out workspace offers only the synthetic accounts.
    await page.goto(`${baseURL}/staff/`);
    await page.getByRole("heading", { name: "Sign in with a synthetic staff account" }).waitFor();
    assert.equal(await page.getByRole("button", { name: "Sign out" }).count(), 0);

    // An administrator publishes an absence template and declares the absence.
    const summaryResponse = page.waitForResponse(response => response.url().includes("/api/scheduling/cancellation-summary") && response.status() === 200);
    await page.getByRole("button", { name: "Demo scheduling administrator", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    const schedulingOverview = page.getByRole("tabpanel", { name: "Overview", exact: true });
    await schedulingOverview.getByText("Scheduling overview").waitFor();
    await summaryResponse;
    assert.equal(await schedulingOverview.getByRole("button", { name: "Refresh facility date", exact: true }).count(), 1);
    assert.equal(await schedulingOverview.getByRole("button", { name: "Refresh figures", exact: true }).count(), 1);
    assert.equal(await schedulingOverview.getByRole("alert").count(), 0);
    // A network failure must not leave stale figures looking current.
    await page.route("**/api/scheduling/cancellation-summary", route => route.abort());
    await schedulingOverview.getByRole("button", { name: "Refresh figures" }).click();
    await schedulingOverview.getByRole("alert").waitFor();
    const reviewCard = schedulingOverview.locator(".stat-card").filter({ hasText: "Open cancellation reviews" });
    assert.equal(await reviewCard.locator("strong").textContent(), "–");
    await page.unroute("**/api/scheduling/cancellation-summary");
    await schedulingOverview.getByRole("button", { name: "Refresh figures" }).click();
    await schedulingOverview.getByRole("alert").waitFor({ state: "hidden" });
    await page.waitForFunction(() => [...document.querySelectorAll(".stat-card")].some(card => card.textContent.includes("Open cancellation reviews") && /^\d+$/.test(card.querySelector("strong")?.textContent ?? "")));
    assert.equal((await page.request.get(`${baseURL}/api/cancellation-reviews`)).status(), 403);
    await openTab(page, "Policy and absences");
    await page.getByLabel("Purpose").selectOption("absence");
    await page.getByLabel("Template text").fill("Your clinician is away that day. Reception will help you rebook.");
    await page.getByRole("button", { name: "Publish template" }).click();
    await page.getByText("Published.").waitFor();
    await page.getByLabel("Facility date").fill(date);
    await page.getByLabel("Provider", { exact: true }).selectOption("general");
    await page.getByRole("button", { name: "Declare absence" }).click();
    await page.getByText("Published.").waitFor();
    await signOut(page);

    // A receptionist books a visit for that day, then sees it as affected.
    await page.getByRole("button", { name: "Demo receptionist", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    const api = page.context().request;
    const session = await (await api.get(`${baseURL}/api/staff/session`)).json();
    const headers = { ...json, "X-CSRF-Token": session.csrfToken, "Demo-Instance": session.instance };
    const patientResponse = await api.post(`${baseURL}/api/patients`, { headers: { ...headers, "Idempotency-Key": "e2e-patient" }, data: { code: "7731", temporary: true } });
    assert.equal(patientResponse.status(), 201, await patientResponse.text());
    const patient = await patientResponse.json();
    const booked = await api.post(`${baseURL}/api/appointments`, { headers: { ...headers, "Idempotency-Key": "e2e-booking" }, data: { patientId: patient.id, service: "general", localTime: `${date}T09:00` } });
    assert.equal(booked.status(), 201, await booked.text());

    await page.reload();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await openTab(page, "Follow-up");
    await page.getByRole("tabpanel", { name: "Follow-up" }).getByLabel("Facility date").fill(date);
    await page.getByLabel("Provider for affected visits").selectOption("general");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByText(/A clinician absence is declared/).waitFor();
    const row = page.getByRole("listitem").filter({ hasText: "Demo Patient 7731" });
    await row.getByText(/clinician absent/).waitFor();
    await page.getByLabel("Absence message template").selectOption({ index: 1 });
    await row.getByRole("button", { name: "Draft absence notice" }).click();
    await page.getByText("Your clinician is away that day.").waitFor();
    await page.getByText("This draft has not been sent.").waitFor();
    // A draft belongs to the selected context and must not remain visible
    // when the receptionist switches to another facility date.
    await page.getByRole("tabpanel", { name: "Follow-up" }).getByLabel("Facility date").fill("2031-03-04");
    assert.equal(await page.getByRole("region", { name: "Prepared message" }).count(), 0);

    // A second booking that day; one click drafts a notice for every affected visit, and a repeat writes none.
    const secondResponse = await api.post(`${baseURL}/api/patients`, { headers: { ...headers, "Idempotency-Key": "e2e-patient-2" }, data: { code: "7732", temporary: true } });
    assert.equal(secondResponse.status(), 201, await secondResponse.text());
    const second = await secondResponse.json();
    const secondBooking = await api.post(`${baseURL}/api/appointments`, { headers: { ...headers, "Idempotency-Key": "e2e-booking-2" }, data: { patientId: second.id, service: "general", localTime: `${date}T10:00` } });
    assert.equal(secondBooking.status(), 201, await secondBooking.text());
    await page.reload();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await openTab(page, "Follow-up");
    await page.getByRole("tabpanel", { name: "Follow-up" }).getByLabel("Facility date").fill(date);
    await page.getByLabel("Provider for affected visits").selectOption("general");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByLabel("Absence message template").selectOption({ index: 1 });
    const all = page.getByRole("button", { name: "Draft absence notices for all 2 affected visits" });
    await all.click();
    await page.getByText("2 drafted, 0 already drafted, 0 failed. Nothing has been sent.").waitFor();
    const prepared = page.getByRole("list", { name: "Prepared absence notices" });
    await prepared.getByRole("listitem").filter({ hasText: "Demo Patient 7731" }).waitFor();
    await prepared.getByRole("listitem").filter({ hasText: "Demo Patient 7732" }).waitFor();
    assert.equal(await prepared.getByRole("listitem").count(), 2);
    await all.click();
    await page.getByText("0 drafted, 2 already drafted, 0 failed. Nothing has been sent.").waitFor();
    await signOut(page);
  } finally {
    await browser.close();
  }
});

test("a signed-in receptionist can use the front desk for the daily flow", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist");
    await page.goto(baseURL);
    await page.getByText("This creates a temporary demo chart without a confirmed identity. Use the staff workspace to register a named patient.").waitFor();
    await page.getByLabel("New demo patient code").fill("5521");
    const registrationRequest = page.waitForRequest(request => request.method() === "POST" && new URL(request.url()).pathname === "/api/patients");
    await page.getByRole("button", { name: "Register patient" }).click();
    assert.deepEqual((await registrationRequest).postDataJSON(), { code: "5521", temporary: true });
    await page.getByText("Patient registered.").waitFor();
    await page.getByLabel("Name, patient code or phone").fill("5521");
    await page.getByRole("button", { name: "Find patients" }).click();
    await page.getByLabel("Patient", { exact: true }).selectOption({ label: "Demo Patient 5521" });
    await page.getByLabel("Booking and queue date").fill("2031-04-07");
    await page.getByRole("button", { name: "Pick the next available time" }).click();
    assert.equal(await page.getByLabel("Time", { exact: true }).inputValue(), "08:00");
    await page.getByRole("button", { name: "Book appointment" }).click();
    await page.getByRole("link", { name: "Reschedule this appointment" }).click();
    await page.getByText("Find a replacement time for Demo Patient 5521").click();
    const availability = "**/api/availability?*";
    const noReplacement = route => route.fulfill({ json: [{ localTime: "09:00", policyVersion: 1, available: false, reason: "Full" }] });
    await page.route(availability, noReplacement);
    await page.getByLabel("Replacement date").fill("2031-04-08");
    await page.getByRole("button", { name: "Find times" }).click();
    const noTimes = page.getByRole("status").filter({ hasText: "No replacement times are available for this date." });
    await noTimes.waitFor();
    assert.equal(await page.getByRole("button", { name: "Move appointment" }).isDisabled(), true);
    await page.unroute(availability, noReplacement);
    await page.getByLabel("Replacement date").fill("2031-04-07");
    assert.equal(await noTimes.count(), 0, "changing the date clears the prior result");
    await page.getByRole("button", { name: "Find times" }).click();
    await page.getByLabel("Replacement time").selectOption("09:00");
    page.once("dialog", dialog => dialog.accept());
    await page.getByRole("button", { name: "Move appointment" }).click();
    await page.getByText("Appointment rescheduled.").waitFor();
    await page.goto(baseURL);
    await page.getByLabel("Booking and queue date").fill("2031-04-07");
    const row = page.getByRole("row").filter({ hasText: "Demo Patient 5521" })
      .filter({ has: page.getByRole("cell", { name: "Scheduled", exact: true }) });
    await row.getByRole("cell", { name: "Scheduled", exact: true }).waitFor();
    await row.getByRole("button", { name: "Check in" }).click();
    await page.getByRole("row").filter({ hasText: "Demo Patient 5521" }).getByText("Checked in", { exact: true }).waitFor();
  } finally {
    await browser.close();
  }
});

test("receptionist and identity steward split identity and caregiver decisions", { timeout: 90_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist", "Patients");
    const api = page.context().request;
    const session = await (await api.get(`${baseURL}/api/staff/session`)).json();
    const headers = { ...json, "X-CSRF-Token": session.csrfToken, "Demo-Instance": session.instance };
    const create = async (data) => {
      const response = await api.post(`${baseURL}/api/patients`, { headers: { ...headers, "Idempotency-Key": `e2e-reg-${data.code}` }, data });
      assert.equal(response.status(), 201, await response.text());
      return response.json();
    };
    const permanent = await create({ code: "6601", fullName: "Kiran Example" });
    const temporary = await create({ code: "6602", temporary: true });
    const open = async (code) => {
      await page.getByLabel("Name, patient code or phone").fill(code);
      await page.getByRole("button", { name: "Find patient" }).click();
      await page.getByRole("button", { name: "Open record" }).click();
    };

    // Receptionist: correct a birth date, record a phone, grant and suspend access.
    await open("kiran");
    await page.getByRole("heading", { name: /Kiran Example/ }).waitFor();
    await page.getByLabel("Corrected birth date").fill("1990-05-17");
    await page.getByLabel("Reason", { exact: true }).first().fill("Checked against the registration form");
    await page.getByRole("button", { name: "Record correction" }).click();
    await page.getByText("Birth date recorded.", { exact: true }).waitFor();
    await page.getByText("Recorded: 1990-05-17").waitFor();
    await page.getByLabel("Corrected birth date").fill("1990-05-18");
    await page.getByLabel("Reason", { exact: true }).first().fill("Corrected from synthetic identity document");
    await page.getByRole("button", { name: "Record correction" }).click();
    await page.getByText("Recorded: 1990-05-18").waitFor();
    await page.getByText(/1990-05-17 → 1990-05-18.*Corrected from synthetic identity document.*Staff ID:/).waitFor();
    await page.getByLabel("Phone number").fill("+919800000001");
    await page.getByRole("button", { name: "Add phone number" }).click();
    await page.getByText("Phone number recorded.").waitFor();
    await page.getByText("+919800000001 · self").waitFor();

    // A changed search must not leave actions for the previously selected chart.
    await page.getByLabel("Name, patient code or phone").fill("6602");
    assert.equal(await page.getByRole("group", { name: "Patient record actions" }).count(), 0);
    assert.equal(await page.getByText("+919800000001 · self").count(), 0);

    // A shared family number lists both charts and opens neither automatically.
    const shared = await api.post(`${baseURL}/api/patients/${temporary.id}/contacts`, {
      headers: { ...headers, "Idempotency-Key": "e2e-shared-family-phone" },
      data: { phone: "+919800000001", relationship: "parent" },
    });
    assert.equal(shared.status(), 201, await shared.text());
    const sharedContact = await shared.json();
    await page.getByLabel("Name, patient code or phone").fill("+919800000001");
    await page.getByRole("button", { name: "Find patient" }).click();
    const matches = page.getByRole("list", { name: "Matching patient records" });
    await matches.waitFor();
    await page.getByText("Choose a patient only after confirming their identity. A shared phone number does not identify one person.").waitFor();
    assert.equal(await matches.getByRole("button", { name: /Open record for/ }).count(), 2);
    assert.equal(await page.getByRole("heading", { name: /Kiran Example/ }).count(), 0);
    const anonymous = await browser.newContext();
    try {
      for (const path of ["/api/contacts/lookup?phone=%2B919800000001", `/api/patients/${temporary.id}/amendments`]) {
        const response = await anonymous.request.get(`${baseURL}${path}`);
        assert.equal(response.status(), 401, `unauthenticated access to ${path}`);
      }
    } finally {
      await anonymous.close();
    }
    await matches.getByRole("button", { name: /6601/ }).click();
    await page.getByRole("heading", { name: /Kiran Example/ }).waitFor();
    const retired = await api.post(`${baseURL}/api/patients/${temporary.id}/contacts/${sharedContact.id}/retire`, {
      headers: { ...headers, "Idempotency-Key": "e2e-retire-shared-family-phone" },
      data: { reason: "Synthetic test complete" },
    });
    assert.equal(retired.status(), 201, await retired.text());

    await open("+91 98000 00001");
    await page.getByRole("heading", { name: /Kiran Example/ }).waitFor();

    // Replace the number, then remove its replacement; both stay on record.
    await page.getByLabel("Reason to remove or replace a number").fill("Number changed");
    await page.getByLabel("Replacement number (for Replace)").fill("+919800000002");
    await page.getByRole("button", { name: "Replace +919800000001" }).click();
    await page.getByText("Phone number replaced.").waitFor();
    await page.getByText("+919800000002 · self").waitFor();
    await page.getByText("Earlier numbers kept on record").click();
    await page.getByText(/\+919800000001 · self · replaced · Number changed/).waitFor();
    await page.getByLabel("Reason to remove or replace a number").fill("Wrong person");
    await page.getByRole("button", { name: "Remove +919800000002" }).click();
    await page.getByText("Phone number removed.").waitFor();
    await page.getByText("No current phone numbers.").waitFor();
    await page.getByLabel("Caregiver (Demo Caregiver 0000)").fill("Demo Caregiver 0001");
    await page.locator("label", { hasText: "Relationship" }).locator("select").selectOption("spouse");
    await page.getByLabel("Verification reference").fill("Synthetic consent form 1");
    const expiry = new Date(Date.now() + 30 * 86_400_000).toISOString().slice(0, 16);
    await page.getByLabel("Access expires").fill(expiry);
    await page.getByRole("button", { name: "Grant access" }).click();
    await page.getByText("Caregiver access granted.", { exact: true }).waitFor();
    await page.getByLabel("Reason for suspend, revoke or reinstate").fill("Cutting access while we confirm");
    await page.getByRole("button", { name: "Suspend" }).click();
    await page.getByText("Access suspended.").waitFor();
    await page.getByText(/Only an identity steward can reinstate/).waitFor();
    assert.equal(await page.getByRole("button", { name: "Link charts" }).count(), 0);
    await page.getByText("Only an identity steward can reconcile a temporary chart.").waitFor();
    // A failed chart load must never expose the previous patient's details or drafts.
    await page.getByLabel("Corrected birth date").fill("1991-01-01");
    await page.route(`**/api/patients/${temporary.id}/amendments`, route => route.fulfill({ status: 503, contentType: "application/json", body: JSON.stringify({ error: "Synthetic load failure" }) }));
    await open("6602");
    await page.getByText("Synthetic load failure").waitFor();
    assert.equal(await page.getByText("Recorded: 1990-05-18").count(), 0);
    assert.equal(await page.getByLabel("Corrected birth date").count(), 0);
    await page.unroute(`**/api/patients/${temporary.id}/amendments`);
    await page.getByRole("button", { name: "Open record" }).click();
    await page.getByText("No birth date recorded.").waitFor();
    assert.equal(await page.getByLabel("Corrected birth date").inputValue(), "");
    await page.getByLabel("Name, patient code or phone").fill("+919800000001");
    await page.getByRole("button", { name: "Find patient" }).click();
    await page.getByText(/No matching patient records/).waitFor();
    await signOut(page);

    // Steward: reinstate the grant, then link the temporary chart.
    await signIn(page, "Demo identity steward", "Patients");
    await open("6601");
    await page.getByLabel("Reason for suspend, revoke or reinstate").fill("Authority confirmed");
    await page.getByRole("button", { name: "Reinstate" }).click();
    await page.getByText("Access reinstated.").waitFor();
    await page.getByLabel("Name, patient code or phone").fill("6602");
    await page.getByRole("button", { name: "Find patient" }).click();
    await page.getByRole("button", { name: "Open record" }).click();
    await page.getByLabel("Link this temporary chart to patient ID").fill(String(permanent.id));
    await page.getByRole("button", { name: "Compare charts" }).click();
    await page.getByText("Target chart already has 0 linked temporary charts. The counts above only describe each chart directly, not its linked charts.").waitFor();
    await page.getByLabel("I compared these identities and verified that they refer to the same patient.").check();
    await page.getByLabel("Reason", { exact: true }).last().fill("Same person confirmed at registration");
    await page.getByRole("button", { name: "Link charts" }).click();
    await page.getByText("Charts linked. No record was rewritten.").waitFor();
  } finally {
    await browser.close();
  }
});

test("a task is offered, accepted by the receiver and completed with a note", { timeout: 90_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(10_000);
    const other = await browser.newContext();
    const otherPage = await other.newPage();
    await signIn(otherPage, "Second demo receptionist", "Tasks");

    await signIn(page, "Demo receptionist", "Tasks");
    const api = page.context().request;
    const session = await (await api.get(baseURL + "/api/staff/session")).json();
    const headers = { ...json, "X-CSRF-Token": session.csrfToken, "Demo-Instance": session.instance };
    const registration = await api.post(baseURL + "/api/patients", { headers, data: { code: "6644", fullName: "Hari Example" } });
    assert.equal(registration.status(), 201);
    const patient = await registration.json();
    const booking = await api.post(baseURL + "/api/appointments", { headers, data: { patientId: patient.id, service: "general", localTime: "2031-03-15T09:00" } });
    assert.equal(booking.status(), 201);
    await page.getByText("Attach an appointment (optional)", { exact: true }).click();
    await page.getByLabel("Visit date").fill("2031-03-15");
    await page.getByLabel("Appointment", { exact: true }).selectOption(String((await booking.json()).id));
    await page.getByText(/Visit: Hari Example/).waitFor();
    await page.getByLabel("Title", { exact: true }).fill("Call the family about the rebooked visit");
    await page.getByLabel("Escalation contact (optional)").selectOption({ label: "Second demo receptionist" });
    await page.getByLabel("Due", { exact: true }).fill(new Date(Date.now() + 86_400_000).toISOString().slice(0, 16));
    await page.getByRole("button", { name: "Create task" }).click();
    await page.getByText("Task created.").waitFor();
    await page.getByRole("button", { name: "Load tasks" }).click();
    const task = page.getByRole("listitem").filter({ hasText: "Call the family about the rebooked visit" });
    await task.waitFor();
    await task.getByText(/Visit: Hari Example · Demo Patient 6644/).waitFor();
    await page.getByLabel("Search task titles").fill("does not match");
    await page.getByRole("button", { name: "Load tasks" }).click();
    await task.waitFor({ state: "hidden" });
    await page.getByLabel("Search task titles").fill("REBOOKED");
    await page.getByRole("button", { name: "Load tasks" }).click();
    await task.waitFor();
    await page.getByLabel("Only overdue tasks").check();
    await page.getByRole("button", { name: "Load tasks" }).click();
    await task.waitFor({ state: "hidden" });
    await page.getByLabel("Only overdue tasks").uncheck();
    await page.getByRole("button", { name: "Load tasks" }).click();
    await task.waitFor();
    await page.getByLabel("Colleague for handoff or escalation").selectOption({ label: "Second demo receptionist" });
    await task.getByRole("button", { name: "Offer handoff" }).click();
    await page.getByText(/You stay accountable until it is accepted/).waitFor();
    await task.getByText("owner you").waitFor();
    await task.getByText(/offered to Second demo receptionist/).waitFor();
    await task.getByText(/escalation contact Second demo receptionist/).waitFor();
    // Real persisted review and unavailable receiver coverage is in first-run.mjs.
    await page.route("**/api/task-notification-review", route => route.abort());
    await page.getByRole("status").filter({ hasText: "Notification review could not be refreshed" }).waitFor();
    await page.getByText("Review status is unavailable.", { exact: true }).waitFor();
    assert.equal(await page.getByText("Notification status is unavailable.", { exact: true }).count(), 0, "a failed review request must not hide the working inbox");
    await task.getByText("owner you").waitFor();
    await task.getByText(/escalation contact Second demo receptionist/).waitFor();
    await task.getByRole("button", { name: "Escalate", exact: true }).click();
    await page.getByText("Escalation recorded for the contact.").waitFor();
    await task.getByText(/· escalated/).waitFor();
    await task.getByText("owner you").waitFor();
    await page.getByRole("button", { name: "Load tasks" }).click();
    await page.getByText("Review status is unavailable.", { exact: true }).waitFor();
    await task.getByText("owner you").waitFor();
    await task.getByText(/escalation contact Second demo receptionist/).waitFor();
    await page.unroute("**/api/task-notification-review");
    await page.getByRole("button", { name: "Load tasks" }).click();
    await page.getByRole("status").filter({ hasText: "Notification review could not be refreshed" }).waitFor({ state: "hidden" });
    // A failed worklist refresh keeps accountability visible but prevents
    // actions based on an obsolete task version until a refresh succeeds.
    await page.route("**/api/tasks?**", route => route.abort());
    await page.getByRole("button", { name: "Load tasks" }).click();
    await page.getByText("The task list may be out of date. Load tasks to restore task actions.").waitFor();
    await task.getByText("owner you").waitFor();
    await task.getByText(/escalation contact Second demo receptionist/).waitFor();
    assert.equal(await task.getByRole("button", { name: "Withdraw offer" }).isDisabled(), true);
    await task.getByText("Evidence attachments", { exact: true }).click();
    assert.equal(await task.getByLabel("Evidence title").count(), 0, "stale ownership must not enable evidence uploads");
    await page.unroute("**/api/tasks?**");
    await page.getByRole("button", { name: "Load tasks" }).click();
    await page.getByText("The task list may be out of date. Load tasks to restore task actions.").waitFor({ state: "hidden" });
    assert.equal(await task.getByRole("button", { name: "Withdraw offer" }).isEnabled(), true);
    await page.route("**/api/tasks/*/actions", route => route.fulfill({ status: 409, json: { error: "Task changed. Reload and try again." } }));
    await task.getByRole("button", { name: "Withdraw offer" }).click();
    await page.getByRole("alert").filter({ hasText: "Task changed. Reload and try again." }).waitFor();
    await page.getByText("The task list may be out of date. Load tasks to restore task actions.").waitFor();
    assert.equal(await task.getByRole("button", { name: "Withdraw offer" }).isDisabled(), true);
    await page.unroute("**/api/tasks/*/actions");
    await page.getByRole("button", { name: "Load tasks" }).click();
    await page.getByText("The task list may be out of date. Load tasks to restore task actions.").waitFor({ state: "hidden" });
    assert.equal(await task.getByRole("button", { name: "Withdraw offer" }).isEnabled(), true);
    await task.getByLabel("Evidence title").waitFor();
    await task.getByText("Task history", { exact: true }).click();
    await task.getByText(/handoff offered · .* → Second demo receptionist/).waitFor();
    assert.deepEqual(await page.getByLabel("Colleague for handoff or escalation").locator("option").allTextContents(), ["Choose a colleague", "Second demo receptionist"]);

    await otherPage.getByRole("button", { name: "Load tasks" }).click();
    const inboxItem = otherPage.getByRole("heading", { name: "Notification intents for you" }).locator("xpath=following-sibling::ul[1]/li").first();
    const acknowledge = inboxItem.getByRole("button", { name: "Acknowledge", exact: true });
    await acknowledge.waitFor();
    await otherPage.waitForFunction(button => !button.disabled, await acknowledge.elementHandle());
    await acknowledge.click();
    await inboxItem.getByRole("button", { name: "Acknowledged", exact: true }).waitFor();
    assert.equal(await inboxItem.getByRole("button", { name: "Acknowledged", exact: true }).isDisabled(), true, "acknowledged notifications cannot be acknowledged again");
    await inboxItem.getByRole("button", { name: "Show task" }).click();
    await otherPage.getByText("Showing the task linked to the notification. Load tasks to return to the worklist.").waitFor();
    const offered = otherPage.getByRole("listitem").filter({ hasText: "Call the family about the rebooked visit" });
    await offered.getByText(/Visit: Hari Example · Demo Patient 6644/).waitFor();
    await offered.getByText(/offered to you/).waitFor();
    await offered.getByRole("button", { name: "Accept" }).click();
    await otherPage.getByText(/You are now accountable/).waitFor();
    await otherPage.getByLabel("Note (required to complete or cancel)").fill("Family reached by phone");
    await offered.getByRole("button", { name: "Complete task: Call the family about the rebooked visit" }).click();
    await otherPage.getByText("Task completed.").waitFor();
  } finally {
    await browser.close();
  }
});

test("cross-script registration requires review without creating another chart", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch({ headless: true });
  try {
    const context = await browser.newContext();
    const page = await context.newPage();
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist", "Patients");
    const register = page.getByRole("region", { name: "Register a patient" });
    await register.getByLabel("Code for the new chart").fill("7761");
    await register.getByLabel("Full name").fill("Mira Das Amar");
    await register.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Registered Demo Patient 7761.").waitFor();
    await register.getByLabel("Code for the new chart").fill("7762");
    await register.getByLabel("Full name").fill("\u09ae\u09c0\u09b0\u09be \u09a6\u09be\u09b8 \u0985\u09ae\u09b0");
    await register.getByRole("button", { name: "Register patient" }).click();
    await register.getByRole("heading", { name: "Possible existing patient" }).waitFor();
    await register.getByText("Demo Patient 7761").waitFor();
    assert.equal(await page.getByText("Registered Demo Patient 7762.").count(), 0);
    const response = await context.request.get(`${baseURL}/api/patients?code=7762`);
    assert.equal(response.status(), 200);
    assert.deepEqual(await response.json(), []);
    await context.close();
  } finally {
    await browser.close();
  }
});

test("registration stops at a near match and the receptionist reviews it", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({ viewport: { width: 1280, height: 900 } });
    let page = await context.newPage();
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist", "Patients");
    let register = page.getByRole("region", { name: "Register a patient" });
    const fill = async (code, name, born) => {
      await register.getByLabel("Code for the new chart").fill(code);
      await register.getByLabel("Full name").fill(name);
      await register.getByLabel("Birth date (optional)").fill(born);
      await register.getByRole("button", { name: "Register patient" }).click();
    };
    await fill("7741", "Meera Nair", "2016-04-02");
    await page.getByText("Registered Demo Patient 7741.").waitFor();

    // An unnamed permanent chart cannot be submitted through the form.
    await register.getByLabel("Code for the new chart").fill("7742");
    await register.getByLabel("Full name").fill("");
    assert.equal(await register.getByRole("button", { name: "Register patient" }).isDisabled(), true);

    // A twin can share both name and birth date; no chart is selected automatically.
    await fill("7742", "Meera Nair", "2016-04-02");
    await register.getByRole("heading", { name: "Possible existing patient" }).waitFor();
    await register.getByText(/Twins and relatives can share details/).waitFor();
    assert.equal(await register.getByRole("list", { name: "Entered details and possible matches" }).getByRole("listitem").count(), 2);
    assert.equal(await page.getByText("Registered Demo Patient 7742.").count(), 0);

    // A Roman spelling variant is a review signal even when the date is missing.
    await fill("7742", "Mira Nair", "");
    await register.getByRole("heading", { name: "Possible existing patient" }).waitFor();
    await register.getByText("Demo Patient 7741").waitFor();
    assert.equal(await page.getByText("Registered Demo Patient 7742.").count(), 0);

    // A transposed name is presented for review without creating a chart.
    await fill("7742", "Meera Nari", "");
    await register.getByRole("heading", { name: "Possible existing patient" }).waitFor();
    await register.getByText("Demo Patient 7741").waitFor();
    assert.equal(await page.getByText("Registered Demo Patient 7742.").count(), 0);

    // Same name: nothing is created, the candidate is listed.
    await fill("7742", "  meera   nair ", "");
    await register.getByRole("heading", { name: "Possible existing patient" }).waitFor();
    await register.getByText("Demo Patient 7741").waitFor();
    assert.equal(await page.getByText("Registered Demo Patient 7742.").count(), 0);

    await register.getByText("Meera Nair", { exact: true }).waitFor();
    await register.getByText(/Birth date: 2016-04-02/).waitFor();
    // The candidate can be opened for comparison.
    await register.getByRole("button", { name: "Open record Demo Patient 7741" }).click();
    await page.getByText("Recorded: 2016-04-02").waitFor();

    // Editing identity details must discard the previous review and its reason.
    await register.getByLabel("Reason for a separate chart").fill("Previous review reason");
    await register.getByLabel("Birth date (optional)").fill("2011-09-09");
    assert.equal(await register.getByRole("heading", { name: "Possible existing patient" }).count(), 0);
    await register.getByRole("button", { name: "Register patient" }).click();
    await register.getByRole("heading", { name: "Possible existing patient" }).waitFor();
    assert.equal(await register.getByLabel("Reason for a separate chart").inputValue(), "");

    // The server limits the reason by UTF-8 bytes; explain and enforce that
    // limit before submitting even when the character count is under 500.
    await register.getByLabel("Reason for a separate chart").fill("é".repeat(251));
    assert.equal(await register.getByLabel("Reason for a separate chart").getAttribute("aria-invalid"), "true");
    assert.equal(await register.getByRole("button", { name: /different person/ }).isDisabled(), true);
    await register.getByText(/Maximum 500 UTF-8 bytes; 502 used/).waitFor();

    // After review, a different person is registered separately.
    await register.getByLabel("Reason for a separate chart").fill("Confirmed a different birth date");
    let releaseRegistration;
    let registrationIntercepted;
    const intercepted = new Promise(resolve => { registrationIntercepted = resolve; });
    const release = new Promise(resolve => { releaseRegistration = resolve; });
    await page.route("**/api/patients", async route => {
      if (route.request().method() !== "POST") return route.continue();
      registrationIntercepted();
      await release;
      await route.continue();
    });
    page.once("dialog", dialog => dialog.accept());
    await register.getByRole("button", { name: /different person/ }).click();
    await intercepted;
    assert.equal(await register.getByLabel("Reason for a separate chart").isDisabled(), true);
    assert.equal(await register.getByRole("button", { name: "Open record Demo Patient 7741" }).isDisabled(), true);
    releaseRegistration();
    await page.getByText("Registered Demo Patient 7742.").waitFor();
    await page.unroute("**/api/patients");

    // An unknown identity can be registered temporarily and reviewed by a steward.
    const target = (await (await page.context().request.get(`${baseURL}/api/patients?code=7741`)).json())[0];
    await register.getByLabel("Code for the new chart").fill("7743");
    await register.getByLabel("Temporary chart (identity not yet confirmed)").check();
    await register.getByText("Without a name, registration cannot check for similar names. Search using any known details before creating a temporary chart.").waitFor();
    const attempts = [];
    await page.context().route("**/api/patients", async route => {
      if (route.request().method() !== "POST") return route.continue();
      attempts.push(route.request().headers()["idempotency-key"]);
      if (attempts.length === 1) { await route.fetch(); return route.abort(); }
      if (attempts.length === 2) return route.fulfill({ status: 403, contentType: "application/json", body: JSON.stringify({ error: "Access temporarily denied" }) });
      return route.continue();
    });
    await register.getByRole("button", { name: "Register patient" }).click();
    await register.getByText(/retry the saved registration/i).waitFor();
    const replacement = await context.newPage();
    await page.close();
    page = replacement;
    page.setDefaultTimeout(10_000);
    await page.goto(baseURL + "/staff");
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await openTab(page, "Patients");
    register = page.getByRole("region", { name: "Register a patient" });
    await page.getByRole("button", { name: "Retry saved registration" }).click();
    await page.getByText(/Access temporarily denied/).waitFor();
    await page.getByRole("button", { name: "Retry saved registration" }).click();
    await page.getByText("Registered Demo Patient 7743.").waitFor();
    assert.equal(attempts.length, 3);
    assert.ok(attempts[0]);
    assert.equal(attempts[0], attempts[1]);
    assert.equal(attempts[0], attempts[2]);
    await page.context().unroute("**/api/patients");
    let interruptNextPage = false;
    await page.route("**/api/patients", route => {
      if (route.request().method() !== "POST") return route.continue();
      const body = route.request().postDataJSON();
      const second = body.reviewAfter === 10;
      if (second && interruptNextPage) { interruptNextPage = false; return route.abort(); }
      return route.fulfill({ status: 409, contentType: "application/json", body: JSON.stringify({ candidates: second ? [{ id: 11, alias: "Demo Patient 7801" }] : Array.from({ length: 10 }, (_, i) => ({ id: i + 1, alias: `Demo Patient ${7900 + i}` })), moreMatches: !second, reviewToken: "synthetic-review-token" }) });
    });
    await register.getByLabel("Code for the new chart").fill("7744");
    await register.getByLabel("Full name").fill("Common Name");
    await register.getByRole("button", { name: "Register patient" }).click();
    await register.getByText(/More possible matches exist/).waitFor();
    assert.equal(await register.getByRole("button", { name: /different person/ }).count(), 0);
    await register.getByRole("button", { name: "Load more possible matches" }).click();
    await register.getByText("Demo Patient 7801").waitFor();
    assert.equal(await register.getByRole("button", { name: "Open record" }).count(), 11);
    await register.getByLabel("Reason for a separate chart").fill("Confirmed a different identity");
    assert.equal(await register.getByRole("button", { name: /different person/ }).isEnabled(), true);
    // A recovered later-page request cannot substitute for pages lost on reload.
    interruptNextPage = true;
    await register.getByRole("button", { name: "Register patient" }).click();
    await register.getByRole("button", { name: "Load more possible matches" }).click();
    await register.getByText(/retry the saved registration/i).waitFor();
    await page.reload();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await openTab(page, "Patients");
    register = page.getByRole("region", { name: "Register a patient" });
    await register.getByRole("button", { name: "Retry saved registration" }).click();
    await register.getByText(/Review was interrupted/).waitFor();
    assert.equal(await register.getByRole("button", { name: /different person/ }).count(), 0);
    await page.unroute("**/api/patients");
    await page.getByLabel("Name, patient code or phone").fill("7743");
    await page.getByRole("button", { name: "Find patient" }).click();
    await page.getByRole("button", { name: "Open record" }).click();
    const attachments = page.getByRole("region", { name: "Attachments" });
    await attachments.getByLabel("Title").fill("Synthetic prior report");
    await attachments.getByLabel("PDF, PNG or JPEG (maximum 10 MB)").setInputFiles({ name: "report.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.7 synthetic") });
    await attachments.getByRole("button", { name: "Upload attachment" }).click();
    await attachments.getByText("Attachment uploaded.").waitFor();
    await signOut(page);
    await signIn(page, "Demo identity steward", "Patients");
    await page.getByLabel("Name, patient code or phone").fill("7743");
    await page.getByRole("button", { name: "Find patient" }).click();
    await page.getByRole("button", { name: "Open record" }).click();
    await page.getByLabel("Link this temporary chart to patient ID").fill(String(target.id));
    await page.getByRole("button", { name: "Compare charts" }).click();
    await page.getByRole("region", { name: "Source chart" }).getByText(/Temporary/).waitFor();
    await page.getByRole("region", { name: "Target chart" }).getByText(/Permanent/).waitFor();
    await page.getByText(/Lab staff can find linked orders using either chart/).waitFor();
    assert.equal(await page.getByRole("button", { name: "Link charts" }).isEnabled(), false);
    await page.getByLabel("I compared these identities and verified that they refer to the same patient.").check();
    await page.getByLabel("Reason", { exact: true }).last().fill("é".repeat(251));
    await page.getByRole("alert").getByText("Shorten the reason before linking these charts.").waitFor();
    assert.equal(await page.getByRole("button", { name: "Link charts" }).isEnabled(), false);
    await page.getByLabel("Reason", { exact: true }).last().fill("Identity confirmed from synthetic records");
    await page.getByRole("button", { name: "Link charts" }).click();
    await page.getByText("Charts linked. No record was rewritten.").waitFor();
    await signOut(page);
    await signIn(page, "Demo receptionist", "Patients");
    await page.getByLabel("Name, patient code or phone").fill("7741");
    await page.getByRole("button", { name: "Find patient" }).click();
    await page.getByRole("button", { name: "Open record" }).click();
    const linkedAttachments = page.getByRole("region", { name: "Attachments" });
    await linkedAttachments.getByRole("link", { name: "Synthetic prior report" }).waitFor();
    await linkedAttachments.getByText("Originally recorded on Demo Patient 7743", { exact: false }).waitFor();
    await linkedAttachments.getByLabel("Title").fill("Synthetic permanent chart report");
    await linkedAttachments.getByLabel("PDF, PNG or JPEG (maximum 10 MB)").setInputFiles({ name: "permanent.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.7 synthetic permanent") });
    await linkedAttachments.getByRole("button", { name: "Upload attachment" }).click();
    await linkedAttachments.getByText("Attachment uploaded.").waitFor();
    await page.getByLabel("Name, patient code or phone").fill("7743");
    await page.getByRole("button", { name: "Find patient" }).click();
    await page.getByRole("button", { name: "Open record" }).click();
    const sourceAttachments = page.getByRole("region", { name: "Attachments" });
    await sourceAttachments.getByRole("link", { name: "Synthetic permanent chart report" }).waitFor();
    await sourceAttachments.getByText("Originally recorded on Demo Patient 7741", { exact: false }).waitFor();
    await sourceAttachments.getByLabel("Title").fill("Attempt on linked chart");
    await sourceAttachments.getByLabel("PDF, PNG or JPEG (maximum 10 MB)").setInputFiles({ name: "linked.pdf", mimeType: "application/pdf", buffer: Buffer.from("%PDF-1.7 synthetic linked") });
    await sourceAttachments.getByRole("button", { name: "Upload attachment" }).click();
    await sourceAttachments.getByRole("alert").getByText("This temporary chart is linked. Upload to the permanent patient chart instead.").waitFor();
  } finally {
    await browser.close();
  }
});

test("an administrator withdraws a mistaken absence and records an early return", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo scheduling administrator", "Policy and absences");
    const declare = async (date, reason) => {
      await page.getByLabel("Facility date", { exact: true }).fill(date);
      await page.getByLabel("Provider", { exact: true }).selectOption("general");
      await page.locator("select").filter({ has: page.locator("option[value=training]") }).first().selectOption(reason);
      await page.getByRole("button", { name: "Declare absence" }).click();
      await page.getByText("Published.").waitFor();
    };
    const list = page.getByRole("region", { name: "Declared absences" });
    const show = async (date) => {
      await list.getByLabel("Show absences on").fill(date);
      await list.getByRole("button", { name: "Show absences" }).click();
    };

    // A future declaration made in error is withdrawn; a corrected one can follow.
    await declare("2031-05-05", "sick");
    await show("2031-05-05");
    await list.getByText("in effect").waitFor();
    assert.equal(await list.getByRole("button", { name: /Record general return/ }).count(), 0);
    await list.getByLabel("Note for general").fill("Wrong clinician");
    await list.getByRole("button", { name: "Withdraw general absence" }).click();
    await page.getByText(/Absence withdrawn/).waitFor();
    await list.getByText("withdrawn (Wrong clinician)").waitFor();
    await declare("2031-05-05", "leave");
    await show("2031-05-05");
    await list.getByText("in effect").waitFor();

    // A started absence can end early.
    await declare("2020-01-06", "sick");
    await show("2020-01-06");
    await list.getByText("2020-01-06 · sick").waitFor();
    await list.getByLabel("Note for general").fill("Back at noon");
    await list.getByRole("button", { name: "Record general return" }).click();
    await page.getByText("Return recorded.").waitFor();
    await list.getByText("returned (Back at noon)").waitFor();
  } finally {
    await browser.close();
  }
});

test("staff sections are tabs with keyboard navigation and a shareable link", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({ viewport: { width: 375, height: 800 } });
    const page = await context.newPage();
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist");
    const names = await page.getByRole("tab").allTextContents();
    assert.deepEqual(names, ["Overview", "AI intake", "Queue", "Follow-up", "Patients", "Tasks", "Cancellation reviews"]);
    await page.getByRole("tab", { name: "Overview", exact: true }).waitFor();
    assert.equal(await page.getByRole("tab", { name: "Overview" }).getAttribute("aria-selected"), "true");
    await page.getByRole("heading", { name: "Overview", exact: true }).waitFor();
    await openTab(page, "Queue");
    assert.equal(await page.getByRole("tabpanel", { name: "Patients", includeHidden: true }).count(), 1);
    assert.equal(await page.getByRole("heading", { name: "Patient identity and caregiver access" }).isVisible(), false);

    // Arrow keys move and select; the choice is kept in the address for a shareable link.
    await page.getByRole("tab", { name: "Queue" }).focus();
    await page.keyboard.press("ArrowRight");
    assert.equal(await page.getByRole("tab", { name: "Follow-up" }).getAttribute("aria-selected"), "true");
    await page.keyboard.press("End");
    assert.equal(await page.getByRole("tab", { name: "Cancellation reviews" }).getAttribute("aria-selected"), "true");
    assert.ok(page.url().endsWith("#reviews"));
    // Browser history or an edited address changes the section without a reload.
    await page.evaluate(() => { window.location.hash = "tasks"; });
    await page.getByRole("heading", { name: "Shared tasks" }).waitFor();
    // A pasted link opens that section.
    const linked = await context.newPage();
    await linked.goto(`${baseURL}/staff/#patients`);
    await linked.getByRole("heading", { name: "Patient identity and caregiver access" }).waitFor();
    await linked.close();
    await signOut(page);

    // Roles see only their own sections.
    await page.getByRole("button", { name: "Demo reception viewer", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    assert.deepEqual(await page.getByRole("tab").allTextContents(), ["Overview", "Queue", "Follow-up", "Patients", "Cancellation reviews"]);
    assert.equal(await page.getByLabel("Action reason or evidence").count(), 0);
    await signOut(page);
    let reviewRequests = 0;
    await page.route("**/api/cancellation-reviews", async (route) => { reviewRequests++; await route.continue(); });
    await page.getByRole("button", { name: "Demo identity steward", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    assert.ok(reviewRequests > 0, "identity steward must load the review worklist");
    await openTab(page, "Cancellation reviews");
    await page.getByLabel("Action reason or evidence").waitFor();
    await openTab(page, "Follow-up");
    const followUp = page.getByRole("tabpanel", { name: "Follow-up" });
    await followUp.getByLabel("Facility date").fill("2031-03-03");
    await followUp.getByRole("button", { name: "Load follow-up" }).click();
    await followUp.getByRole("heading", { name: "Preparation messages" }).waitFor();
    await page.route("**/api/staff/session", async (route) => {
      if (route.request().method() === "DELETE") await route.fulfill({ status: 503 }); else await route.continue();
    });
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.getByText("Sign-out could not be confirmed. Try again.").waitFor();
    assert.equal(await page.getByRole("button", { name: "Sign out" }).count(), 1);
    await page.unroute("**/api/staff/session");
    await signOut(page);
    await page.getByRole("button", { name: "Demo scheduling administrator", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await openTab(page, "Policy and absences");
    assert.deepEqual(await page.getByRole("tab").allTextContents(), ["Overview", "Policy and absences"]);
  } finally {
    await browser.close();
  }
});

test("stores catalogue records an item without creating stock", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo stores manager", "Inventory");
    assert.deepEqual(await page.getByRole("tab").allTextContents(), ["Overview", "Inventory"]);
    await signOut(page);
    await page.getByRole("button", { name: "Demo stores viewer", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    assert.deepEqual(await page.getByRole("tab").allTextContents(), ["Overview", "Inventory"]);
    await openTab(page, "Inventory");
    await page.getByRole("heading", { name: "Stock and transfers" }).waitFor();
    assert.equal(await page.getByRole("button", { name: "Add item" }).count(), 0);
    assert.equal(await page.getByRole("button", { name: "Record receipt" }).count(), 0);
    assert.equal(await page.getByRole("button", { name: "Dispatch stock" }).count(), 0);
    await signOut(page);
    await page.getByRole("button", { name: "Demo stores manager", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await page.getByLabel("Name", { exact: true }).fill("Synthetic gauze");
    await page.getByLabel("Form", { exact: true }).fill("pad");
    await page.getByLabel("Strength", { exact: true }).fill("not applicable");
    await page.getByLabel("Base unit", { exact: true }).fill("pad");
    await page.getByRole("button", { name: "Add item" }).click();
    await page.getByRole("listitem").filter({ hasText: "Synthetic gauze" }).waitFor();
    await page.reload();
    await page.getByRole("listitem").filter({ hasText: "Synthetic gauze" }).waitFor();
    await page.getByLabel("Receipt item").selectOption({ label: "Synthetic gauze (pad)" });
    await page.getByLabel("Supplier").fill("Synthetic supplier");
    await page.getByLabel("Delivery reference").fill("DEL-001");
    await page.getByLabel("Lot", { exact: true }).fill("LOT-001");
    await page.getByLabel("Expiry").fill("2030-12-31");
    await page.getByLabel("Received quantity").fill("12");
    let receiptAttempts = 0;
    await page.route("**/api/inventory/receipts", async route => {
      if (route.request().method() !== "POST") return route.continue();
      receiptAttempts++;
      if (receiptAttempts === 1) { await route.fetch(); return route.abort(); }
      if (receiptAttempts === 2) return route.fulfill({ status: 403, contentType: "application/json", body: JSON.stringify({ error: "Session expired" }) });
      return route.continue();
    });
    await page.getByRole("button", { name: "Record receipt" }).click();
    await page.getByRole("button", { name: "Retry receipt request" }).click();
    await page.getByRole("alert").filter({ hasText: "Could not confirm" }).waitFor();
    await page.getByRole("button", { name: "Retry receipt request" }).click();
    const line = page.getByRole("listitem").filter({ hasText: "DEL-001" });
    await line.filter({ hasText: "awaiting inspection" }).waitFor();
    await line.getByRole("button", { name: "Approve Synthetic gauze" }).click();
    await line.filter({ hasText: "item approved" }).waitFor();
    await line.getByRole("button", { name: /Inspect receipt/ }).click();
    await page.getByLabel("Accepted", { exact: true }).fill("10");
    await page.getByLabel("Quarantined", { exact: true }).fill("2");
    await page.getByLabel("Inspection note").fill("Synthetic inspection");
    await page.getByRole("button", { name: "Save inspection" }).click();
    await line.filter({ hasText: "accepted 10, quarantined 2, rejected 0" }).waitFor();
    await page.getByRole("button", { name: "Refresh stock and transfers" }).click();
    await page.getByLabel("Dispatch from central").selectOption({ label: "Synthetic gauze · LOT-001 · 10 pad" });
    await page.getByLabel("Destination").fill("Ward A");
    await page.getByLabel("Dispatch quantity").fill("8");
    await page.getByRole("button", { name: "Dispatch stock" }).click();
    const transfer = page.getByRole("listitem").filter({ hasText: "dispatched 8 pad" });
    await transfer.filter({ hasText: "in transit" }).waitFor();
    await transfer.getByRole("button", { name: /Receive transfer/ }).click();
    await page.getByLabel("Actually received").fill("5");
    await page.getByRole("button", { name: "Record transfer receipt" }).click();
    await transfer.filter({ hasText: "received 5, missing 3" }).waitFor();
    const discrepancy = page.getByRole("listitem").filter({ hasText: "missing 3 pad" });
    await discrepancy.getByLabel("Follow-up note").fill("Investigating shortage");
    await discrepancy.getByRole("button", { name: "Claim discrepancy" }).click();
    await discrepancy.filter({ hasText: "Investigating shortage" }).waitFor();
    await discrepancy.getByLabel("Resolution note").fill("Documented shortage");
    await discrepancy.getByRole("button", { name: "Resolve discrepancy" }).click();
    await discrepancy.filter({ hasText: "resolved: Documented shortage" }).waitFor();
    await page.reload();
    await page.getByRole("listitem").filter({ hasText: "resolved: Documented shortage" }).waitFor();
  } finally { await browser.close(); }
});

test("AI intake assistant suggests urgency and never lowers a red flag", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist", "AI intake");
    await page.getByLabel("Reason for visit").fill("Sudden chest pain and short of breath");
    await page.getByRole("button", { name: "Suggest", exact: true }).click();
    const result = page.getByRole("status").filter({ hasText: "Possible emergency" });
    await result.waitFor();
    assert.match(await result.textContent(), /Chest pain/);
    assert.match(await result.textContent(), /not a diagnosis/);
    await page.getByLabel("Reason for visit").fill("Mild cough and sore throat for two days");
    assert.equal(await page.locator(".ai-result").count(), 0, "editing the reason must clear the previous suggestion");
    assert.equal(await page.locator(".handoff-print").count(), 0, "editing must also clear the printable handoff");
    await page.getByRole("button", { name: "Mild cough and sore throat for two days" }).click();
    await page.getByText("No warning signs found").waitFor();
    assert.equal(await page.getByText("Possible emergency").count(), 0);
  } finally {
    await browser.close();
  }
});

test("language follows the browser preference and can be changed from the menu", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({ locale: "bn-BD" });
    const page = await context.newPage();
    page.setDefaultTimeout(10_000);
    await page.goto(`${baseURL}/staff/`);
    await page.getByRole("button", { name: "Demo receptionist", exact: true }).click();
    await page.getByRole("tab", { name: "সারসংক্ষেপ" }).waitFor();
    assert.equal(await page.locator("html").getAttribute("lang"), "bn");
    await page.getByRole("tab", { name: "এআই ইনটেক" }).click();
    await page.getByLabel("আসার কারণ").fill("হঠাৎ বুকে ব্যথা এবং শ্বাসকষ্ট");
    await page.getByRole("button", { name: "প্রস্তাব দিন", exact: true }).click();
    await page.getByText("সম্ভাব্য জরুরি অবস্থা").waitFor();
    await page.getByRole("tab", { name: "সারি", exact: true }).click();
    await page.getByRole("heading", { name: "বহির্বিভাগের সারি" }).waitFor();
    await page.getByRole("button", { name: "বহির্বিভাগের সারি লোড করুন" }).waitFor();
    await page.getByRole("tab", { name: "রোগী", exact: true }).click();
    await page.getByRole("heading", { name: "রোগীর পরিচয় ও পরিচর্যাকারীর প্রবেশাধিকার" }).waitFor();
    await page.getByRole("heading", { name: "রোগী নিবন্ধন করুন" }).waitFor();
    await page.getByLabel("নাম, রোগীর কোড বা ফোন").fill("9999");
    await page.getByRole("button", { name: "রোগী খুঁজুন", exact: true }).click();
    await page.getByText("কোনো রোগীর রেকর্ড মেলেনি। খোঁজ যাচাই করে আবার চেষ্টা করুন।").waitFor();
    await page.getByRole("tab", { name: "ফলো-আপ", exact: true }).click();
    await page.getByRole("heading", { name: "রিসেপশন ফলো-আপ" }).waitFor();
    await page.getByLabel("সুবিধার তারিখ").fill("2039-01-01");
    await page.getByRole("button", { name: "ফলো-আপ লোড করুন" }).click();
    await page.getByText("কোনো অমীমাংসিত বিলম্ব নেই।").waitFor();
    await page.getByText("পুনরায় যোগাযোগের কাজ নেই।").waitFor();
    await page.getByRole("tab", { name: "কাজ", exact: true }).click();
    await page.getByRole("heading", { name: "যৌথ কাজ" }).waitFor();
    await page.getByRole("button", { name: "কাজ তৈরি করুন" }).waitFor();
    await page.getByRole("button", { name: "কাজ লোড করুন" }).click();
    await page.getByRole("heading", { name: "আপনার জন্য বিজ্ঞপ্তির অনুরোধ" }).waitFor();
    // The menu overrides the browser preference and the choice is remembered.
    await page.getByLabel("Language / ভাষা").selectOption("en");
    await page.getByRole("tab", { name: "Overview" }).waitFor();
    await page.reload();
    await page.getByRole("tab", { name: "Overview" }).waitFor();
    assert.equal(await page.locator("html").getAttribute("lang"), "en");
  } finally {
    await browser.close();
  }
});

test("inventory screen is available in Bengali", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({ locale: "bn-BD" });
    const page = await context.newPage();
    page.setDefaultTimeout(10_000);
    await page.goto(`${baseURL}/staff/`);
    await page.getByRole("button", { name: "Demo stores manager", exact: true }).click();
    await page.getByRole("tab", { name: "ইনভেন্টরি", exact: true }).click();
    await page.getByRole("heading", { name: "কৃত্রিম ইনভেন্টরি ক্যাটালগ" }).waitFor();
    await page.getByRole("heading", { name: "মজুত ও স্থানান্তর" }).waitFor();
    await page.getByRole("heading", { name: "সরবরাহকারীর রসিদ ও পরিদর্শন" }).waitFor();
    await page.getByRole("button", { name: "আইটেম যোগ করুন" }).waitFor();
    await page.getByRole("button", { name: "মজুত পাঠান" }).waitFor();
  } finally {
    await browser.close();
  }
});

test("AI intake shows a loading state while the suggestion is pending", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await page.route("**/api/ai/intake-assist", async route => { await new Promise(done => setTimeout(done, 1500)); await route.continue(); });
    await signIn(page, "Demo receptionist", "AI intake");
    await page.getByLabel("Reason for visit").fill("Mild cough and sore throat for two days");
    await page.getByRole("button", { name: "Suggest", exact: true }).click();
    await page.getByText("Checking safety rules and reading the reason…").waitFor();
    assert.equal(await page.getByLabel("Reason for visit").isDisabled(), true, "the reason cannot change during a pending suggestion");
    await page.locator(".ai-result").waitFor();
    assert.equal(await page.getByLabel("Reason for visit").isEnabled(), true);
    assert.equal(await page.getByText("Checking safety rules and reading the reason…").count(), 0);
  } finally {
    await browser.close();
  }
});

test("AI intake and the language menu fit a 375 px screen", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist", "AI intake");
    const fits = () => page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth);
    assert(await fits(), "intake page overflows before a result");
    const menu = page.getByLabel("Language / ভাষা");
    const box = await menu.boundingBox();
    assert(box && box.x >= 0 && box.x + box.width <= 375 && box.height >= 24, "language menu is off screen or too small");
    await page.getByLabel("Reason for visit").fill("Sudden chest pain and short of breath");
    await page.getByRole("button", { name: "Suggest", exact: true }).click();
    await page.locator(".ai-result").waitFor();
    assert(await fits(), "intake page overflows with a result");
  } finally {
    await browser.close();
  }
});

test("AI intake result can be printed as a handoff note without patient details", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await page.addInitScript(() => { window.print = () => { window.__printed = { printing: document.body.classList.contains("printing-handoff"), text: document.querySelector(".handoff-print")?.textContent ?? "" }; }; });
    await signIn(page, "Demo receptionist", "AI intake");
    await page.getByLabel("Reason for visit").fill("Sudden chest pain and short of breath");
    await page.getByRole("button", { name: "Suggest", exact: true }).click();
    await page.locator(".ai-result").waitFor();
    await page.getByRole("button", { name: "Print handoff note" }).click();
    const printed = await page.evaluate(() => window.__printed);
    assert.equal(printed.printing, true);
    assert(/emergency/i.test(printed.text) && /Synthetic demo only/.test(printed.text), printed.text);
    assert.equal(await page.evaluate(() => document.body.classList.contains("printing-handoff")), false);
  } finally {
    await browser.close();
  }
});

test("AI intake shows how much of the 500 character limit is used", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist", "AI intake");
    await page.getByText("0 / 500").waitFor();
    await page.getByLabel("Reason for visit").fill("Mild cough");
    await page.getByText("10 / 500").waitFor();
  } finally {
    await browser.close();
  }
});

test("overview shows a partial failure and keeps the visit queue usable on mobile", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    await page.route("**/api/tasks?status=open", route => route.fulfill({ status: 503, json: { error: "Unavailable" } }));
    await signIn(page, "Demo receptionist");
    await page.getByText("Some summary figures could not be loaded.").waitFor();
    await page.getByText("Tasks could not be loaded. Refresh to retry.").waitFor();
    assert.equal(await page.getByText("Nothing is overdue.").count(), 0);
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
    await page.getByRole("button", { name: "Open queue", exact: true }).click();
    await page.getByRole("heading", { name: "Outpatient queue" }).waitFor();
    await signOut(page);
    let taskRequests = 0;
    await page.route("**/api/tasks?status=open", route => { taskRequests++; return route.continue(); });
    await page.getByRole("button", { name: "Demo reception viewer", exact: true }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await openTab(page, "Overview");
    await page.getByRole("heading", { name: "Overview", exact: true }).waitFor();
    assert.equal(taskRequests, 0);
    assert.equal(await page.getByText("Open tasks", { exact: true }).count(), 0);
  } finally {
    await browser.close();
  }
});

test("overview hourly chart filters by status and lists an hour's visits", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    const at = (hour) => new Date(Date.now() + hour * 3_600_000).toISOString();
    const visit = (id, alias, status, hour) => ({ id, instance: "x", alias, service: "general", startsAt: at(hour), status });
    await page.route(/\/api\/appointments\?date=/, route => route.fulfill({ json: [
      visit(1, "Demo Patient 1001", "scheduled", 1), visit(2, "Demo Patient 1002", "scheduled", 1),
      visit(3, "Demo Patient 1003", "checked_in", 1), visit(4, "Demo Patient 1004", "handed_off", 3),
    ] }));
    await signIn(page, "Demo receptionist");
    const panel = page.locator(".chart-panel");
    await panel.getByRole("heading", { name: "Appointments by hour" }).waitFor();
    assert.equal(await panel.locator(".hour-bar").count() >= 3, true);
    await panel.getByRole("button", { name: /^All 4/ }).waitFor();
    await panel.locator(".hour-bar", { has: page.locator("text.value", { hasText: "3" }) }).first().click();
    await panel.getByText("Demo Patient 1003").waitFor();
    await panel.getByRole("button", { name: /^scheduled 2/ }).click();
    assert.equal(await panel.getByText("Demo Patient 1003").count(), 0);
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
  } finally {
    await browser.close();
  }
});

test("daily briefing ranks today's counts and works without a model", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    const at = (hour) => new Date(Date.now() + hour * 3_600_000).toISOString();
    const visit = (id, status) => ({ id, instance: "x", alias: `Demo Patient ${1000 + id}`, service: "general", startsAt: at(id), status });
    await page.route(/\/api\/appointments\?date=/, route => route.fulfill({ json: [visit(1, "late"), visit(2, "checked_in"), visit(3, "scheduled")] }));
    let sent = "";
    page.on("request", request => { if (request.url().endsWith("/api/ai/daily-briefing")) sent = request.postData() ?? ""; });
    await signIn(page, "Demo receptionist");
    await page.getByRole("button", { name: "Make today's briefing" }).click();
    const panel = page.locator(".briefing");
    await panel.getByText("patients are late for their appointment").waitFor();
    await panel.getByText("patients are waiting at the desk").waitFor();
    assert.match(await panel.locator(".attention li").first().innerText(), /late/);
    assert.equal(/Demo Patient|alias|fullName/.test(sent), false);
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
  } finally {
    await browser.close();
  }
});

test("a doctor sees handed-off patients, signs a visit note and cannot change reception records", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    const at = (hour) => new Date(Date.now() + hour * 3_600_000).toISOString();
    const visit = (id, alias, fullName, status, hour, extra = {}) => ({ id, instance: "x", alias, fullName, service: "general", startsAt: at(hour), status, ...extra });
    await page.route(/\/api\/appointments\?date=/, async route => {
      const date = new URL(route.request().url()).searchParams.get("date");
      if (date === "2031-03-03") await new Promise(resolve => setTimeout(resolve, 1000));
      return route.fulfill({ json: date === "2031-03-04" ? [visit(5, "Demo Patient 1005", "Earlier Patient", "handed_off", -2)] : [
        visit(1, "Demo Patient 1001", "Anita Sharma", "handed_off", -2),
        visit(2, "Demo Patient 1002", "Ravi Das", "checked_in", -1, { waitingSince: at(-0.5) }),
        visit(3, "Demo Patient 1003", undefined, "scheduled", 2),
        visit(4, "Demo Patient 1004", undefined, "cancelled", 1),
      ] });
    });
    await signIn(page, "Demo doctor");
    assert.deepEqual(await page.getByRole("tab").allInnerTexts(), ["Overview", "Doctor view"]);
    await openTab(page, "Doctor view");
    const ready = page.locator(".overview-panel", { has: page.getByRole("heading", { name: "Handed off to you" }) });
    await ready.getByText("Anita Sharma · Demo Patient 1001").waitFor();
    assert.equal(await ready.getByText("Ravi Das").count(), 0);
    await page.locator(".overview-panel", { has: page.getByRole("heading", { name: "Checked in at the desk" }) }).getByText("Ravi Das").waitFor();
    await page.locator(".overview-panel", { has: page.getByRole("heading", { name: "Scheduled, not yet arrived" }) }).getByText("Demo Patient 1003").waitFor();
    assert.equal(await page.getByText("Demo Patient 1004").count(), 0, "cancelled visits are not listed");
    assert.equal(await page.getByRole("button", { name: /Check in|Hand off|Cancel/ }).count(), 0);
    const patientFilter = page.getByLabel("Filter visits by patient alias");
    await patientFilter.fill("patient 1002");
    assert.equal(await ready.getByText("Anita Sharma · Demo Patient 1001").count(), 0);
    await page.locator(".overview-panel", { has: page.getByRole("heading", { name: "Checked in at the desk" }) }).getByText("Ravi Das").waitFor();
    await ready.getByText("No visits match this patient alias.").waitFor();
    await patientFilter.fill("");
    await ready.getByText("Anita Sharma · Demo Patient 1001").waitFor();
    // A doctor signs one visit note for the handed-off visit. Once signed it is read-only.
    let signedNote = null;
    await page.route(/\/api\/appointments\/1\/visit-note$/, route => {
      if (route.request().method() === "POST") {
        const fields = JSON.parse(route.request().postData());
        signedNote = { id: 1, appointmentId: 1, body: `Complaint: ${fields.complaint}\n\nFindings: ${fields.findings}\n\nDiagnosis: ${fields.diagnosis}\n\nPlan: ${fields.plan}`, signedAt: new Date().toISOString() };
        return route.fulfill({ status: 201, json: signedNote });
      }
      return signedNote ? route.fulfill({ json: signedNote }) : route.fulfill({ status: 404, json: { error: "No signed note for this visit yet." } });
    });
    await page.route(/\/api\/appointments\/1\/visit-history(?:\?.*)?$/, route => {
      const offset = new URL(route.request().url()).searchParams.get("offset");
      const note = (id, body) => ({ id, appointmentId: 9, body, startsAt: new Date().toISOString(), signedAt: new Date().toISOString() });
      return route.fulfill({ json: offset ? [note(100, "Older synthetic note")] : Array.from({ length: 50 }, (_, i) => note(i + 1, i === 0 ? "Earlier synthetic note" : `Synthetic note ${i}`)) });
    });
    await page.route(/\/api\/appointments\/1\/prior-lab-results(?:\?.*)?$/, route => {
      const offset = new URL(route.request().url()).searchParams.get("offset");
      const result = (id, text) => ({ id, appointmentId: 9, testCode: "cbc", testName: "Complete blood count", result: text, startsAt: new Date().toISOString(), resultedAt: new Date().toISOString() });
      return route.fulfill({ json: offset ? [result(100, "Older synthetic lab result")] : Array.from({ length: 50 }, (_, i) => result(i + 1, i === 0 ? "Earlier synthetic lab result" : `Synthetic result ${i}`)) });
    });
    await ready.getByRole("button", { name: "Visit note", exact: true }).click();
    assert.equal(await patientFilter.isDisabled(), true, "filtering cannot discard an open note");
    const history = page.getByRole("region", { name: "Previous visit notes" });
    await history.getByRole("button", { name: "View previous notes" }).click();
    await history.getByText("Earlier synthetic note").waitFor();
    await history.getByRole("button", { name: "Next page" }).click();
    await history.getByText("Older synthetic note").waitFor();
    await history.getByRole("button", { name: "Previous page" }).click();
    await history.getByText("Earlier synthetic note").waitFor();
    const priorResults = page.getByRole("region", { name: "Previous lab results" });
    await priorResults.getByRole("button", { name: "View previous lab results" }).click();
    await priorResults.getByText("Earlier synthetic lab result").waitFor();
    await priorResults.getByRole("button", { name: "Next page" }).click();
    await priorResults.getByText("Older synthetic lab result").waitFor();
    await priorResults.getByRole("button", { name: "Previous page" }).click();
    await priorResults.getByText("Earlier synthetic lab result").waitFor();
    const note = page.locator(".visit-note");
    const sign = note.getByRole("button", { name: "Sign note", exact: true });
    await sign.waitFor();
    assert.equal(await sign.isDisabled(), true, "an empty note cannot be signed");
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      const complaint = note.getByLabel("Complaint", { exact: true });
      await complaint.focus();
      assert.equal(await complaint.evaluate((element) => element === document.activeElement), true);
      const focusStyle = await complaint.evaluate((element) => {
        const style = getComputedStyle(element);
        return style.outlineStyle !== "none" || style.boxShadow !== "none";
      });
      assert.equal(focusStyle, true, `visible focus at ${width}px`);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `no sideways scroll at ${width}px`);
    }
    await note.getByLabel("Complaint", { exact: true }).fill("Synthetic cough");
    await note.getByLabel("Findings", { exact: true }).fill("Chest clear");
    await note.getByLabel("Diagnosis", { exact: true }).fill("Synthetic diagnosis");
    await note.getByLabel("Plan", { exact: true }).fill("Follow up in two weeks");
    await sign.click();
    await note.getByText("This note cannot be changed.").waitFor();
    assert.equal(await note.getByLabel("Complaint", { exact: true }).count(), 0, "a signed note has no editor");
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
    // The server, not the page, denies writes.
    const api = page.context().request;
    const session = await (await api.get(`${baseURL}/api/staff/session`)).json();
    const headers = { ...json, "X-CSRF-Token": session.csrfToken, "Demo-Instance": session.instance, "Idempotency-Key": "doctor-denied" };
    assert.equal((await api.post(`${baseURL}/api/patients`, { headers, data: { code: "6601" } })).status(), 403);
    assert.equal((await api.get(`${baseURL}/api/outpatient-queue`)).status(), 200);
    assert.equal((await api.get(`${baseURL}/api/inventory/items`)).status(), 403);
    const olderRequest = page.waitForRequest(request => request.url().includes("/api/appointments?date=2031-03-03"));
    await page.getByLabel("Visit date").fill("2031-03-03");
    await olderRequest;
    await page.getByLabel("Visit date").fill("2031-03-04");
    await ready.getByText("Earlier Patient · Demo Patient 1005").waitFor();
    assert.equal(await ready.getByText("Anita Sharma · Demo Patient 1001").count(), 0, "visits from the previous date are hidden");
    await page.waitForTimeout(1200);
    await ready.getByText("Earlier Patient · Demo Patient 1005").waitFor();
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      const date = page.getByLabel("Visit date");
      await date.focus();
      assert.equal(await date.evaluate(element => element === document.activeElement), true);
      assert(await date.evaluate(element => { const style = getComputedStyle(element); return style.outlineStyle !== "none" || style.boxShadow !== "none"; }), `visible date focus at ${width}px`);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `no sideways scroll at ${width}px`);
    }

  } finally {
    await browser.close();
  }
});

test("stores manager checks a catalogue file, then imports only its accepted rows", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo stores manager", "Inventory");
    const panel = page.locator("section", { has: page.getByRole("heading", { name: "Import catalogue file", exact: true }) });
    await panel.getByLabel("CSV file contents").fill("name,form,strength,base_unit\nE2E Import Saline,solution,0.9%,ml\nE2E Import Bad,solution,1%,bolt\n");
    await panel.getByRole("button", { name: "Check file", exact: true }).click();
    await panel.getByText("Check only. Nothing was written.").waitFor();
    assert.equal(await page.getByRole("listitem").filter({ hasText: "E2E Import Saline" }).count(), 0, "a check writes nothing");
    await panel.getByRole("button", { name: "Import accepted rows", exact: true }).click();
    await panel.getByText(/Imported batch \d+/).waitFor();
    await panel.getByText("Unknown unit", { exact: false }).waitFor();
    await page.getByRole("listitem").filter({ hasText: "E2E Import Saline · 0.9% · solution · ml" }).waitFor();
    assert.equal(await page.getByRole("listitem").filter({ hasText: "E2E Import Bad" }).count(), 0, "a rejected row stays out");
  } finally {
    await browser.close();
  }
});

test("laboratory staff collect and result an ordered test", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    let order = { id: 900, appointmentId: 1, patient: "Demo Patient 1001", testCode: "cbc", status: "ordered", result: null, orderedAt: new Date().toISOString(), collectedAt: null, resultedAt: null };
    await page.route("**/api/lab/catalogue", (route) => route.fulfill({ json: [{ code: "cbc", name: "Complete blood count" }] }));
    await page.route(/\/api\/lab\/orders(?:\?.*)?$/, (route) => route.fulfill({ json: [order] }));
    await page.route("**/api/lab/orders/900/actions", (route) => {
      const input = JSON.parse(route.request().postData());
      order = input.action === "collect" ? { ...order, status: "collected", collectedAt: new Date().toISOString() } : { ...order, status: "resulted", result: input.result, resultedAt: new Date().toISOString() };
      return route.fulfill({ json: { status: order.status } });
    });
    await signIn(page, "Demo laboratory technician");
    const worklist = page.getByRole("region", { name: "Laboratory worklist" });
    await worklist.getByText("Demo Patient 1001").waitFor();
    assert.equal(await worklist.getByLabel("Result", { exact: true }).count(), 0, "result entry is unavailable before collection");
    await worklist.getByLabel("Patient alias on sample").fill("Demo Patient 1001");
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      const search = worklist.getByLabel("Patient alias", { exact: true });
      await search.focus();
      assert.equal(await search.evaluate((element) => element === document.activeElement), true);
      assert(await search.evaluate((element) => { const style = getComputedStyle(element); return style.outlineStyle !== "none" || style.boxShadow !== "none"; }), `search focus at ${width}px`);
      const button = worklist.getByRole("button", { name: "Mark collected" });
      await button.focus();
      assert.equal(await button.evaluate((element) => element === document.activeElement), true);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `worklist fits at ${width}px`);
    }
    await worklist.getByRole("button", { name: "Mark collected" }).click();
    await worklist.getByLabel("Result", { exact: true }).fill("Synthetic result");
    await worklist.getByRole("button", { name: "Record result" }).click();
    await worklist.getByLabel("Result", { exact: true }).waitFor({ state: "detached" });
    await worklist.locator(".lab-result").getByText("Synthetic result").waitFor();
    assert.equal(await worklist.getByLabel("Result", { exact: true }).count(), 0, "a recorded result has no editor");
  } finally { await browser.close(); }
});

test("laboratory worklist opens older pages", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await page.route(/\/api\/lab\/orders(?:\?.*)?$/, (route) => {
      const params = new URL(route.request().url()).searchParams;
      const offset = Number(params.get("offset") || 0);
      if (params.get("patient") === "Older") return route.fulfill({ json: [{ id: 1, appointmentId: 1, patient: "Older patient", testCode: "cbc", status: "resulted", result: null, orderedAt: new Date().toISOString(), collectedAt: null, resultedAt: null }] });
      if (params.get("status") === "ordered") return route.fulfill({ json: [] });
      const makeOrder = (id) => ({ id, appointmentId: 1, patient: offset ? "Older patient" : "Recent patient", testCode: "cbc", status: "resulted", result: null, orderedAt: new Date().toISOString(), collectedAt: null, resultedAt: null });
      return route.fulfill({ json: offset ? [makeOrder(1)] : Array.from({ length: 200 }, (_, index) => makeOrder(index + 2)) });
    });
    await signIn(page, "Demo laboratory technician");
    const worklist = page.getByRole("region", { name: "Laboratory worklist" });
    await worklist.getByRole("button", { name: "Next page" }).click();
    await worklist.getByText("Older patient").waitFor();
    await worklist.getByLabel("Patient alias", { exact: true }).fill("Older");
    await worklist.getByRole("button", { name: "Search", exact: true }).click();
    await worklist.getByText("Page 1", { exact: true }).waitFor();
    await worklist.getByText("Older patient").waitFor();
    assert.equal(await worklist.getByRole("button", { name: "Previous page" }).isDisabled(), true, "search resets pagination");
    await worklist.getByLabel("Patient alias", { exact: true }).fill("");
    await worklist.getByRole("button", { name: "Search", exact: true }).click();
    await worklist.getByText("Recent patient").first().waitFor();
    await worklist.getByRole("button", { name: "Next page" }).click();
    await worklist.getByText("Older patient").waitFor();
    await worklist.getByRole("button", { name: "Previous page" }).click();
    await worklist.getByText("Recent patient").first().waitFor();
    await worklist.getByLabel("Order status").selectOption("ordered");
    await worklist.getByText("No lab orders match these filters.").waitFor();
    assert.equal(await worklist.getByRole("button", { name: "Previous page" }).isDisabled(), true);
  } finally { await browser.close(); }
});

test("doctor orders a test and laboratory staff record a result", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    await signIn(page, "Demo receptionist");
    const api = page.context().request;
    const session = await (await api.get(`${baseURL}/api/staff/session`)).json();
    const headers = { ...json, "X-CSRF-Token": session.csrfToken, "Demo-Instance": session.instance };
    const patientResponse = await api.post(`${baseURL}/api/patients`, { headers: { ...headers, "Idempotency-Key": "lab-patient" }, data: { code: "9442", temporary: true } });
    assert.equal(patientResponse.status(), 201, await patientResponse.text());
    const patient = await patientResponse.json();
    const booking = await api.post(`${baseURL}/api/appointments`, { headers: { ...headers, "Idempotency-Key": "lab-visit" }, data: { patientId: patient.id, service: "general", localTime: "2037-03-03T10:00" } });
    assert.equal(booking.status(), 201, await booking.text());
    const visit = await booking.json();
    for (const status of ["checked_in", "handed_off"]) {
      const response = await api.patch(`${baseURL}/api/appointments/${visit.id}`, { headers, data: { status } });
      assert.equal(response.status(), 200, await response.text());
    }
    await signOut(page);
    await page.route(/\/api\/appointments\?date=/, (route) => route.fulfill({ json: [{ id: visit.id, instance: session.instance, alias: "Demo Patient 9442", service: "general", startsAt: new Date().toISOString(), status: "handed_off" }] }));
    await page.getByRole("button", { name: "Demo doctor", exact: true }).click();
    await openTab(page, "Doctor view");
    await page.getByRole("button", { name: "Visit note", exact: true }).click();
    const lab = page.getByRole("region", { name: "Visit lab orders" });
    await lab.getByLabel("Test").selectOption("cbc");
    await lab.getByRole("button", { name: "Order test" }).click();
    await lab.getByText("Lab test ordered.").waitFor();
    await lab.getByText("ordered", { exact: true }).waitFor();
    await signOut(page);
    await page.getByRole("button", { name: "Demo laboratory technician", exact: true }).click();
    const worklist = page.getByRole("region", { name: "Laboratory worklist" });
    const order = worklist.getByRole("listitem").filter({ hasText: "Demo Patient 9442" });
    await order.getByLabel("Patient alias on sample").fill("Demo Patient 9999");
    await order.getByRole("button", { name: "Mark collected" }).click();
    await worklist.getByRole("alert").filter({ hasText: "The sample alias does not match this order" }).waitFor();
    await order.getByText("ordered", { exact: true }).waitFor();
    await order.getByLabel("Sample problem").selectOption("wrong_label");
    await order.getByLabel("Problem note").fill("Synthetic label unclear");
    // Let the server commit, then simulate a lost response and a browser reload.
    await page.route(/\/api\/lab\/orders\/\d+\/recollection$/, async (route) => { await route.fetch(); await route.abort(); }, { times: 1 });
    await order.getByRole("button", { name: "Report sample problem" }).click();
    await worklist.getByRole("alert").waitFor();
    await page.reload();
    await openTab(page, "Laboratory");
    await worklist.getByRole("button", { name: "Retry lab request" }).click();
    await order.getByText("Recollection review open", { exact: false }).waitFor();
    assert.equal(await order.getByRole("button", { name: "Mark collected" }).count(), 0, "open review blocks collection");
    await order.getByLabel("Review note").fill("Label reviewed");
    await order.getByRole("button", { name: "Complete review" }).click();
    await order.getByLabel("Patient alias on sample").waitFor();
    await order.getByLabel("Patient alias on sample").fill("Demo Patient 9442");
    await order.getByRole("button", { name: "Mark collected" }).click();
    await order.getByLabel("Result").waitFor();
    await order.getByLabel("Sample problem").selectOption("wrong_container");
    await order.getByLabel("Problem note").fill("Synthetic container issue");
    await order.getByRole("button", { name: "Report sample problem" }).click();
    await order.getByText("Recollection review open", { exact: false }).waitFor();
    assert.equal(await order.getByLabel("Result", { exact: true }).count(), 0, "rejected collection cannot receive a result");
    await order.getByLabel("Review note").fill("Container reviewed");
    await order.getByRole("button", { name: "Complete review" }).click();
    await order.getByLabel("Patient alias on sample").fill("Demo Patient 9442");
    await order.getByRole("button", { name: "Mark collected" }).click();
    await order.getByLabel("Result").fill("Synthetic result");
    await order.getByRole("button", { name: "Record result" }).click();
    await order.getByLabel("Result").waitFor({ state: "detached" });
    await order.locator(".lab-result").getByText("Synthetic result").waitFor();
    await signOut(page);
    await page.getByRole("button", { name: "Demo doctor", exact: true }).click();
    await openTab(page, "Doctor view");
    await page.getByRole("button", { name: "Visit note", exact: true }).click();
    await page.getByRole("region", { name: "Visit lab orders" }).locator(".lab-result").getByText("Synthetic result").waitFor();
  } finally { await browser.close(); }
});

test("doctor selects the destination laboratory department", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    let posted = null;
    await page.route(/\/api\/appointments\?date=/, (route) => route.fulfill({ json: [{ id: 1, instance: "x", alias: "Demo Patient 1001", service: "general", startsAt: new Date().toISOString(), status: "handed_off" }] }));
    await page.route("**/api/lab/departments", (route) => route.fulfill({ json: [{ id: 123, name: "Central laboratory" }] }));
    await page.route("**/api/appointments/1/lab-orders", (route) => { posted = JSON.parse(route.request().postData()); return route.fulfill({ status: 201, json: { id: 1, status: "ordered" } }); });
    await signIn(page, "Demo doctor", "Doctor view");
    await page.getByRole("button", { name: "Visit note", exact: true }).click();
    const lab = page.getByRole("region", { name: "Visit lab orders" });
    const destination = lab.getByLabel("Laboratory department");
    await destination.selectOption("123");
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      await destination.focus();
      assert.equal(await destination.evaluate((element) => element === document.activeElement), true);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `lab destination fits at ${width}px`);
    }
    await lab.getByRole("button", { name: "Order test" }).click();
    await lab.getByText("Lab test ordered.").waitFor();
    assert.equal(posted.departmentId, 123);
  } finally { await browser.close(); }
});

test("pharmacist searches the approved catalogue", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    page.setDefaultTimeout(10_000);
    await page.route(/\/api\/pharmacy\/catalogue\?/, (route) => {
      const query = new URL(route.request().url()).searchParams.get("query");
      return route.fulfill({ json: query === "missing" ? [] : [{ id: 1, name: "Synthetic item", form: "tablet", strength: "10 mg", baseUnit: "tablet" }] });
    });
    await signIn(page, "Demo pharmacist");
    const panel = page.getByRole("tabpanel", { name: "Pharmacy" });
    await panel.getByText("Synthetic item").waitFor();
    await panel.getByText(/does not confirm stock availability/).waitFor();
    await panel.getByText("Search by item name, form, or strength.").waitFor();
    const search = panel.getByLabel("Search catalogue");
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      await search.focus();
      assert.equal(await search.evaluate((element) => element === document.activeElement), true);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `pharmacy fits at ${width}px`);
    }
    await search.fill("10 mg");
    const strengthRequest = page.waitForRequest(request => new URL(request.url()).pathname === "/api/pharmacy/catalogue" && new URL(request.url()).searchParams.get("query") === "10 mg");
    await panel.getByRole("button", { name: "Search", exact: true }).click();
    await strengthRequest;
    await panel.getByText("Synthetic item").waitFor();
    await search.fill("missing");
    await panel.getByRole("button", { name: "Search", exact: true }).click();
    await panel.getByText("No approved catalogue items match this search.").waitFor();
    assert.equal(await panel.getByText("Synthetic item").count(), 0);
  } finally { await browser.close(); }
});

test("bed planning shows uncertainty without changing bed records", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 800 } });
    await signIn(page, "Demo receptionist");
    const writes = [];
    page.on("request", request => { if (!["GET", "HEAD"].includes(request.method())) writes.push(request.url()); });
    await page.getByText("Explore a bed capacity scenario").click();
    await page.getByText(/not live bed status or a validated forecast/).waitFor();
    const general = page.getByRole("group", { name: "General beds" });
    const isolation = page.getByRole("group", { name: "Isolation beds" });
    await isolation.getByText(/Enter every assumption/).waitFor();
    for (const [label, value] of [["Physical beds", "10"], ["Staffed beds", "8"], ["Occupied beds", "7"], ["Minimum admissions", "0"], ["Maximum admissions", "3"], ["Minimum departures", "1"], ["Maximum departures", "2"], ["Minimum transfers in", "1"], ["Maximum transfers in", "1"], ["Minimum transfers out", "0"], ["Maximum transfers out", "0"], ["Vacated beds that can be cleaned", "1"]]) {
      await general.getByLabel(label, { exact: true }).fill(value);
    }
    await general.getByText("0–2", { exact: true }).waitFor();
    for (const [label, value] of [["Physical beds", "10"], ["Staffed beds", "8"], ["Occupied beds", "7"], ["Minimum admissions", "1"], ["Maximum admissions", "4"], ["Minimum departures", "1"], ["Maximum departures", "2"], ["Minimum transfers in", "0"], ["Maximum transfers in", "0"], ["Minimum transfers out", "0"], ["Maximum transfers out", "0"], ["Vacated beds that can be cleaned", "0"]]) {
      await isolation.getByLabel(label, { exact: true }).fill(value);
    }
    await isolation.getByText("0–3", { exact: true }).waitFor();
    await general.getByLabel("Staffed beds", { exact: true }).fill("11");
    await general.getByRole("alert").waitFor();
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), "scenario fits on a narrow screen");
    assert.deepEqual(writes, [], "scenario changes do not send write requests");
  } finally { await browser.close(); }
});

test("a nurse sees only reception handoffs in the read-only worklist", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
    page.setDefaultTimeout(10_000);
    await page.route("**/api/appointments?date=*", route => route.fulfill({ json: [
      { id: 1, instance: "synthetic", alias: "Demo Patient 1001", service: "general", startsAt: "2031-03-04T05:00:00Z", status: "handed_off" },
      { id: 2, instance: "synthetic", alias: "Demo Patient 1002", service: "general", startsAt: "2031-03-04T06:00:00Z", status: "scheduled" },
    ] }));
    await signIn(page, "Demo nurse", "Nursing worklist");
    await page.getByText("Demo Patient 1001").waitFor();
    assert.equal(await page.getByText("Demo Patient 1002").count(), 0);
    assert.equal(await page.getByRole("tab").count(), 1);
    assert.equal(await page.getByRole("button", { name: /Visit note|Collect|Order test/ }).count(), 0);
    assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), true);
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    await page.getByText("Demo Patient 1001").waitFor();
  } finally { await browser.close(); }
});
