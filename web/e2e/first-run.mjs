// Run against a server started WITHOUT FRONT_DESK_DEMO on a fresh database, with
// FRONT_DESK_SETUP_TOKEN=first-run-test-token-0001 and the web export in FRONT_DESK_WEB_DIR.
import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";

const baseURL = process.env.BASE_URL ?? "http://127.0.0.1:8080";
const token = process.env.FRONT_DESK_SETUP_TOKEN ?? "first-run-test-token-0001";

test("a new install: set up, add staff, staff sign in with their own password", { timeout: 180_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(10_000);

    // A transient setup-status failure can be retried without a page reload.
    let setupAvailable = false;
    await page.route("**/api/setup/status", route => setupAvailable ? route.continue() : route.fulfill({ status: 503 }));
    await page.goto(`${baseURL}/staff/`);
    await page.getByRole("alert").filter({ hasText: "The server could not be reached" }).waitFor();
    setupAvailable = true;
    await page.getByRole("button", { name: "Retry", exact: true }).click();
    await page.getByRole("heading", { name: "Set up Vaidyantra" }).waitFor();
    await page.unroute("**/api/setup/status");
    // A new install shows setup, never demo accounts.
    assert.equal(await page.getByRole("progressbar", { name: "Setup progress" }).getAttribute("value"), "1");
    assert.equal(await page.getByText(/demo|synthetic/i).count(), 0, "no demo wording on a real install");

    // The wizard must fit a 375px phone at every step (nothing is saved until the last step).
    const phone = await browser.newPage({ viewport: { width: 375, height: 800 } });
    await phone.goto(`${baseURL}/staff/`);
    const sideways = () => phone.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
    await phone.getByRole("heading", { name: "Set up Vaidyantra" }).waitFor();
    assert.ok((await sideways()) <= 0, "welcome step scrolls sideways at 375px");
    await phone.getByRole("button", { name: "Start" }).click();
    await phone.getByLabel("Setup token").fill(token);
    await phone.getByRole("button", { name: "Check token" }).click();
    await phone.getByLabel("Hospital or clinic name").waitFor();
    assert.ok((await sideways()) <= 0, "hospital step scrolls sideways at 375px");
    await phone.getByRole("button", { name: "Next" }).click();
    await phone.getByLabel("Hospital or clinic name").waitFor(); // required field blocks Next
    await phone.getByLabel("Hospital or clinic name").fill("x");
    await phone.getByRole("button", { name: "Next" }).click();
    await phone.getByLabel("Your name").waitFor();
    await phone.getByLabel("Your name").fill("x"); await phone.getByLabel("Username").fill("xyz");
    await phone.getByLabel("Password (at least 10 characters)").fill("1234567890a"); await phone.getByLabel("Repeat password").fill("1234567890a");
    await phone.getByRole("button", { name: "Next" }).click();
    await phone.getByRole("heading", { name: "Departments", exact: true }).waitFor();
    assert.ok((await sideways()) <= 0, "departments step scrolls sideways at 375px");
    await phone.close();

    // Welcome, then a wrong token is rejected before anything else is asked.
    await page.getByRole("button", { name: "Start" }).click();
    await page.getByRole("heading", { name: "Setup token" }).waitFor();
    await page.getByLabel("Setup token").fill("not-the-token-at-all");
    await page.getByRole("button", { name: "Check token" }).click();
    await page.getByRole("alert").filter({ hasText: "setup token is not correct" }).waitFor();
    await page.getByLabel("Setup token").fill(token);
    await page.getByRole("button", { name: "Check token" }).click();

    // Hospital profile.
    await page.getByRole("heading", { name: "Hospital", exact: true }).waitFor();
    await page.getByLabel("Hospital or clinic name").fill("Lakeside Clinic");
    await page.getByLabel("Type").selectOption("hospital");
    await page.getByLabel("Address (optional)").fill("12 Lake Road");
    await page.getByLabel("Phone (optional)").fill("+91 33 5550 0100");
    await page.getByLabel("Registration number (optional)").fill("REG-123");
    await page.getByRole("button", { name: "Next" }).click();

    // Administrator: mismatched passwords are caught on the spot.
    await page.getByRole("heading", { name: "Administrator", exact: true }).waitFor();
    await page.getByLabel("Your name").fill("Asha Rao");
    await page.getByLabel("Username").fill("asha");
    await page.getByLabel("Password (at least 10 characters)").fill("a long enough password");
    await page.getByLabel("Repeat password").fill("a different password");
    await page.getByRole("button", { name: "Next" }).click();
    await page.getByRole("alert").filter({ hasText: "do not match" }).waitFor();
    await page.getByLabel("Repeat password").fill("a long enough password");
    await page.getByRole("button", { name: "Next" }).click();

    // Departments: pick templates and add one of our own.
    await page.getByRole("heading", { name: "Departments", exact: true }).waitFor();
    await page.getByRole("checkbox", { name: "Laboratory" }).check();
    await page.getByLabel("Another department").fill("Day Care");
    await page.getByRole("button", { name: "Add", exact: true }).click();
    await page.getByLabel("Kind for Day Care").selectOption("inpatient");
    await page.getByRole("button", { name: "Next" }).click();

    // Review shows what will be created; going back keeps the entries.
    await page.getByRole("heading", { name: "Review" }).waitFor();
    await page.getByRole("listitem").filter({ hasText: "Day Care · Inpatient" }).waitFor();
    await page.getByText("Lakeside Clinic · Hospital").waitFor();
    await page.getByText("REG-123").waitFor();
    assert.equal(await page.getByRole("progressbar", { name: "Setup progress" }).getAttribute("value"), "6");
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), `review fits at ${width}px`);
    }
    await page.getByRole("button", { name: "Edit departments" }).click();
    await page.getByRole("checkbox", { name: "Laboratory" }).waitFor();
    await page.getByRole("button", { name: "Next" }).click();
    let arrivalRequests = 0;
    let arrivalsAvailable = false;
    await page.route("**/api/operations/recorded-arrivals", route => {
      arrivalRequests++;
      return !arrivalsAvailable ? route.fulfill({ status: 503 }) : route.fulfill({ json: { start: "2031-03-24", endExclusive: "2031-04-07", timeZone: "Asia/Kolkata", days: [] } });
    });
    await page.getByRole("button", { name: "Create administrator and continue" }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await page.getByText("Vaidyantra · Lakeside Clinic").waitFor();
    // Chrome only: rows of data left in a shared test database may legitimately say "Demo Patient".
    assert.equal(await page.locator("aside, header, h1, h2, .staff-role-summary").getByText(/demo|synthetic/i).count(), 0, "no demo wording once signed in");

    // The administrator lands on a dashboard, not an empty page.
    await page.getByText("Patients on record").waitFor();
    await page.getByRole("heading", { name: "Appointments per day" }).waitFor();

    // Nothing is public until the administrator opts in, and private fields never appear.
    const publicUrl = new URL("/api/public/facility", page.url()).href;
    assert.equal((await page.request.get(publicUrl)).status(), 404, "unlisted facility is not public");
    await page.getByRole("tab", { name: "Organization", exact: true }).click();
    await page.getByLabel(/Publish a public profile/).check();
    await page.getByRole("button", { name: "Save hospital details" }).click();
    await page.getByText("Hospital details saved.").waitFor();
    const listed = await page.request.get(publicUrl);
    assert.equal(listed.status(), 200);
    const listedText = await listed.text();
    assert(listedText.includes("Lakeside Clinic") && !listedText.includes("REG-123"), "public profile shows the name but not the registration number");
    // A patient creates an account, adds a dependent and asks for a visit; reception answers it.
    const patientContext = await browser.newContext();
    const patientPage = await patientContext.newPage();
    const accountRead = "**/api/customer/me";
    const failAccountRead = route => route.fulfill({ status: 503, json: { error: "Synthetic outage" } });
    await patientPage.route(accountRead, failAccountRead);
    await patientPage.goto(new URL("/account/", page.url()).href);
    await patientPage.getByRole("alert").filter({ hasText: "We could not check your account." }).waitFor();
    assert.equal(await patientPage.getByRole("heading", { name: "Sign in", exact: true }).count(), 0, "an unavailable account is not signed out");
    await patientPage.unroute(accountRead, failAccountRead);
    await patientPage.getByRole("button", { name: "Retry", exact: true }).click();
    await patientPage.getByRole("heading", { name: "Sign in", exact: true }).waitFor();
    await patientPage.getByRole("button", { name: "New here? Create an account" }).click();
    await patientPage.getByLabel("Your name").fill("Nila Roy");
    await patientPage.getByLabel("Email").fill("nila@example.test");
    await patientPage.getByLabel("Password", { exact: true }).fill("a long patient password");
    await patientPage.getByRole("button", { name: "Create account" }).click();
    await patientPage.getByRole("heading", { name: /Hello, Nila Roy/ }).waitFor();
    await patientPage.getByLabel("Name", { exact: true }).fill("Tiya Roy");
    await patientPage.getByLabel("Date of birth").fill("2019-03-04");
    await patientPage.getByRole("button", { name: "Add family member" }).click();
    await patientPage.getByText("Family member added.").waitFor();
    await patientPage.getByLabel("Who is it for?").selectOption({ label: "Tiya Roy" });
    await patientPage.getByLabel("Preferred date").fill(new Date(Date.now() + 86400000).toLocaleDateString("en-CA"));
    await patientPage.getByLabel("Reason for the visit").fill("Fever since yesterday");
    await patientPage.getByRole("button", { name: "Send request" }).click();
    await patientPage.getByText("Waiting for the clinic").waitFor();
    await page.getByRole("tab", { name: "Online requests", exact: true }).click();
    const online = page.getByRole("tabpanel", { name: "Online requests", exact: true });
    await online.getByText("Fever since yesterday").waitFor();
    await online.getByLabel("Reply to the patient").fill("Tomorrow 10:30, bring the vaccination card");
    await online.getByRole("button", { name: "Confirm", exact: true }).click();
    await online.getByText("No requests are waiting.").waitFor();
    await patientPage.reload();
    await patientPage.getByText("Confirmed", { exact: true }).waitFor();
    await patientPage.getByText(/bring the vaccination card/).waitFor();
    assert.equal((await patientPage.request.get(new URL("/api/booking-requests", page.url()).href)).status(), 401, "a patient session cannot read the reception list");
    await patientContext.close();
    await page.getByRole("tab", { name: "Overview", exact: true }).click();

    // Department figures: a new install has departments but no visits, and says so.
    await page.getByRole("tab", { name: "Departments", exact: true }).click();
    await page.getByRole("heading", { name: "Department figures" }).waitFor();
    await page.getByText("No visits are booked for this day.").waitFor();
    await page.getByRole("alert").filter({ hasText: "Arrival history is unavailable." }).waitFor();
    const requestsBeforeRetry = arrivalRequests;
    arrivalsAvailable = true;
    await page.getByRole("button", { name: "Retry", exact: true }).click();
    await page.getByText("No check-in events were recorded in this period. There is insufficient data for a forecast.").waitFor();
    assert(arrivalRequests > requestsBeforeRetry);

    // Departments from setup are listed; the administrator can add and switch them off.
    const failFacility = route => route.fulfill({ status: 503 });
    await page.route("**/api/facility", failFacility);
    await page.reload();
    await page.getByRole("tab", { name: "Organization", exact: true }).click();
    const organization = page.getByRole("tabpanel", { name: "Organization", exact: true });
    await organization.getByRole("alert").filter({ hasText: "The hospital settings could not be loaded." }).waitFor();
    await page.unroute("**/api/facility", failFacility);
    await organization.getByRole("button", { name: "Retry", exact: true }).click();
    await organization.getByRole("row").filter({ hasText: "Day Care" }).getByRole("cell", { name: "Inpatient", exact: true }).waitFor();
    assert.equal(await organization.getByLabel("Hospital or clinic name").inputValue(), "Lakeside Clinic");
    await organization.getByLabel("Contact email (optional)").fill("hello@lakeside.example");
    await organization.getByRole("button", { name: "Save hospital details" }).click();
    await organization.getByRole("status").filter({ hasText: "Hospital details saved" }).waitFor();
    await organization.getByRole("cell", { name: "Day Care", exact: true }).waitFor();
    await organization.getByLabel("Name", { exact: true }).fill("Pharmacy");
    await organization.locator("form").filter({ hasText: "Add department" }).locator("select").selectOption("pharmacy");
    await organization.getByRole("button", { name: "Add department" }).click();
    await organization.getByRole("cell", { name: "Pharmacy", exact: true }).first().waitFor();
    await organization.getByLabel("Name", { exact: true }).fill("pharmacy");
    await organization.getByRole("button", { name: "Add department" }).click();
    await organization.getByRole("alert").filter({ hasText: "already exists" }).waitFor();

    // The administrator adds a receptionist.
    await page.getByRole("tab", { name: "Team", exact: true }).click();
    const team = page.getByRole("tabpanel", { name: "Team", exact: true });
    await team.getByRole("button", { name: "Refresh", exact: true }).click();
    await team.getByRole("heading", { name: "Add a team member" }).waitFor();
    const form = team.locator("form").filter({ hasText: "Create account" });
    await form.getByLabel("Name", { exact: true }).fill("Ravi Kumar");
    await form.getByLabel("Username", { exact: true }).fill("ravi");
    await form.getByLabel("Role").selectOption("receptionist");
    await form.getByLabel("Department").selectOption({ label: "Reception" });
    await form.getByLabel("Temporary password").fill("temporary pass 1");
    await form.getByRole("button", { name: "Create account" }).click();
    await team.getByRole("status").filter({ hasText: "Account created" }).waitFor();
    const credentials = team.getByRole("region", { name: "New account sign-in details" });
    await credentials.getByText("temporary pass 1", { exact: true }).waitFor();
    await credentials.getByRole("button", { name: "Hide sign-in details" }).click();
    assert.equal(await credentials.count(), 0, "temporary credentials can be dismissed");
    await team.getByRole("cell", { name: "ravi", exact: true }).waitFor();
    assert.equal(await team.getByLabel("Department: Ravi Kumar").locator("option:checked").textContent(), "Reception");
    await team.getByLabel("Search team by name or username").fill("not-a-person");
    await team.getByRole("button", { name: "Search", exact: true }).click();
    await team.getByText("No team members found on this page.").waitFor();
    await team.getByLabel("Search team by name or username").fill("RAVI");
    await team.getByLabel("Role filter").selectOption("doctor");
    await team.getByRole("button", { name: "Search", exact: true }).click();
    await team.getByText("No team members found on this page.").waitFor();
    await team.getByLabel("Role filter").selectOption("receptionist");
    await team.getByLabel("Department filter").selectOption({ label: "Reception" });
    await team.getByRole("button", { name: "Search", exact: true }).click();
    await team.getByRole("cell", { name: "ravi", exact: true }).waitFor();

    // A failed password reset keeps the form and its value available for retry.
    const ravi = team.getByRole("cell", { name: "ravi", exact: true }).locator("..");
    await ravi.getByText("Department selection does not limit this role's other permissions in the current version.").waitFor();
    await ravi.getByRole("button", { name: "Reset password" }).click();
    const resetForm = team.locator("form").filter({ hasText: "Reset and sign them out" });
    await resetForm.getByText("Ravi Kumar", { exact: true }).waitFor();
    await resetForm.getByText("ravi", { exact: true }).waitFor();
    await resetForm.getByLabel("Temporary password").fill("temporary pass 1");
    let rejectReset = true;
    await page.route("**/api/staff/accounts/*", route => {
      if (route.request().method() === "PATCH" && rejectReset) {
        rejectReset = false;
        return route.fulfill({ status: 503, json: { error: "Reset temporarily unavailable." } });
      }
      return route.continue();
    });
    await resetForm.getByRole("button", { name: "Reset and sign them out" }).click();
    await team.getByRole("alert").filter({ hasText: "Reset temporarily unavailable." }).waitFor();
    assert.equal(await resetForm.getByLabel("Temporary password").inputValue(), "temporary pass 1");
    await resetForm.getByRole("button", { name: "Reset and sign them out" }).click();
    await team.getByRole("status").filter({ hasText: "Password reset." }).waitFor();
    assert.equal(await resetForm.count(), 0);
    const resetDetails = team.getByRole("region", { name: "Reset sign-in details" });
    await resetDetails.getByText("temporary pass 1", { exact: true }).waitFor();
    await team.getByRole("button", { name: "Refresh", exact: true }).click();
    await resetDetails.getByText("temporary pass 1", { exact: true }).waitFor();
    await resetDetails.getByRole("button", { name: "Hide reset details" }).click();
    assert.equal(await resetDetails.count(), 0);

    await page.route("**/api/staff/accounts/*/assignments", route => route.fulfill({ status: 503 }), { times: 1 });
    await ravi.getByRole("button", { name: "Assignments", exact: true }).click();
    const assignments = team.getByRole("region", { name: "Manage assignments" });
    await assignments.getByText("Ravi Kumar", { exact: true }).waitFor();
    await assignments.getByRole("alert").filter({ hasText: "Assignments could not be loaded." }).waitFor();
    await assignments.getByRole("button", { name: "Retry loading assignments" }).click();
    await assignments.getByText("Receptionist · Reception").waitFor();
    await assignments.getByLabel("Additional role").selectOption("doctor");
    await assignments.getByText("Without a department, this assignment can access only unassigned visits, subject to its role.").waitFor();
    await assignments.getByLabel("Assignment department").selectOption({ label: "Outpatient" });
    await assignments.getByRole("button", { name: "Add assignment" }).click();
    await assignments.getByText("Doctor · Outpatient").waitFor();
    await assignments.getByRole("listitem").filter({ hasText: "Doctor · Outpatient" }).getByText("This assignment can access visits in the selected department, subject to its role.").waitFor();
    await assignments.getByRole("listitem").filter({ hasText: "Receptionist · Reception" }).getByText("Department selection does not limit this role's other permissions in the current version.").waitFor();
    await assignments.getByRole("button", { name: "Close", exact: true }).click();
    // Navigate from a department to people with any active assignment there.
    await page.getByRole("tab", { name: "Organization", exact: true }).click();
    await organization.getByRole("button", { name: "View staff in Outpatient" }).click();
    await team.getByLabel("Assignment scope").locator('option[value="any"]:checked').waitFor({ state: "attached" });
    await team.getByLabel("Department filter").locator("option:checked").filter({ hasText: "Outpatient" }).waitFor({ state: "attached" });
    await team.getByRole("cell", { name: "ravi", exact: true }).waitFor();
    assert.equal(await team.getByLabel("Role filter").inputValue(), "");
    await team.getByLabel("Assignment scope").selectOption("any");
    await team.getByLabel("Role filter").selectOption("doctor");
    await team.getByLabel("Department filter").selectOption({ label: "Outpatient" });
    await team.getByRole("button", { name: "Search", exact: true }).click();
    await team.getByRole("cell", { name: "ravi", exact: true }).waitFor();
    // Removing the matching secondary assignment refreshes the applied search.
    await ravi.getByRole("button", { name: "Assignments", exact: true }).click();
    await assignments.getByRole("listitem").filter({ hasText: "Doctor · Outpatient" }).getByRole("button", { name: "Remove assignment" }).click();
    await team.getByText("No team members found on this page.").waitFor();
    await assignments.getByLabel("Additional role").selectOption("doctor");
    await assignments.getByLabel("Assignment department").selectOption({ label: "Outpatient" });
    await assignments.getByRole("button", { name: "Add assignment" }).click();
    await team.getByRole("cell", { name: "ravi", exact: true }).waitFor();
    await assignments.getByLabel("Additional role").selectOption("nurse");
    await assignments.getByLabel("Assignment department").selectOption({ label: "Day Care" });
    await assignments.getByRole("button", { name: "Add assignment" }).click();
    await assignments.getByText("Nurse · Day Care").waitFor();
    await assignments.getByLabel("Additional role").selectOption("bed_manager");
    await assignments.getByLabel("Assignment department").selectOption("");
    await assignments.getByRole("button", { name: "Add assignment" }).click();
    await assignments.getByText("Bed manager · No department").waitFor();
    await assignments.getByLabel("Additional role").selectOption("housekeeping");
    await assignments.getByLabel("Assignment department").selectOption({ label: "Day Care" });
    await assignments.getByRole("button", { name: "Add assignment" }).click();
    await assignments.getByText("Housekeeping · Day Care").waitFor();
    await assignments.getByRole("button", { name: "Close", exact: true }).click();

    // Setup is closed; the next visitor sees sign-in.
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.getByRole("heading", { name: "Sign in to Lakeside Clinic" }).waitFor();
    await page.getByLabel("Username").fill("ravi");
    await page.getByLabel("Password").fill("wrong password here");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await page.getByRole("alert").filter({ hasText: "Incorrect username or password" }).waitFor();

    // Ravi must replace the temporary password before anything else.
    await page.getByLabel("Password").fill("temporary pass 1");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await page.getByRole("heading", { name: "Choose your own password" }).waitFor();
    assert.equal(await page.getByRole("tab").count(), 0, "no workspace before the password is changed");
    await page.getByLabel("Temporary password").fill("temporary pass 1");
    await page.getByLabel("New password (at least 10 characters)").fill("ravis own password");
    await page.getByLabel("Repeat new password").fill("ravis own password");
    await page.getByRole("button", { name: "Save password" }).click();
    await page.getByRole("tab", { name: "Patients", exact: true }).waitFor();
    assert.equal(await page.getByRole("tab", { name: "Team", exact: true }).count(), 0, "a receptionist cannot manage staff");

    // Exercise review against persisted server state, including a colleague who
    // becomes unavailable after an offer. The admin is a separate session.
    const adminContext = await browser.newContext();
    const adminPage = await adminContext.newPage();
    await adminPage.goto(`${baseURL}/staff/`);
    await adminPage.getByLabel("Username").fill("asha");
    await adminPage.getByLabel("Password").fill("a long enough password");
    await adminPage.getByRole("button", { name: "Sign in", exact: true }).click();
    await adminPage.getByRole("button", { name: "Sign out" }).waitFor();
    const adminSession = await (await adminPage.request.get(`${baseURL}/api/staff/session`)).json();
    const adminHeaders = { "X-CSRF-Token": adminSession.csrfToken, "Content-Type": "application/json" };
    const createdColleague = await adminPage.request.post(`${baseURL}/api/staff/accounts`, { headers: adminHeaders, data: { name: "Unavailable colleague", username: "taskcolleague", role: "receptionist", password: "temporary pass 2" } });
    assert.equal(createdColleague.status(), 201, await createdColleague.text());
    const colleagueId = (await createdColleague.json()).staffId;
    let colleagueDisabled = false;
    try {
      // Remount the directory after adding the colleague.
      await page.reload();
      await page.getByRole("tab", { name: "Tasks", exact: true }).click();
      const tasks = page.getByRole("tabpanel", { name: "Tasks", exact: true });
      await tasks.getByLabel("Title", { exact: true }).fill("Unavailable colleague review");
      await tasks.getByLabel("Escalation contact (optional)").selectOption({ label: "Unavailable colleague" });
      await tasks.getByLabel("Due", { exact: true }).fill(new Date(Date.now() + 86_400_000).toISOString().slice(0, 16));
      await tasks.getByRole("button", { name: "Create task" }).click();
      await tasks.getByText("Task created.").waitFor();
      await tasks.getByRole("button", { name: "Load tasks" }).click();
      const row = tasks.getByRole("listitem").filter({ hasText: "Unavailable colleague review" });
      await row.waitFor();
      await tasks.getByLabel("Colleague for handoff or escalation").selectOption({ label: "Unavailable colleague" });
      await row.getByRole("button", { name: "Offer handoff" }).click();
      await row.getByText(/offered to Unavailable colleague/).waitFor();
      const disabled = await adminPage.request.patch(`${baseURL}/api/staff/accounts/${colleagueId}`, { headers: adminHeaders, data: { enabled: false } });
      assert.equal(disabled.status(), 204, await disabled.text());
      colleagueDisabled = true;
      // Accountability and the escalation action must remain usable at each
      // supported viewport, including with a keyboard on the narrow layout.
      for (const width of [375, 768, 1440]) {
        await page.setViewportSize({ width, height: 900 });
        await row.getByText("owner you").waitFor();
        await row.getByText(/escalation contact Unavailable colleague/).waitFor();
        assert.equal(await row.getByRole("button", { name: "Escalate", exact: true }).isVisible(), true);
        assert.equal(await page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth), true, `horizontal overflow at ${width}px`);
      }
      await page.setViewportSize({ width: 375, height: 900 });
      const escalate = row.getByRole("button", { name: "Escalate", exact: true });
      await escalate.focus();
      assert.equal(await escalate.evaluate(element => document.activeElement === element), true);
      await page.keyboard.press("Shift+Tab");
      await page.keyboard.press("Tab");
      assert.equal(await escalate.evaluate(element => document.activeElement === element), true, "escalation must be reachable by keyboard");
      await page.keyboard.press("Enter");
      await tasks.getByText("Escalation recorded for the contact.").waitFor();
      await page.setViewportSize({ width: 1280, height: 900 });

      const session = await (await page.request.get(`${baseURL}/api/staff/session`)).json();
      const headers = { "Content-Type": "application/json", "X-CSRF-Token": session.csrfToken, "Demo-Instance": session.instance };
      const list = await (await page.request.get(`${baseURL}/api/tasks?mine=1`)).json();
      const item = list.find(task => task.title === "Unavailable colleague review");
      assert.ok(item);
      const notificationList = () => page.request.get(`${baseURL}/api/tasks/${item.id}/notifications`).then(response => response.json());
      let notices = await notificationList();
      let notice = notices.find(entry => entry.purpose === "escalated");
      assert.ok(notice, "escalation intent must be persisted");
      // Record channel failures through the real endpoint. A worker may also
      // record an unavailable attempt, so re-read the authoritative state.
      let replayChecked = false;
      for (let i = 0; i < 3 && notice.state !== "review"; i++) {
        const key = `issue5-review-${item.id}-${i}`;
        const data = { outcome: "failed", reviewCycle: notice.reviewCycle };
        const send = () => page.request.post(`${baseURL}/api/task-notifications/${notice.id}/attempts`, { headers: { ...headers, "Idempotency-Key": key }, data });
        const report = await send();
        assert.equal(report.status(), 201, await report.text());
        const result = await report.json();
        const replay = await send();
        assert.equal(replay.status(), 200, await replay.text());
        assert.deepEqual(await replay.json(), result, "duplicate report must replay the original result");
        replayChecked = true;
        notices = await notificationList();
        notice = notices.find(entry => entry.id === notice.id);
      }
      assert.ok(replayChecked);
      assert.equal(notice.state, "review");
      assert.equal(notice.attempts, 3);
      assert.equal(notices.filter(entry => entry.purpose === "escalated").length, 1);
      const review = tasks.getByRole("listitem").filter({ hasText: `Task ${item.id}` }).filter({ hasText: "3 failed attempts" });
      await review.waitFor();
      await row.getByText("owner you").waitFor();
      await row.getByText(/escalation contact Unavailable colleague/).waitFor();
      await row.getByText(/offered to Unavailable colleague/).waitFor();
      const current = (await (await page.request.get(`${baseURL}/api/tasks?taskId=${item.id}`)).json())[0];
      assert.equal(current.status, "open");
      assert.equal(current.ownerStaffId, item.ownerStaffId);
      assert.equal(current.pendingOwnerId, colleagueId);
      assert.equal(current.escalationStaffId, colleagueId);
      assert.equal(current.version, item.version, "notification reports must not change the task");
      const history = await (await page.request.get(`${baseURL}/api/tasks/${item.id}/events`)).json();
      assert.equal(history.filter(event => event.action === "handoff_offered").length, 1);
      assert.equal(history.filter(event => event.action === "escalated").length, 1);
    } finally {
      if (colleagueDisabled) {
        const enabled = await adminPage.request.patch(`${baseURL}/api/staff/accounts/${colleagueId}`, { headers: adminHeaders, data: { enabled: true } });
        assert.equal(enabled.status(), 204, await enabled.text());
      }
      await adminContext.close();
    }
    await page.getByLabel("Switch assignment").selectOption({ label: "Doctor · Outpatient" });
    await page.getByRole("tab", { name: "Doctor view", exact: true }).waitFor();
    await page.getByText("These counts follow your current assignment's department; they do not indicate personal patient assignment.").waitFor();
    const currentAssignment = page.getByRole("region", { name: "Current assignment" });
    await currentAssignment.getByText("Doctor · Outpatient", { exact: false }).waitFor();
    await currentAssignment.getByText("This assignment can access visits in the selected department, subject to its role.").waitFor();
    await page.getByLabel("Switch assignment").selectOption({ label: "Receptionist · Reception" });
    await page.getByRole("tab", { name: "Patients", exact: true }).waitFor();
    await currentAssignment.getByText("Receptionist · Reception", { exact: false }).waitFor();

    // Register a patient: the server numbers the chart.
    await page.getByRole("tab", { name: "Patients", exact: true }).click();
    const patients = page.getByRole("tabpanel", { name: "Patients", exact: true });
    await patients.getByLabel("Full name").first().fill("Meera Das");
    await patients.getByRole("button", { name: "Register patient" }).click();
    await patients.getByText(/Registered Patient \d{4}/).waitFor();

    // Waitlist: add the patient, invite them to a released time, record the outcome.
    await page.getByRole("tab", { name: "Waitlist", exact: true }).click();
    const waitlist = page.getByRole("tabpanel", { name: "Waitlist", exact: true });
    // A slow response for an older date must not replace the current list.
    let releaseOld, oldStarted, oldFinished, oldSeen = false;
    const oldResponse = new Promise(resolve => { releaseOld = resolve; });
    const oldRequest = new Promise(resolve => { oldStarted = resolve; });
    const oldDelivered = new Promise(resolve => { oldFinished = resolve; });
    await page.route("**/api/waitlist?*", async route => {
      const date = new URL(route.request().url()).searchParams.get("date");
      if (date === "2090-01-01" && !oldSeen) { oldSeen = true; oldStarted(); await oldResponse; }
      const alias = date === "2090-01-01" ? "Old synthetic patient" : "Current synthetic patient";
      await route.fulfill({ json: [{ id: 1, patientId: 1, alias, service: "general", date, status: "waiting", position: 1 }] });
      if (date === "2090-01-01") oldFinished();
    });
    await page.route("**/api/waitlist/released?*", route => route.fulfill({ json: [] }));
    await waitlist.getByLabel("Date", { exact: true }).fill("2090-01-01");
    await oldRequest;
    await waitlist.getByLabel("Date", { exact: true }).fill("2090-01-02");
    await waitlist.getByText("Current synthetic patient").waitFor();
    releaseOld();
    await oldDelivered;
    await page.waitForTimeout(100);
    assert.equal(await waitlist.getByText("Old synthetic patient").count(), 0);
    assert.equal(await waitlist.getByText("Current synthetic patient").count(), 1);
    // A write started under an old filter must refresh the current filter without an old message.
    for (const status of [200, 409]) {
      let releaseWrite, writeStarted;
      const writeGate = new Promise(resolve => { releaseWrite = resolve; });
      const writeRequest = new Promise(resolve => { writeStarted = resolve; });
      await page.route("**/api/waitlist/offers", async route => {
        writeStarted();
        await writeGate;
        await route.fulfill({ status, json: status === 200 ? {} : { error: "Old invitation failed" } });
      });
      await waitlist.getByLabel("Date", { exact: true }).fill("2090-01-01");
      await waitlist.getByText("Old synthetic patient").waitFor();
      await waitlist.getByRole("button", { name: "Invite next person" }).click();
      await writeRequest;
      await waitlist.getByLabel("Date", { exact: true }).fill("2090-01-02");
      await waitlist.getByText("Current synthetic patient").waitFor();
      const refreshed = page.waitForResponse(response => response.url().includes("/api/waitlist?date=2090-01-02"));
      releaseWrite();
      await refreshed;
      await waitlist.getByText("Current synthetic patient").waitFor();
      assert.equal(await waitlist.getByText("Old synthetic patient").count(), 0);
      assert.equal(await waitlist.getByText("Old invitation failed").count(), 0);
      assert.equal(await waitlist.getByText("The next person in line was invited.", { exact: false }).count(), 0);
      await page.unroute("**/api/waitlist/offers");
    }
    await page.unroute("**/api/waitlist?*");
    await page.unroute("**/api/waitlist/released?*");
    await page.route("**/api/waitlist?*", route => route.fulfill({ status: 503 }));
    await waitlist.getByLabel("Date", { exact: true }).fill("2090-01-03");
    await waitlist.getByRole("alert").filter({ hasText: "The waitlist could not be loaded." }).waitFor();
    assert.equal(await waitlist.getByText("Nobody is waiting for this day and service.").count(), 0, "a failed load is not an empty waitlist");
    await page.unroute("**/api/waitlist?*");
    await waitlist.getByLabel("Date", { exact: true }).fill(new Date(Date.now() + 2 * 86400000).toLocaleDateString("en-CA"));
    await waitlist.getByText("Nobody is waiting for this day and service.").waitFor();
    await waitlist.getByRole("button", { name: "Invite next person" }).click();
    await waitlist.getByRole("alert").filter({ hasText: "Nobody waiting" }).waitFor();
    await waitlist.getByLabel("Name or four-digit chart code").fill("Meera");
    await waitlist.getByRole("button", { name: "Find patient" }).click();
    await waitlist.getByRole("button", { name: "Add to waitlist" }).first().click(); // newest match first: the patient just registered
    await waitlist.getByText(/was added to the waitlist/).waitFor();
    await waitlist.getByRole("listitem").filter({ hasText: "Meera Das" }).getByText("Waiting", { exact: true }).waitFor();
    await waitlist.getByRole("button", { name: "Invite next person" }).click();
    const invited = waitlist.getByRole("listitem").filter({ hasText: "Meera Das" });
    await invited.getByText(/Invited for/).waitFor();
    await invited.getByRole("button", { name: "Patient told" }).click();
    await invited.getByText(/patient told/).waitFor();
    await invited.getByRole("button", { name: "Patient declines" }).click();
    await invited.getByText("Waiting", { exact: true }).waitFor();
    // The declined time is never offered to the same person again; a different time is.
    await waitlist.getByRole("button", { name: "Invite next person" }).click();
    await waitlist.getByRole("alert").filter({ hasText: "Nobody waiting" }).waitFor();
    await waitlist.getByLabel("Time", { exact: true }).fill("11:00");
    await waitlist.getByRole("button", { name: "Invite next person" }).click();
    await invited.getByText(/Invited for/).waitFor();
    await invited.getByRole("button", { name: "Patient accepts" }).click();
    await waitlist.getByText("Booked from the waitlist.").waitFor();
    await waitlist.getByText("Nobody is waiting for this day and service.").waitFor();

    // Wristband: issue for the visit just booked, then check it with two identifiers.
    await page.getByRole("tab", { name: "Wristbands", exact: true }).click();
    const bands = page.getByRole("tabpanel", { name: "Wristbands", exact: true });
    await bands.getByLabel("Date", { exact: true }).fill(new Date(Date.now() + 2 * 86400000).toLocaleDateString("en-CA"));
    const visitRow = bands.getByRole("listitem").filter({ hasText: "Meera Das" });
    await visitRow.getByRole("button", { name: "Issue band" }).click();
    const label = visitRow.getByLabel("Wristband label");
    const bandCode = (await label.locator(".band-code").textContent()).trim();
    const chart = (await label.getByText(/^Chart \d{4}/).textContent()).match(/\d{4}/)[0];
    assert.match(bandCode, /^[0-9a-f]{32}$/);
    await visitRow.getByRole("button", { name: "Issue band" }).click();
    await bands.getByRole("alert").filter({ hasText: "already has a wristband" }).waitFor();
    await bands.getByLabel("Band code").fill(bandCode);
    await bands.getByLabel("Full name").fill("Meera Das");
    await bands.getByRole("button", { name: "Check", exact: true }).click();
    await bands.getByRole("alert").filter({ hasText: "Check two identifiers" }).waitFor(); // a barcode and one identifier is not enough
    await bands.getByLabel("Chart code").fill("0000");
    await bands.getByRole("button", { name: "Check", exact: true }).click();
    await bands.getByRole("alert").filter({ hasText: "Do not proceed" }).waitFor(); // a conflicting identifier fails
    await bands.getByLabel("Chart code").fill(chart);
    await bands.getByRole("button", { name: "Check", exact: true }).click();
    await bands.getByRole("status").filter({ hasText: "Verified" }).waitFor();

    // Book, check in and hand off at the front desk.
    await page.goto(`${baseURL}/`);
    await page.getByRole("heading", { name: "Front desk" }).waitFor();
    await page.getByRole("button", { name: "Find patients" }).click();
    await page.getByLabel("Patient", { exact: true }).selectOption({ index: 1 });
    await page.waitForTimeout(1200);
    if (await page.getByRole("button", { name: "Try the next day" }).count()) { await page.getByRole("button", { name: "Try the next day" }).click(); await page.waitForTimeout(1200); }
    await page.getByRole("button", { name: "Pick the next available time" }).click();
    await page.getByRole("button", { name: "Book appointment" }).click();
    await page.getByRole("button", { name: "Check in" }).first().click();
    await page.getByRole("button", { name: "Hand off" }).first().click();
    await page.getByText("Reception complete").first().waitFor();
    const filter = page.getByLabel("Show department", { exact: true });
    await filter.selectOption("none");
    await page.getByText("Reception complete").first().waitFor();
    await filter.selectOption({ label: "Laboratory" });
    await page.getByText("No appointments match this department. Choose another filter to see more.").waitFor();
    await filter.selectOption("");
    await page.getByText("Reception complete").first().waitFor();
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 900 });
      await filter.focus();
      assert.equal(await filter.evaluate((element) => element === document.activeElement), true);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `department filter fits at ${width}px`);
    }

    // A signed-out visitor to the front desk is sent to sign in, not shown a demo.
    assert.equal(await page.locator("aside, header, footer").getByText(/demo|synthetic/i).count(), 0, "no demo wording on the front desk");
    // Beds (administrator = bed manager): add a ward and two beds, admit the patient, and reserve only a bed that fits.
    await page.context().clearCookies();
    await page.goto(`${baseURL}/staff/`);
    await page.getByLabel("Username").fill("asha");
    await page.getByLabel("Password").fill("a long enough password");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await page.getByRole("tab", { name: "Beds", exact: true }).click();
    const beds = page.getByRole("tabpanel", { name: "Beds", exact: true });
    await beds.getByLabel("Ward name").fill("Ward A");
    await beds.getByLabel("Inpatient department", { exact: true }).selectOption({ label: "Day Care" });
    await beds.getByRole("button", { name: "Add ward" }).click();
    await beds.getByText("Ward added.").waitFor();
    for (const [name, oxygen] of [["A1", false], ["A2", true]]) {
      await beds.getByLabel("Ward", { exact: true }).selectOption({ label: "Ward A" });
      await beds.getByLabel("Bed label").fill(name);
      if (oxygen) await beds.getByRole("group", { name: "Capabilities" }).getByLabel("Oxygen").check();
      await beds.getByRole("button", { name: "Add bed" }).click();
      await beds.getByText("Bed added.").waitFor();
    }
    const [wardUpdate] = await Promise.all([
      page.waitForRequest((request) => /\/api\/wards\/\d+$/.test(new URL(request.url()).pathname) && request.method() === 'PATCH'),
      beds.getByRole('button', { name: 'Save ward department' }).click(),
    ]);
    assert.equal(wardUpdate.postDataJSON().version, 0);
    const bedRow = beds.getByRole('listitem').filter({ hasText: 'A1' });
    const [bedUpdate] = await Promise.all([
      page.waitForRequest((request) => /\/api\/beds\/\d+$/.test(new URL(request.url()).pathname) && request.method() === 'PATCH'),
      bedRow.getByRole('button', { name: 'Mark not staffed' }).click(),
    ]);
    assert.equal(bedUpdate.postDataJSON().version, 0);
    await bedRow.getByRole('button', { name: 'Mark staffed' }).click();
    await bedRow.getByRole('button', { name: 'Mark not staffed' }).waitFor();
    await beds.getByLabel("Name or four-digit chart code").fill("Meera");
    await beds.getByRole("group", { name: "Bed must have" }).getByLabel("Oxygen").check();
    await beds.getByRole("button", { name: "Find patient" }).click();
    await beds.getByRole("button", { name: "Admit", exact: true }).first().click();
    const stay = beds.getByRole("listitem").filter({ hasText: "Needs a bed" });
    await stay.waitFor();
    await stay.getByText(/awaiting inpatient nurse review/).waitFor();
    await stay.getByLabel("Department to review requirements").selectOption({ label: "Day Care" });
    await stay.getByRole("button", { name: "Assign review department" }).click();
    assert.equal(await stay.getByRole("button", { name: "Reserve bed" }).isDisabled(), true);
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.getByRole("heading", { name: "Sign in to Lakeside Clinic" }).waitFor();
    await page.getByLabel("Username", { exact: true }).fill("ravi");
    await page.getByLabel("Password").fill("ravis own password");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await page.getByLabel("Switch assignment").selectOption({ label: "Housekeeping · Day Care" });
    await page.getByRole("heading", { name: "Cleaning tasks" }).waitFor();
    assert.equal(await page.getByRole("tab", { name: "Beds", exact: true }).count(), 0);
    assert.equal(await page.getByText("Meera Das", { exact: true }).count(), 0);
    await page.getByLabel("Switch assignment").selectOption({ label: "Bed manager · No department" });
    await page.getByRole("tab", { name: "Beds", exact: true }).click();
    await beds.getByText("Meera Das", { exact: true }).waitFor();
    assert.equal(await page.getByRole("tab", { name: "Patients", exact: true }).count(), 0);
    await page.getByLabel("Switch assignment").selectOption({ label: "Nurse · Day Care" });
    await page.getByRole("tab", { name: "Beds", exact: true }).click();
    await beds.getByRole("listitem").filter({ hasText: "Needs a bed" }).getByRole("button", { name: "I reviewed these bed requirements" }).click();
    await beds.getByText(/awaiting inpatient nurse review/).waitFor({ state: "detached" });
    const reviewedStay = beds.getByRole("listitem").filter({ hasText: "Needs a bed" });
    await reviewedStay.getByText("Update bed requirements", { exact: true }).click();
    await reviewedStay.getByRole("group", { name: "Updated capabilities" }).getByLabel("Monitored").check();
    await reviewedStay.getByLabel("Reason for changing requirements").fill("Requires monitoring");
    await reviewedStay.getByRole("button", { name: "Save reviewed requirements" }).click();
    await reviewedStay.locator("details:not([open])").waitFor();
    assert.match(await reviewedStay.innerText(), /Needs: Monitored, Oxygen/);
    await reviewedStay.getByText("Update bed requirements", { exact: true }).click();
    await reviewedStay.getByRole("group", { name: "Updated capabilities" }).getByLabel("Monitored").uncheck();
    await reviewedStay.getByLabel("Reason for changing requirements").fill("Monitoring no longer required");
    await reviewedStay.getByRole("button", { name: "Save reviewed requirements" }).click();
    await reviewedStay.locator("details:not([open])").waitFor();
    await page.getByRole("button", { name: "Sign out" }).click();
    await page.getByRole("heading", { name: "Sign in to Lakeside Clinic" }).waitFor();
    await page.getByLabel("Username", { exact: true }).fill("asha");
    await page.getByLabel("Password").fill("a long enough password");
    await page.getByRole("button", { name: "Sign in", exact: true }).click();
    await page.getByRole("tab", { name: "Beds", exact: true }).click();
    await stay.getByLabel("Bed", { exact: true }).selectOption({ label: "Ward A · A1" });
    await stay.getByRole("button", { name: "Reserve bed" }).click();
    await beds.getByRole("alert").filter({ hasText: "lacks a required capability" }).waitFor();
    await stay.getByLabel("Bed", { exact: true }).selectOption({ index: 2 });
    const [reservationRequest] = await Promise.all([
      page.waitForRequest((request) => request.url().endsWith('/reserve') && request.method() === 'POST'),
      stay.getByRole("button", { name: "Reserve bed" }).click(),
    ]);
    assert.equal(reservationRequest.postDataJSON().reservationVersion, 3);
    await beds.getByRole("listitem").filter({ hasText: "Bed reserved, waiting for the ward to accept" }).waitFor();
    await beds.getByRole("listitem").filter({ hasText: "A2" }).getByText(/Reserved/).waitFor();

    // Exercise transfer controls with a synthetic API fixture. The current bed must
    // remain visible while the destination is reserved and accepted.
    const bedFixture = await page.evaluate(async () => (await fetch('/api/beds')).json());
    const admission = bedFixture.admissions.find((item) => item.status === 'bed_reserved');
    assert.ok(admission);
    assert.ok(admission.reservationVersion > 0);
    let transferAction = '';
    await page.route('**/api/beds', async (route) => {
      if (route.request().method() === 'GET') return route.fulfill({ json: bedFixture });
      return route.continue();
    });
    await page.route(`**/api/admissions/${admission.id}/cancel`, async (route) => {
      assert.equal(route.request().postDataJSON().reservationVersion, admission.reservationVersion);
      return route.fulfill({ status: 409, json: { error: 'Synthetic cancellation rejected' } });
    });
    await page.reload();
    await page.getByRole('tab', { name: 'Beds', exact: true }).click();
    await beds.getByRole('listitem').filter({ hasText: admission.patientName }).getByRole('button', { name: 'Cancel admission' }).click();
    await beds.getByRole('alert').filter({ hasText: 'Synthetic cancellation rejected' }).waitFor();
    await page.route(`**/api/admissions/${admission.id}/{accept,place,discharge}`, async (route) => {
      assert.equal(route.request().postDataJSON().reservationVersion, admission.reservationVersion);
      const action = new URL(route.request().url()).pathname.split('/').pop();
      admission.status = action === 'accept' ? 'accepted' : action === 'discharge' ? 'discharged' : 'placed';
      if (action === 'place') { admission.placedAt = '2031-03-03T10:00:00Z'; admission.handoffAcknowledged = false; }
      return route.fulfill({ status: 204 });
    });
    const session = await page.evaluate(async () => (await fetch('/api/staff/session')).json());
    await page.route('**/api/staff/session', (route) => route.fulfill({ json: { ...session, role: 'nurse' } }));
    await page.reload();
    await page.getByRole('tab', { name: 'Beds', exact: true }).click();
    const current = beds.getByRole('listitem').filter({ hasText: admission.patientName });
    await current.getByRole('button', { name: 'Accept patient' }).click();
    await current.getByRole('button', { name: 'Patient is in the bed' }).click();
    await current.getByText(/In the bed/).waitFor();
    await page.route(`**/api/admissions/${admission.id}/acknowledge-handoff`, async route => {
      assert.equal(route.request().postDataJSON().bedId, admission.bedId);
      assert.equal(route.request().postDataJSON().placedAt, admission.placedAt);
      admission.handoffAcknowledged = true;
      return route.fulfill({ status: 204 });
    });
    await current.getByRole('button', { name: 'Acknowledge clinical handoff' }).click();
    await current.getByText(/acknowledged responsibility/).waitFor();
    await page.unroute('**/api/staff/session');
    for (const ward of bedFixture.wards) for (const bed of ward.beds) bed.status = bed.id === admission.bedId ? 'occupied' : 'ready';
    await page.route(`**/api/admissions/${admission.id}/transfer**`, async (route) => {
      const request = route.request();
      const action = new URL(request.url()).pathname.split('/').pop();
      transferAction = action;
      if (action !== 'transfers') assert.match(new URL(request.url()).pathname, /\/transfers\/101\/(accept|place|cancel)$/);
      if (action === 'transfers') {
        assert.equal(request.postDataJSON().reservationVersion, admission.reservationVersion);
        const target = bedFixture.wards.flatMap((ward) => ward.beds.map((bed) => ({ ...bed, wardName: ward.name }))).find((bed) => bed.id === request.postDataJSON().bedId);
        assert.ok(target);
        admission.transfer = { id: 101, bedId: target.id, bedLabel: target.label, wardName: target.wardName, status: 'reserved' };
      } else if (action === 'accept') admission.transfer.status = 'accepted';
      else if (action === 'place') {
        admission.bedId = admission.transfer.bedId;
        admission.bedLabel = admission.transfer.bedLabel;
        admission.wardName = admission.transfer.wardName;
        admission.reservationVersion += 1;
        admission.handoffAcknowledged = false;
        admission.placedAt = '2031-03-03T11:00:00Z';
        delete admission.transfer;
      }
      return route.fulfill({ status: 204 });
    });
    await page.reload();
    await page.getByRole('tab', { name: 'Beds', exact: true }).click();
    await current.getByLabel('Transfer destination').selectOption({ index: 1 });
    await current.getByRole('button', { name: 'Reserve transfer bed' }).click();
    await current.getByText(/Reserved, awaiting receiving ward acceptance/).waitFor();
    assert.equal(transferAction, 'transfers');
    assert.match(await current.innerText(), /patient remains in the current bed/i);

    await page.route('**/api/staff/session', (route) => route.fulfill({ json: { ...session, role: 'nurse' } }));
    await page.reload();
    await page.getByRole('tab', { name: 'Beds', exact: true }).click();
    await current.getByRole('button', { name: 'Accept transfer' }).click();
    await current.getByText(/Accepted, awaiting physical arrival/).waitFor();
    assert.equal(transferAction, 'accept');
    await current.getByRole('button', { name: 'Confirm arrival in transfer bed' }).click();
    await current.getByText(/Transfer destination:/).waitFor({ state: 'hidden' });
    assert.equal(transferAction, 'place');
    assert.equal(await current.getByText(/Transfer destination:/).count(), 0);
    await current.getByRole('button', { name: 'Patient has left the bed' }).click();
    await current.getByText(/Discharged, bed to be cleaned/).waitFor();

    await page.unroute('**/api/staff/session');

    await page.context().clearCookies();
    await page.goto(`${baseURL}/`);
    await page.getByRole("heading", { name: /Sign in to Lakeside Clinic/ }).waitFor();
  } finally {
    await browser.close();
  }
});

