// Run against a server started with FRONT_DESK_ACCESS_MODE=staff and
// FRONT_DESK_DEMO_STAFF_LOGIN=1 on a fresh database.
import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";

const baseURL = "http://127.0.0.1:8080";
const json = { "Content-Type": "application/json" };

async function signIn(page, label) {
  await page.goto(`${baseURL}/staff/`);
  await page.getByRole("button", { name: label }).click();
  await page.getByRole("button", { name: "Sign out" }).waitFor();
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
    await page.getByRole("button", { name: "Demo scheduling administrator" }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await page.getByLabel("Purpose").selectOption("absence");
    await page.getByLabel("Template text").fill("Your clinician is away that day. Reception will help you rebook.");
    await page.getByRole("button", { name: "Publish template" }).click();
    await page.getByText("Published.").waitFor();
    await page.getByLabel("Provider ID", { exact: true }).fill("general");
    await page.getByLabel("Facility date").fill(date);
    await page.getByRole("button", { name: "Declare absence" }).click();
    await page.getByText("Published.").waitFor();
    await signOut(page);

    // A receptionist books a visit for that day, then sees it as affected.
    await page.getByRole("button", { name: "Demo receptionist" }).click();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    const api = page.context().request;
    const session = await (await api.get(`${baseURL}/api/staff/session`)).json();
    const headers = { ...json, "X-CSRF-Token": session.csrfToken, "Demo-Instance": session.instance };
    const patient = await (await api.post(`${baseURL}/api/patients`, { headers: { ...headers, "Idempotency-Key": "e2e-patient" }, data: { code: "7731" } })).json();
    const booked = await api.post(`${baseURL}/api/appointments`, { headers: { ...headers, "Idempotency-Key": "e2e-booking" }, data: { patientId: patient.id, service: "general", localTime: `${date}T09:00` } });
    assert.equal(booked.status(), 201, await booked.text());

    await page.reload();
    await page.getByRole("button", { name: "Sign out" }).waitFor();
    await page.getByLabel("Facility date").first().fill(date);
    await page.getByLabel("Provider ID for affected visits").fill("general");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByText(/A clinician absence is declared/).waitFor();
    const row = page.getByRole("listitem").filter({ hasText: "Demo Patient 7731" });
    await row.getByText(/clinician absent/).waitFor();
    await page.getByLabel("Absence message template").selectOption({ index: 1 });
    await row.getByRole("button", { name: "Draft absence notice" }).click();
    await page.getByText("Your clinician is away that day.").waitFor();
    await page.getByText("This draft has not been sent.").waitFor();
    await signOut(page);
  } finally {
    await browser.close();
  }
});
