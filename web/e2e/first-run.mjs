// Run against a server started WITHOUT FRONT_DESK_DEMO on a fresh database, with
// FRONT_DESK_SETUP_TOKEN=first-run-test-token-0001 and the web export in FRONT_DESK_WEB_DIR.
import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";

const baseURL = process.env.BASE_URL ?? "http://127.0.0.1:8080";
const token = process.env.FRONT_DESK_SETUP_TOKEN ?? "first-run-test-token-0001";

test("a new install: set up, add staff, staff sign in with their own password", { timeout: 90_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1280, height: 900 } });
    page.setDefaultTimeout(10_000);

    // A new install shows setup, never demo accounts.
    await page.goto(`${baseURL}/staff/`);
    await page.getByRole("heading", { name: "Set up Vaidyantra" }).waitFor();
    assert.equal(await page.getByText(/demo|synthetic/i).count(), 0, "no demo wording on a real install");

    await page.getByLabel("Setup token").fill("not-the-token-at-all");
    await page.getByLabel("Hospital or clinic name").fill("Lakeside Clinic");
    await page.getByLabel("Your name").fill("Asha Rao");
    await page.getByLabel("Username").fill("asha");
    await page.getByLabel("Password (at least 10 characters)").fill("a long enough password");
    await page.getByLabel("Repeat password").fill("a long enough password");
    await page.getByRole("button", { name: "Create administrator and continue" }).click();
    await page.getByRole("alert").filter({ hasText: "setup token is not correct" }).waitFor();

    await page.getByLabel("Setup token").fill(token);
    await page.getByRole("button", { name: "Create administrator and continue" }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await page.getByText("Vaidyantra · Lakeside Clinic").waitFor();
    // Chrome only: rows of data left in a shared test database may legitimately say "Demo Patient".
    assert.equal(await page.locator("aside, header, h1, h2, .staff-role-summary").getByText(/demo|synthetic/i).count(), 0, "no demo wording once signed in");

    // The administrator lands on a dashboard, not an empty page.
    await page.getByText("Patients on record").waitFor();
    await page.getByRole("heading", { name: "Appointments per day" }).waitFor();

    // The administrator adds a receptionist.
    await page.getByRole("tab", { name: "Team", exact: true }).click();
    const team = page.getByRole("tabpanel", { name: "Team", exact: true });
    await team.getByRole("heading", { name: "Add a team member" }).waitFor();
    const form = team.locator("form").filter({ hasText: "Create account" });
    await form.getByLabel("Name", { exact: true }).fill("Ravi Kumar");
    await form.getByLabel("Username", { exact: true }).fill("ravi");
    await form.getByLabel("Role").selectOption("receptionist");
    await form.getByLabel("Temporary password").fill("temporary pass 1");
    await form.getByRole("button", { name: "Create account" }).click();
    await team.getByRole("status").filter({ hasText: "Account created" }).waitFor();
    await team.getByRole("cell", { name: "ravi", exact: true }).waitFor();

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

    // Register a patient: the server numbers the chart.
    await page.getByRole("tab", { name: "Patients", exact: true }).click();
    const patients = page.getByRole("tabpanel", { name: "Patients", exact: true });
    await patients.getByLabel("Full name").first().fill("Meera Das");
    await patients.getByRole("button", { name: "Register patient" }).click();
    await patients.getByText(/Registered Patient \d{4}/).waitFor();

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

    // A signed-out visitor to the front desk is sent to sign in, not shown a demo.
    assert.equal(await page.locator("aside, header, footer").getByText(/demo|synthetic/i).count(), 0, "no demo wording on the front desk");
    await page.context().clearCookies();
    await page.goto(`${baseURL}/`);
    await page.getByRole("heading", { name: /Sign in to Lakeside Clinic/ }).waitFor();
  } finally {
    await browser.close();
  }
});
