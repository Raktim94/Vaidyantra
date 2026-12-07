import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium, request } from "playwright";

const baseURL = "http://127.0.0.1:8080";
const json = { "Content-Type": "application/json" };

test("reception can register, book, check in, and hand off a patient", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 390, height: 844 } });
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    await page.getByLabel("New demo patient code").fill("0042");
    await page.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Patient registered.").waitFor();
    await page.getByLabel("Find by patient code").fill("0042");
    await page.getByRole("button", { name: "Find patients" }).click();
    await page.getByLabel("Patient", { exact: true }).selectOption({ label: "Demo Patient 0042" });
    await page.getByLabel("Booking and queue date").fill("2030-01-12");
    await page.getByRole("button", { name: "Book appointment" }).click();
    const row = page.getByRole("row").filter({ hasText: "Demo Patient 0042" });
    await row.getByRole("cell", { name: "Scheduled", exact: true }).waitFor();
    await row.getByRole("button", { name: "Check in" }).click();
    await row.getByRole("cell", { name: "Checked in", exact: true }).waitFor();
    await row.getByRole("button", { name: "Hand off" }).click();
    await row.getByRole("cell", { name: "Handed off", exact: true }).waitFor();
    await page.reload();
    await page.getByLabel("Booking and queue date").fill("2030-01-12");
    await row.getByRole("cell", { name: "Handed off", exact: true }).waitFor();
  } finally {
    await browser.close();
  }
});

test("concurrent requests cannot double book and cancellation reopens the slot", { timeout: 30_000 }, async () => {
  const client = await request.newContext({ baseURL, extraHTTPHeaders: json });
  try {
    async function register(code) {
      const response = await client.post("/api/patients", { data: { code } });
      assert.equal(response.status(), 201);
      return (await response.json()).id;
    }
    const patients = await Promise.all([register("0043"), register("0044")]);
    const book = (patientId) => client.post("/api/appointments", {
      data: { patientId, service: "general", localTime: "2030-01-13T09:00" },
    });
    const attempts = await Promise.all(patients.map(book));
    assert.deepEqual(attempts.map((response) => response.status()).sort(), [201, 409]);
    const { id } = await attempts.find((response) => response.status() === 201).json();
    const transition = (status) => client.patch("/api/appointments/" + id, { data: { status } });
    assert.equal((await transition("handed_off")).status(), 409);
    assert.equal((await transition("cancelled")).status(), 200);
    assert.equal((await transition("checked_in")).status(), 409);
    assert.equal((await book(patients[1])).status(), 201);
    const queue = await client.get("/api/appointments?date=2030-01-13");
    assert.deepEqual((await queue.json()).map((row) => row.status), ["cancelled", "scheduled"]);
  } finally {
    await client.dispose();
  }
});
