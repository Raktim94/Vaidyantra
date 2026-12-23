import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";

const baseURL = process.env.FRONT_DESK_TEST_URL ?? "http://127.0.0.1:8080";
test("nurse records observations and acknowledges a shift handoff", async () => {
 const browser = await chromium.launch();
 try {
  const page = await browser.newPage(); let observations = []; let handoffs = [{ id: 4, wardId: 1, bedSet: "Bed A", note: "Synthetic handoff", recordedBy: "other", recordedAt: "2026-12-23T10:00:00Z", acknowledgedBy: "", overdue: true }];
  await page.route("**/api/**", async route => { const path = new URL(route.request().url()).pathname; const method = route.request().method();
   if (path === "/api/staff/session") return route.fulfill({ json: { staffId: "nurse", role: "nurse", assignmentId: "a", csrfToken: "csrf", instance: "instance" } });
   if (path === "/api/setup/status") return route.fulfill({ json: { demo: true } });
   if (path === "/api/facility-clock") return route.fulfill({ json: { today: "2026-12-23", timeZone: "UTC" } });
   if (path === "/api/nursing/observations") { if (method === "POST") { const body = route.request().postDataJSON(); assert.equal(body.pulse, 80); assert.equal(body.admissionId, 1); assert.ok(route.request().headers()["idempotency-key"]); observations = [{ ...body, id: 1, bedId: 2, recordedAt: "2026-12-23T10:00:00Z" }]; return route.fulfill({ status: 201, json: observations[0] }); } return route.fulfill({ json: observations }); }
   if (path === "/api/nursing/handoffs") return route.fulfill({ json: handoffs });
   if (path === "/api/nursing/handoffs/4/ack") { handoffs = [{ ...handoffs[0], acknowledgedBy: "nurse", overdue: false }]; return route.fulfill({ json: { id: 4 } }); }
   return route.fulfill({ json: [] });
  });
  await page.goto(`${baseURL}/staff/#nursing`); await page.getByRole("heading", { name: "Nursing observations" }).waitFor();
  for (const [label,value] of [["Admission ID","1"],["Pulse (beats/min)","80"],["Systolic blood pressure (mmHg)","120"],["Diastolic blood pressure (mmHg)","80"],["Temperature (tenths °C)","370"],["SpO2 (%)","98"],["Respiratory rate (breaths/min)","16"]]) await page.getByLabel(label, { exact: true }).fill(value);
  await page.getByRole("button", { name: "Record observation" }).click(); await page.getByText("Observation: 1", { exact: false }).waitFor();
  await page.getByRole("button", { name: "Acknowledge", exact: true }).click(); await page.getByText("Acknowledged", { exact: true }).waitFor();
 } finally { await browser.close(); }
});
