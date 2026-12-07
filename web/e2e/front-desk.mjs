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
    await page.getByLabel("Time", { exact: true }).selectOption("08:00");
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
    await row.getByText("History", { exact: false }).click();
    await row.getByRole("list").waitFor();
    assert.deepEqual(await row.getByRole("listitem").locator("strong").allTextContents(), ["Scheduled", "Checked in", "Handed off"]);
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

test("availability follows patient conflicts, cancellation and service capacity", async () => {
  const client = await request.newContext({ baseURL });
  try {
    const registration = await client.post("/api/patients", { data: { code: "0101" } });
    assert.equal(registration.status(), 201);
    const patientId = (await registration.json()).id;
    const slots = async (service) => {
      const response = await client.get(`/api/availability?date=2030-02-01&service=${service}&patientId=${patientId}`);
      assert.equal(response.status(), 200);
      return response.json();
    };
    const initial = await slots("general");
    assert.equal(initial.length, 20);
    assert.equal(initial[0].localTime, "08:00");
    assert.equal(initial.at(-1).localTime, "17:30");
    assert(initial.every((slot) => slot.available));
    const data = { patientId, localTime: "2030-02-01T08:00" };
    const attempts = await Promise.all(["general", "follow-up"].map((service) => client.post("/api/appointments", { data: { ...data, service } })));
    assert.deepEqual(attempts.map((r) => r.status()).sort(), [201, 409]);
    const winner = attempts[0].status() === 201 ? "general" : "follow-up";
    const loser = winner === "general" ? "follow-up" : "general";
    assert.equal((await slots(winner))[0].reason, "Service fully booked");
    assert.equal((await slots(loser))[0].reason, "Patient already booked");
    const { id } = await attempts.find((r) => r.status() === 201).json();
    assert.equal((await client.patch(`/api/appointments/${id}`, { data: { status: "cancelled" } })).status(), 200);
    assert.equal((await slots(winner))[0].available, true);
    assert.equal((await slots(loser))[0].available, true);
    assert.equal((await client.get("/api/availability?date=bad&service=general")).status(), 400);
    assert.equal((await client.get("/api/availability?date=2030-02-01&service=unknown")).status(), 400);
    assert.equal((await client.get("/api/availability?date=2030-02-01&service=general&patientId=999999")).status(), 404);
  } finally { await client.dispose(); }
});

test("booking retries return one durable result and one event, including after cancellation", async () => {
  const client = await request.newContext({ baseURL });
  try {
    const registration = await client.post("/api/patients", { data: { code: "0102" } });
    const patientId = (await registration.json()).id;
    const data = { patientId, service: "general", localTime: "2030-02-02T10:00" };
    const headers = { "Idempotency-Key": "retry-intent-0102" };
    const attempts = await Promise.all(Array.from({ length: 5 }, () => client.post("/api/appointments", { data, headers })));
    assert.deepEqual(attempts.map((r) => r.status()).sort(), [200, 200, 200, 200, 201]);
    const results = await Promise.all(attempts.map((r) => r.json()));
    const { id } = results[0];
    assert(results.every((result) => result.id === id));
    let events = await (await client.get(`/api/appointments/${id}/events`)).json();
    assert.deepEqual(events.map((event) => event.status), ["scheduled"]);
    assert.equal((await client.post("/api/appointments", { headers, data: { ...data, localTime: "2030-02-02T10:30" } })).status(), 409);
    assert.equal((await client.patch(`/api/appointments/${id}`, { data: { status: "scheduled" } })).status(), 400);
    assert.equal((await client.patch(`/api/appointments/${id}`, { data: { status: "handed_off" } })).status(), 409);
    assert.equal((await client.patch(`/api/appointments/${id}`, { data: { status: "cancelled" } })).status(), 200);
    assert.equal((await client.patch(`/api/appointments/${id}`, { data: { status: "checked_in" } })).status(), 409);
    const replay = await client.post("/api/appointments", { data, headers });
    assert.equal(replay.status(), 200);
    assert.equal((await replay.json()).id, id);
    const queue = await (await client.get("/api/appointments?date=2030-02-02")).json();
    assert.equal(queue.length, 1); assert.equal(queue[0].status, "cancelled");
    events = await (await client.get(`/api/appointments/${id}/events`)).json();
    assert.deepEqual(events.map((event) => event.status), ["scheduled", "cancelled"]);
    assert(events.every((event) => !Number.isNaN(Date.parse(event.recordedAt))));
    assert.equal((await client.get("/api/appointments/999999/events")).status(), 404);
    assert.equal((await client.get("/api/appointments/nope/events")).status(), 400);
    assert.equal((await client.post("/api/appointments", { data, headers: { "Idempotency-Key": "bad key" } })).status(), 400);
  } finally { await client.dispose(); }
});

test("lost booking response can recover the original result in the browser", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 1440, height: 1000 } });
    page.setDefaultTimeout(10_000);
    await page.goto(baseURL);
    await page.getByLabel("New demo patient code").fill("0103");
    await page.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Patient registered.", { exact: true }).waitFor();
    await page.getByLabel("Booking and queue date").fill("2030-02-03");
    await page.getByLabel("Time", { exact: true }).selectOption("09:00");
    let first = true;
    await page.route("**/api/appointments", async (route) => {
      if (route.request().method() !== "POST" || !first) { await route.continue(); return; }
      first = false;
      const response = await route.fetch();
      assert.equal(response.status(), 201);
      await route.abort("failed");
    });
    await page.getByRole("button", { name: "Book appointment", exact: true }).click();
    await page.getByRole("heading", { name: "Check the booking result" }).waitFor();
    const row = page.getByRole("row").filter({ hasText: "Demo Patient 0103" });
    await row.getByRole("cell", { name: "Scheduled", exact: true }).waitFor();
    assert.equal(await row.getByRole("button", { name: "Cancel", exact: true }).isDisabled(), true);
    await page.getByRole("button", { name: "Retry original booking" }).click();
    await page.getByText("Booking request confirmed. Check its current status in the queue.", { exact: true }).waitFor();
    assert.equal(await row.count(), 1);
    await row.getByText("History", { exact: false }).click();
    await row.getByRole("list").waitFor();
    assert.equal(await row.getByRole("listitem").count(), 1);
  } finally { await browser.close(); }
});

test("reception has recoverable loading errors and responsive layouts", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 900 } });
    page.setDefaultTimeout(10_000);
    await page.route("**/api/appointments?**", (route) => route.fulfill({ status: 503, contentType: "application/json", body: '{"error":"Synthetic outage"}' }));
    await page.goto(baseURL);
    await page.getByRole("heading", { name: "Queue unavailable" }).waitFor();
    assert.equal(await page.getByRole("button", { name: "Check in", exact: true }).count(), 0);
    await page.unroute("**/api/appointments?**");
    await page.getByRole("button", { name: "Retry queue" }).click();
    await page.getByText("A clear queue for this date").waitFor();
    await page.getByLabel("Booking and queue date").fill("2030-01-12");
    await page.getByRole("row").filter({ hasText: "Demo Patient 0042" }).waitFor();
    for (const width of [375, 768, 1440]) {
      await page.setViewportSize({ width, height: 1000 });
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `page overflows at ${width}`);
      const screenshot = await page.screenshot({ fullPage: true });
      if (process.env.VISUAL_CAPTURE === "1") console.log(`VISUAL_${width}:` + screenshot.toString("base64"));
    }
    await page.emulateMedia({ colorScheme: "dark", reducedMotion: "reduce" });
    if (process.env.VISUAL_CAPTURE === "1") console.log("VISUAL_DARK:" + (await page.screenshot({ fullPage: true })).toString("base64"));
    await page.getByLabel("Show status").selectOption("scheduled");
    await page.getByText("No appointments with this status").waitFor();
  } finally { await browser.close(); }
});

test("patient search cannot act on an older register while loading", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  let release;
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    const selector = page.getByLabel("Patient", { exact: true });
    await selector.getByRole("option", { name: "Demo Patient 0042", exact: true }).waitFor({ state: "attached" });
    let started;
    const began = new Promise((resolve) => { started = resolve; });
    const gate = new Promise((resolve) => { release = resolve; });
    let finished;
    const completed = new Promise((resolve) => { finished = resolve; });
    await page.route("**/api/patients?code=0042", async (route) => {
      started(); await gate;
      try { await route.fulfill({ status: 200, contentType: "application/json", body: '[{"id":1,"alias":"Demo Patient 0042"}]' }); }
      catch { /* The obsolete browser request is intentionally aborted. */ }
      finally { finished(); }
    });
    await page.getByLabel("Find by patient code").fill("0042");
    await page.getByRole("button", { name: "Find patients", exact: true }).click();
    await began;
    assert.equal(await selector.isDisabled(), true);
    assert.equal(await page.getByRole("button", { name: "Book appointment", exact: true }).isDisabled(), true);
    await page.getByLabel("Find by patient code").fill("0043");
    await page.getByRole("button", { name: "Find patients", exact: true }).click();
    await selector.getByRole("option", { name: "Demo Patient 0043", exact: true }).waitFor({ state: "attached" });
    release(); await completed;
    await selector.selectOption({ label: "Demo Patient 0043" });
    assert.equal(await selector.getByRole("option", { name: "Demo Patient 0042", exact: true }).count(), 0);
    await page.getByLabel("Find by patient code").fill("");
    await page.getByRole("button", { name: "Find patients", exact: true }).click();
    await selector.getByRole("option", { name: "Demo Patient 0043", exact: true }).waitFor({ state: "attached" });
    await selector.selectOption({ label: "Demo Patient 0043" });
    const created = await Promise.all(Array.from({ length: 101 }, (_, index) => page.request.post(baseURL + "/api/patients", { data: { code: String(2000 + index) } })));
    assert(created.every((response) => response.status() === 201));
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    await selector.getByRole("option", { name: "Demo Patient 2100", exact: true }).waitFor({ state: "attached" });
    assert.equal(await selector.locator("option:checked").textContent(), "Demo Patient 0043");
    assert.equal(await selector.getByRole("option", { name: "Demo Patient 0043", exact: true }).count(), 1);

  } finally { release?.(); await browser.close(); }
});
