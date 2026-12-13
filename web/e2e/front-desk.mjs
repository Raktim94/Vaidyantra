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
    const navigation = page.getByRole("navigation");
    await navigation.getByRole("link", { name: "Tasks", exact: true }).waitFor();
    await navigation.getByRole("link", { name: "Search", exact: true }).click();
    await page.getByLabel("New demo patient code").fill("0042");
    await page.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Patient registered.").waitFor();
    await page.getByLabel("Name, patient code or phone").fill("0042");
    await page.getByRole("button", { name: "Find patients" }).click();
    await page.getByLabel("Patient", { exact: true }).selectOption({ label: "Demo Patient 0042" });
    await page.getByLabel("Language / ভাষা").selectOption("bn");
    await page.getByLabel("বুকিং ও সারির তারিখ").fill("2030-01-12");
    await page.getByLabel("সময়", { exact: true }).selectOption("08:00");
    await page.getByText(/30 মিনিট · 08:00/).waitFor();
    await page.getByRole("button", { name: "অ্যাপয়েন্টমেন্ট বুক করুন" }).click();
    const row = page.getByRole("row").filter({ hasText: "Demo Patient 0042" });
    await row.getByRole("cell", { name: "নির্ধারিত", exact: true }).waitFor();
    await row.getByRole("button", { name: "উপস্থিতি নথিভুক্ত করুন" }).click();
    await row.getByText("উপস্থিতি নথিভুক্ত", { exact: true }).waitFor();
    await row.getByText(/\d+ মিনিট ধরে অপেক্ষায়/).waitFor();
    await row.getByRole("button", { name: "হস্তান্তর করুন" }).click();
    await row.getByRole("cell", { name: "হস্তান্তরিত", exact: true }).waitFor();
    await page.reload();
    await page.getByLabel("বুকিং ও সারির তারিখ").fill("2030-01-12");
    await row.getByRole("cell", { name: "হস্তান্তরিত", exact: true }).waitFor();
    await row.getByText("ইতিহাস", { exact: false }).click();
    await row.getByRole("list").waitFor();
    assert.deepEqual(await row.getByRole("listitem").locator("strong").allTextContents(), ["নির্ধারিত", "উপস্থিতি নথিভুক্ত", "হস্তান্তরিত"]);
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

test("lost committed response survives page closure and recovers a later cancellation", { timeout: 60_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext({ viewport: { width: 1440, height: 1000 } });
    let page = await context.newPage();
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
    const before = await (await page.request.get(baseURL + "/api/appointments?date=2030-02-03")).json();
    assert.equal((await page.request.patch(baseURL + `/api/appointments/${before[0].id}`, { data: { status: "cancelled" } })).status(), 200);
    await page.close();
    page = await context.newPage();
    page.setDefaultTimeout(10_000);
    await page.goto(baseURL);
    await page.getByRole("heading", { name: "Check the booking result" }).waitFor();
    assert.equal(await page.getByLabel("Booking and queue date").inputValue(), "2030-02-03");
    const recoveredRow = page.getByRole("row").filter({ hasText: "Demo Patient 0103" });
    await recoveredRow.getByRole("cell", { name: "Cancelled", exact: true }).waitFor();
    await page.getByRole("button", { name: "Retry original booking" }).click();
    await page.getByText("Booking request confirmed. Check its current status in the queue.", { exact: true }).waitFor();
    await recoveredRow.getByRole("cell", { name: "Cancelled", exact: true }).waitFor();
    assert.equal(await recoveredRow.count(), 1);
    await recoveredRow.getByText("History", { exact: false }).click();
    await recoveredRow.getByRole("list").waitFor();
    assert.deepEqual(await recoveredRow.getByRole("listitem").locator("strong").allTextContents(), ["Scheduled", "Cancelled"]);
    await page.reload();
    assert.equal(await page.getByRole("heading", { name: "Check the booking result" }).count(), 0);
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

test("booking is saved before transport and can be sent after closing the original page", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext();
    let page = await context.newPage();
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    await page.getByLabel("New demo patient code").fill("0104");
    await page.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Patient registered.", { exact: true }).waitFor();
    await page.getByLabel("Booking and queue date").fill("2030-02-04");
    await page.getByLabel("Time", { exact: true }).selectOption("09:00");
    let original, started, release, finished;
    const began = new Promise((resolve) => { started = resolve; });
    const gate = new Promise((resolve) => { release = resolve; });
    const completed = new Promise((resolve) => { finished = resolve; });
    await page.route("**/api/appointments", async (route) => {
      const req = route.request();
      original = { key: req.headers()["idempotency-key"], instance: req.headers()["demo-instance"], data: req.postDataJSON() };
      const stored = await page.evaluate((key) => JSON.parse(localStorage.getItem("vaidyantra.demo.booking.v1." + key)), original.key);
      assert.deepEqual(stored, original);
      started();
      await gate;
      try { await route.abort("failed"); } catch { /* Closing the page aborts its pending transport. */ }
      finally { finished(); }
    });
    await page.getByRole("button", { name: "Book appointment", exact: true }).click();
    await began;
    await page.getByRole("heading", { name: "Check the booking result" }).waitFor();
    assert.deepEqual(await (await page.request.get(baseURL + "/api/appointments?date=2030-02-04")).json(), []);
    await page.close();
    release(); await completed;
    page = await context.newPage();
    let reopenedPosts = 0;
    page.on("request", (req) => { if (req.method() === "POST" && req.url().endsWith("/api/appointments")) reopenedPosts++; });
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    await page.getByRole("heading", { name: "Check the booking result" }).waitFor();
    // Closing an in-flight transport can still commit; reopening does not write.
    assert.equal(reopenedPosts, 0);
    await page.route("**/api/appointments", async (route) => {
      assert.equal(route.request().headers()["idempotency-key"], original.key);
      assert.deepEqual(route.request().postDataJSON(), original.data);
      assert.equal(route.request().headers()["demo-instance"], original.instance);
      await route.continue();
    });
    await page.getByRole("button", { name: "Retry original booking" }).click();
    await page.getByText("Booking request confirmed. Check its current status in the queue.", { exact: true }).waitFor();
    const rows = await (await page.request.get(baseURL + "/api/appointments?date=2030-02-04")).json();
    assert.equal(rows.length, 1);
    assert.equal(rows[0].status, "scheduled");
    assert.equal((await (await page.request.get(baseURL + `/api/appointments/${rows[0].id}/events`)).json()).length, 1);
  } finally { await browser.close(); }
});

test("recovery preserves distinct intents and synchronizes open tabs", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const context = await browser.newContext();
    const first = await context.newPage();
    first.setDefaultTimeout(8_000);
    await first.goto(baseURL);
    const patientId = (await (await first.request.post(baseURL + "/api/patients", { data: { code: "0105" } })).json()).id;
    const instance = (await (await first.request.get(baseURL + "/api/demo-instance")).json()).id;
    await first.evaluate(({ patientId, instance }) => {
      for (const [key, localTime] of [["multi-a", "2030-02-05T09:00"], ["multi-b", "2030-02-05T10:00"]]) {
        localStorage.setItem("vaidyantra.demo.booking.v1." + key, JSON.stringify({ key, instance, data: { patientId, service: "general", localTime } }));
      }
    }, { patientId, instance });
    await first.reload();
    const second = await context.newPage();
    second.setDefaultTimeout(8_000);
    await second.goto(baseURL);
    await first.getByText("2 unresolved booking request(s).", { exact: false }).waitFor();
    await second.getByText("2 unresolved booking request(s).", { exact: false }).waitFor();
    await first.getByRole("button", { name: "Retry original booking" }).click();
    await second.getByText("1 unresolved booking request(s).", { exact: false }).waitFor();
    assert.equal(await second.getByRole("button", { name: "Book appointment", exact: true }).isDisabled(), true);
    await second.getByRole("button", { name: "Retry original booking" }).click();
    await second.getByText("Booking request confirmed. Check its current status in the queue.", { exact: true }).waitFor();
    await first.getByRole("heading", { name: "Check the booking result" }).waitFor({ state: "detached" });
    const rows = await (await first.request.get(baseURL + "/api/appointments?date=2030-02-05")).json();
    assert.equal(rows.length, 2);
  } finally { await browser.close(); }
});

test("storage write failure never sends a booking and corrupt recovery blocks new writes", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    await page.getByLabel("New demo patient code").fill("0106");
    await page.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Patient registered.", { exact: true }).waitFor();
    await page.getByLabel("Booking and queue date").fill("2030-02-06");
    await page.getByLabel("Time", { exact: true }).selectOption("09:00");
    let sent = 0;
    page.on("request", (req) => { if (req.method() === "POST" && req.url().endsWith("/api/appointments")) sent++; });
    await page.evaluate(() => { Storage.prototype.setItem = () => { throw new DOMException("Synthetic quota error", "QuotaExceededError"); }; });
    await page.getByRole("button", { name: "Book appointment", exact: true }).click();
    await page.getByRole("alert").filter({ hasText: "Browser booking recovery is unavailable" }).waitFor();
    assert.equal(sent, 0);
    assert.deepEqual(await (await page.request.get(baseURL + "/api/appointments?date=2030-02-06")).json(), []);
    await page.reload();
    await page.evaluate(() => { localStorage.setItem("vaidyantra.demo.booking.v1.corrupt", "{bad json"); });
    await page.reload();
    await page.getByRole("alert").filter({ hasText: "Browser booking recovery is unavailable" }).waitFor();
    assert.equal(await page.getByRole("button", { name: "Book appointment", exact: true }).isDisabled(), true);
    assert.equal(await page.getByRole("button", { name: "Register patient", exact: true }).isDisabled(), true);
  } finally { await browser.close(); }
});

test("a saved intent from a replaced database cannot book a reused patient ID", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage({ viewport: { width: 375, height: 1000 } });
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    const patientId = (await (await page.request.post(baseURL + "/api/patients", { data: { code: "0107" } })).json()).id;
    const instance = (await (await page.request.get(baseURL + "/api/demo-instance")).json()).id;
    assert.match(instance, /^[0-9a-f-]{36}$/);
    await page.evaluate((patientId) => {
      const intent = { key: "replaced-database", instance: crypto.randomUUID(), data: { patientId, service: "general", localTime: "2030-02-07T09:00" } };
      localStorage.setItem("vaidyantra.demo.booking.v1." + intent.key, JSON.stringify(intent));
    }, patientId);
    await page.reload();
    await page.getByRole("heading", { name: "Check the booking result" }).waitFor();
    assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth));
    if (process.env.VISUAL_CAPTURE === "1") console.log("VISUAL_RECOVERY:" + (await page.screenshot({ fullPage: true })).toString("base64"));
    await page.getByRole("button", { name: "Retry original booking" }).click();
    await page.getByRole("alert").filter({ hasText: "different demo database" }).waitFor();
    assert.deepEqual(await (await page.request.get(baseURL + "/api/appointments?date=2030-02-07")).json(), []);
    // The stale intent is rejected before it can reserve capacity or a retry key.
    const fresh = { patientId, service: "general", localTime: "2030-02-07T09:00" };
    const response = await page.request.post(baseURL + "/api/appointments", { headers: { "Demo-Instance": instance, "Idempotency-Key": "replaced-database" }, data: fresh });
    assert.equal(response.status(), 201);
    const { id } = await response.json();
    assert.equal((await (await page.request.get(baseURL + `/api/appointments/${id}/events`)).json()).length, 1);
  } finally { await browser.close(); }
});

test("failure to clear recovery retains a safely replayable committed booking", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    await page.getByLabel("New demo patient code").fill("0108");
    await page.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Patient registered.", { exact: true }).waitFor();
    await page.getByLabel("Booking and queue date").fill("2030-02-08");
    await page.getByLabel("Time", { exact: true }).selectOption("09:00");
    await page.evaluate(() => { Storage.prototype.removeItem = () => { throw new DOMException("Synthetic storage failure"); }; });
    await page.getByRole("button", { name: "Book appointment", exact: true }).click();
    await page.getByRole("alert").filter({ hasText: "browser recovery could not be cleared" }).waitFor();
    await page.reload();
    await page.getByRole("button", { name: "Retry original booking" }).click();
    await page.getByText("Booking request confirmed. Check its current status in the queue.", { exact: true }).waitFor();
    const rows = await (await page.request.get(baseURL + "/api/appointments?date=2030-02-08")).json();
    assert.equal(rows.length, 1);
    assert.equal((await (await page.request.get(baseURL + `/api/appointments/${rows[0].id}/events`)).json()).length, 1);
  } finally { await browser.close(); }
});

test("refreshing a replaced database clears the previously selected patient", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    await page.getByLabel("New demo patient code").fill("0109");
    await page.getByRole("button", { name: "Register patient" }).click();
    await page.getByText("Patient registered.", { exact: true }).waitFor();
    await page.getByLabel("Booking and queue date").fill("2030-02-09");
    await page.getByLabel("Time", { exact: true }).selectOption("09:00");
    const selector = page.getByLabel("Patient", { exact: true });
    assert.notEqual(await selector.inputValue(), "");
    await page.route("**/api/demo-instance", (route) => route.fulfill({ status: 200, contentType: "application/json", body: '{"id":"11111111-1111-4111-8111-111111111111"}' }));
    await page.route("**/api/patients?**", (route) => route.fulfill({ status: 200, contentType: "application/json", body: '[{"id":1,"alias":"Demo Patient 9999","instance":"11111111-1111-4111-8111-111111111111"}]' }));
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    await page.getByRole("alert").filter({ hasText: "The demo database changed" }).waitFor();
    assert.equal(await selector.inputValue(), "");
    assert.equal(await page.getByRole("button", { name: "Book appointment", exact: true }).isDisabled(), true);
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
    await page.getByLabel("Name, patient code or phone").fill("0042");
    await page.getByRole("button", { name: "Find patients", exact: true }).click();
    await began;
    assert.equal(await selector.isDisabled(), true);
    assert.equal(await page.getByRole("button", { name: "Book appointment", exact: true }).isDisabled(), true);
    let returned;
    const returnStarted = new Promise((resolve) => { returned = resolve; });
    await page.route("**/api/patients?code=", async (route) => {
      returned(); await gate;
      try { await route.continue(); }
      catch { /* The obsolete browser request is intentionally aborted. */ }
    }, { times: 1 });
    await page.getByLabel("Name, patient code or phone").fill("");
    await page.getByRole("button", { name: "Find patients", exact: true }).click();
    await returnStarted;
    assert.equal(await selector.isDisabled(), true);
    assert.equal(await selector.getByRole("option", { name: "Demo Patient 0042", exact: true }).count(), 0);
    await page.getByLabel("Name, patient code or phone").fill("0043");
    await page.getByRole("button", { name: "Find patients", exact: true }).click();
    await selector.getByRole("option", { name: "Demo Patient 0043", exact: true }).waitFor({ state: "attached" });
    release(); await completed;
    await selector.selectOption({ label: "Demo Patient 0043" });
    assert.equal(await selector.getByRole("option", { name: "Demo Patient 0042", exact: true }).count(), 0);
    await page.getByLabel("Name, patient code or phone").fill("");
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


test("stale queue actions and history cannot target replacement database records", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  const client = await request.newContext({ baseURL });
  try {
    const register = async (code) => (await (await client.post("/api/patients", { data: { code } })).json()).id;
    await register("0110");
    const newPatient = await register("0111");
    const booked = await client.post("/api/appointments", { data: { patientId: newPatient, service: "general", localTime: "2030-02-10T09:00" } });
    assert.equal(booked.status(), 201);
    const { id } = await booked.json();
    const oldQueue = await (await client.get("/api/appointments?date=2030-02-10")).json();
    const replacement = oldQueue.find((item) => item.id === id);
    assert.match(replacement.instance, /^[0-9a-f-]{36}$/);
    const original = { ...replacement, instance: "11111111-1111-4111-8111-111111111111", alias: "Demo Patient 0110" };
    assert.notEqual(original.instance, replacement.instance);
    const page = await browser.newPage();
    // Supply one cached row from an older database; later refreshes use current records.
    await page.route("**/api/appointments?date=2030-02-10", (route) => route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify([original]) }), { times: 1 });
    page.setDefaultTimeout(8_000);
    await page.goto(baseURL);
    await page.getByLabel("Booking and queue date").fill("2030-02-10");
    const oldRow = page.getByRole("row").filter({ hasText: "Demo Patient 0110" });
    await oldRow.getByRole("button", { name: "Check in", exact: true }).waitFor();
    const headers = { "Demo-Instance": original.instance };
    for (const status of ["checked_in", "cancelled", "handed_off"]) {
      const response = await client.patch(`/api/appointments/${id}`, { headers, data: { status } });
      assert.equal(response.status(), 409);
      assert.match((await response.json()).error, /different demo database/);
    }
    const history = await client.get(`/api/appointments/${id}/events?instance=${original.instance}`);
    assert.equal(history.status(), 409);
    await oldRow.getByText("History", { exact: false }).click();
    await oldRow.getByRole("alert").filter({ hasText: "different demo database" }).waitFor();
    const sent = page.waitForRequest((req) => req.method() === "PATCH");
    await oldRow.getByRole("button", { name: "Check in", exact: true }).click();
    assert.equal((await sent).headers()["demo-instance"], original.instance);
    await page.getByRole("alert").filter({ hasText: /different demo database|demo database changed/ }).waitFor();
    const current = (await (await client.get("/api/appointments?date=2030-02-10")).json()).find((item) => item.id === id);
    assert.equal(current.status, "scheduled");
    const events = await (await client.get(`/api/appointments/${id}/events?instance=${replacement.instance}`)).json();
    assert.deepEqual(events.map((event) => event.status), ["scheduled"]);
    const newRow = page.getByRole("row").filter({ hasText: "Demo Patient 0111" });
    await newRow.getByRole("button", { name: "Check in", exact: true }).click();
    await newRow.getByText("Checked in", { exact: true }).waitFor();
    await newRow.getByRole("button", { name: "Hand off", exact: true }).click();
    await newRow.getByRole("cell", { name: "Handed off", exact: true }).waitFor();
    await newRow.getByText("History", { exact: false }).click();
    await newRow.getByRole("list").waitFor();
    assert.deepEqual(await newRow.getByRole("listitem").locator("strong").allTextContents(), ["Scheduled", "Checked in", "Handed off"]);
  } finally { await client.dispose(); await browser.close(); }
});

test("delayed patient snapshots never rebind reused IDs to a newer database", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  let release;
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    const response = await page.request.post(baseURL + "/api/patients", { data: { code: "0112" } });
    assert.equal(response.status(), 201);
    const current = await response.json();
    assert.match(current.instance, /^[0-9a-f-]{36}$/);
    const old = { ...current, alias: "Demo Patient 9112", instance: "22222222-2222-4222-8222-222222222222" };
    let marker = old.instance;
    await page.route("**/api/demo-instance", (route) => route.fulfill({ json: { id: marker } }));
    await page.route("**/api/patients?**", (route) => route.fulfill({ json: [old] }));
    await page.goto(baseURL);
    const selector = page.getByLabel("Patient", { exact: true });
    await selector.selectOption({ label: old.alias });
    let started;
    let began = new Promise((resolve) => { started = resolve; });
    let gate = new Promise((resolve) => { release = resolve; });
    await page.route("**/api/patients?**", async (route) => { started(); await gate; await route.fulfill({ json: [old] }); });
    marker = current.instance;
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    await began;
    await page.getByRole("alert").filter({ hasText: "The demo database changed" }).waitFor();
    release();
    await page.getByRole("alert").filter({ hasText: "Patient records belong" }).waitFor();
    assert.equal(await selector.inputValue(), "");
    assert.equal(await selector.getByRole("option", { name: old.alias, exact: true }).count(), 0);
    assert.equal(await page.getByRole("button", { name: "Book appointment", exact: true }).isDisabled(), true);

    // A delayed registration must also be rejected against an already-known newer marker.
    began = new Promise((resolve) => { started = resolve; });
    gate = new Promise((resolve) => { release = resolve; });
    await page.route("**/api/patients", async (route) => { started(); await gate; await route.fulfill({ status: 201, json: old }); });
    await page.getByLabel("New demo patient code").fill("9112");
    await page.getByRole("button", { name: "Register patient", exact: true }).click();
    await began;
    await page.evaluate(() => window.dispatchEvent(new Event("online")));
    release();
    await page.getByText("Patient registered.", { exact: true }).waitFor();
    await page.getByRole("alert").filter({ hasText: "Patient records belong" }).waitFor();
    assert.equal(await selector.inputValue(), "");
    assert.equal(await page.getByRole("button", { name: "Book appointment", exact: true }).isDisabled(), true);
    const queue = await (await page.request.get(baseURL + "/api/appointments?date=2030-02-12")).json();
    assert.equal(queue.length, 0);

    await page.unroute("**/api/patients?**");
    await page.unroute("**/api/patients");
    await page.getByRole("button", { name: "Refresh", exact: true }).click();
    await selector.selectOption({ label: current.alias });
    await page.getByLabel("Booking and queue date").fill("2030-02-12");
    await page.getByLabel("Time", { exact: true }).selectOption("09:00");
    const sent = page.waitForRequest((req) => req.method() === "POST" && req.url().endsWith("/api/appointments"));
    await page.route("**/api/appointments", (route) => route.abort("connectionfailed"));
    await page.getByRole("button", { name: "Book appointment", exact: true }).click();
    assert.equal((await sent).headers()["demo-instance"], current.instance);
    await page.getByRole("region", { name: "Unconfirmed booking" }).waitFor();
    const saved = await page.evaluate(() => Object.keys(localStorage).filter((key) => key.startsWith("vaidyantra.demo.booking.v1.")).map((key) => JSON.parse(localStorage.getItem(key))));
    assert.equal(saved.length, 1);
    assert.equal(saved[0].instance, current.instance);
    assert.equal(saved[0].data.patientId, current.id);
    await page.unroute("**/api/appointments");
    await page.reload();
    await page.getByRole("button", { name: "Retry original booking", exact: true }).click();
    await page.getByText("Booking request confirmed. Check its current status in the queue.", { exact: true }).waitFor();
    await page.getByLabel("New demo patient code").fill("0113");
    await page.getByRole("button", { name: "Register patient", exact: true }).click();
    await page.getByText("Patient registered.", { exact: true }).waitFor();
    await page.getByLabel("Time", { exact: true }).selectOption("09:30");
    await page.getByRole("button", { name: "Book appointment", exact: true }).click();
    await page.getByRole("row").filter({ hasText: "Demo Patient 0113" }).waitFor();
  } finally { release?.(); await browser.close(); }
});

test("staff review retries the same action after a lost response", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    const session = { staffId: "staff-1", role: "receptionist", csrfToken: "csrf-fixture" };
    const review = { id: 42, instance: "instance-fixture", alias: "Demo Patient 0042", reason: "Review", ownerId: "staff-2", receiverId: "staff-1", status: "open", revision: 3 };
    await page.route("**/api/staff/session", route => route.fulfill({ json: session }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [review] }));
    const calls = [];
    await page.route("**/api/cancellation-reviews/42/actions", async route => {
      calls.push({ headers: route.request().headers(), body: route.request().postData() });
      if (calls.length === 1) await route.abort("connectionfailed");
      else await route.fulfill({ json: { id: 1 } });
    });
    await page.goto(baseURL + "/staff/#reviews");
    await page.getByText("Demo Patient 0042").waitFor();
    await page.getByLabel("Action reason or evidence").fill("Accepted for review");
    await page.getByRole("button", { name: "Accept", exact: true }).click();
    await page.getByRole("region", { name: "Unconfirmed review action" }).waitFor();
    await page.reload();
    await page.getByRole("button", { name: "Retry original action" }).click();
    await page.getByRole("region", { name: "Unconfirmed review action" }).waitFor({ state: "hidden" });
    assert.equal(calls.length, 2);
    assert.equal(calls[0].headers["idempotency-key"], calls[1].headers["idempotency-key"]);
    assert.equal(calls[0].headers["demo-instance"], "instance-fixture");
    assert.equal(calls[0].headers["x-csrf-token"], "csrf-fixture");
    assert.equal(calls[0].body, calls[1].body);
    assert.equal(JSON.parse(calls[0].body).expectedRevision, 3);
  } finally { await browser.close(); }
});

test("staff can inspect handoff history without losing the current owner", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf", instance: "instance" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [{ id: 9, instance: "instance", alias: "Demo Patient 0009", reason: "Review", ownerId: "owner", receiverId: null, status: "open", revision: 2 }] }));
    let loads = 0;
    await page.route("**/api/cancellation-reviews/9/events", route => {
      loads++;
      return route.fulfill({ json: [
        { id: 1, action: "unavailable", detail: "No coverage", actorId: "owner", affectedReceiverId: "receiver", recordedAt: "2031-02-01T10:00:00Z" },
        { id: 2, action: "declined", detail: "Old event", actorId: "other", affectedReceiverId: null, recordedAt: "2031-02-01T09:00:00Z" },
        { id: 3, action: "offered", detail: "Old offer", actorId: "owner", receiverId: "legacy-receiver", affectedReceiverId: null, recordedAt: "2031-02-01T08:00:00Z" },
      ] });
    });
    await page.goto(baseURL + "/staff/#reviews");
    await page.getByText("Demo Patient 0009").waitFor();
    assert.equal(loads, 0);
    await page.getByRole("button", { name: "Load review history" }).click();
    const history = page.getByRole("region", { name: "Review 9 history" });
    await history.getByText(/No coverage.*receiver receiver/).waitFor();
    await history.getByText(/Old event.*receiver not recorded/).waitFor();
    await history.getByText(/Old offer.*receiver legacy-receiver/).waitFor();
    await page.getByText(/owner Staff owner/).waitFor();
    await Promise.all([page.waitForResponse("**/api/cancellation-reviews/9/events"), page.getByRole("button", { name: "Refresh review history" }).click()]);
    assert.equal(loads, 2);
  } finally { await browser.close(); }
});

test("staff can record an escalation note without transferring ownership", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    const review = { id: 9, instance: "instance", alias: "Demo Patient 0009", reason: "Review", ownerId: "owner", receiverId: "receiver", status: "open", revision: 2, lastEscalation: null };
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf", instance: "instance" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [review] }));
    let submitted;
    await page.route("**/api/cancellation-reviews/9/actions", route => {
      submitted = route.request().postDataJSON();
      review.lastEscalation = submitted.detail; review.revision++;
      return route.fulfill({ json: { id: 1 } });
    });
    await page.goto(baseURL + "/staff/#reviews");
    await page.getByText(/do not send notifications or change ownership/).waitFor();
    await page.getByLabel("Action reason or evidence").fill("Asked the duty lead for help");
    await page.getByRole("button", { name: "Record escalation note" }).click();
    await page.getByText("Latest escalation note: Asked the duty lead for help").waitFor();
    assert.equal(submitted.action, "escalation_noted");
    assert.equal(submitted.expectedRevision, 2);
    await page.getByText(/owner Staff owner.*offered to Staff receiver/).waitFor();
  } finally { await browser.close(); }
});

test("escalation contact retries acknowledgment without transferring review ownership", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    const review = { id: 9, instance: "instance", alias: "Demo Patient 0009", reason: "Review", ownerId: "owner", receiverId: "receiver", status: "open", revision: 2, escalationStaffId: "contact", escalationEligible: true, escalationWorkId: 3, escalationWorkState: "actionable" };
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "contact", role: "receptionist", csrfToken: "csrf", instance: "instance" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [review] }));
    const calls = [];
    await page.route("**/api/cancellation-reviews/9/actions", route => {
      calls.push({ body: route.request().postData(), key: route.request().headers()["idempotency-key"] });
      if (calls.length === 1) return route.abort("connectionfailed");
      review.escalationWorkState = "acknowledged"; review.revision++;
      return route.fulfill({ json: { id: 1 } });
    });
    await page.goto(baseURL + "/staff/#reviews");
    await page.getByLabel("Action reason or evidence").fill("I will review it");
    await page.getByRole("button", { name: "Acknowledge escalation work" }).click();
    await page.getByRole("button", { name: "Retry original action" }).click();
    await page.getByText(/Escalation work #3: acknowledged/).waitFor();
    assert.deepEqual(calls[0], calls[1]);
    assert.equal(JSON.parse(calls[0].body).action, "escalation_acknowledged");
    await page.getByText(/owner Staff owner.*offered to Staff receiver/).waitFor();
  } finally { await browser.close(); }
});

test("staff can offer a review and recover from a rejected receiver", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [{ id: 9, instance: "instance", alias: "Demo Patient 0009", reason: "Review", ownerId: "owner", receiverId: null, status: "open", revision: 1 }] }));
    await page.route("**/api/staff/directory", route => route.fulfill({ json: [{ staffId: "owner", displayName: "Owner", role: "receptionist" }, { staffId: "receiver-1", displayName: "Receiver One", role: "receptionist" }, { staffId: "viewer-1", displayName: "A Viewer", role: "reception_viewer" }] }));
    let submitted;
    await page.route("**/api/cancellation-reviews/9/actions", async route => { submitted = route.request().postDataJSON(); await route.fulfill({ status: 400, json: { error: "Choose an enabled reception staff member." } }); });
    await page.goto(baseURL + "/staff/#reviews");
    await page.getByRole("option", { name: "Receiver One" }).waitFor({ state: "attached" });
    const receivers = await page.getByRole("tabpanel", { name: "Cancellation reviews" }).getByLabel("Receiver").locator("option").allTextContents();
    assert.deepEqual(receivers, ["Choose a colleague", "Receiver One"]);
    await page.getByRole("tabpanel", { name: "Cancellation reviews" }).getByLabel("Receiver").selectOption({ label: "Receiver One" });
    await page.getByLabel("Action reason or evidence").fill("Please review");
    await page.getByRole("button", { name: "Offer to receiver" }).click();
    await page.getByText("Choose an enabled reception staff member.").waitFor();
    assert.equal(submitted.receiverId, "receiver-1");
    page.once("dialog", dialog => dialog.accept());
    await page.getByRole("button", { name: "Clear checked request" }).click();
    await page.getByRole("region", { name: "Unconfirmed review action" }).waitFor({ state: "hidden" });
  } finally { await browser.close(); }
});

test("staff follow-up clears a delay with instance-bound retry", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    const visit = { id: 44, instance: "instance", alias: "Demo Patient 0044", service: "general", status: "scheduled" };
    await page.route("**/api/appointments/delays?*", route => route.fulfill({ json: [{ appointment: visit, estimate: { id: 11, minutes: 15, uncertain: false } }] }));
    await page.route("**/api/appointments/notice-retries?*", route => route.fulfill({ json: [] }));
    const calls = [];
    await page.route("**/api/appointments/44/delays", async route => { calls.push(route.request().headers()); if (calls.length === 1) await route.abort("connectionfailed"); else await route.fulfill({ json: { id: 1 } }); });
    await page.goto(baseURL + "/staff/#follow-up");
    await page.getByLabel("Facility date").fill("2031-02-01");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByRole("button", { name: "Clear delay" }).click();
    await page.getByRole("button", { name: "Retry follow-up" }).click();
    await page.getByRole("region", { name: "Unconfirmed follow-up" }).waitFor({ state: "hidden" });
    assert.equal(calls.length, 2);
    assert.equal(calls[0]["idempotency-key"], calls[1]["idempotency-key"]);
    assert.equal(calls[0]["demo-instance"], "instance");
    assert.equal(calls[0]["x-csrf-token"], "csrf");
  } finally { await browser.close(); }
});

test("staff can refresh and clear a rejected stale follow-up", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    const visit = { id: 45, instance: "instance", alias: "Demo Patient 0045", service: "general", status: "scheduled" };
    let estimate = 11;
    await page.route("**/api/appointments/delays?*", route => route.fulfill({ json: [{ appointment: visit, estimate: { id: estimate, minutes: 15, uncertain: false } }] }));
    await page.route("**/api/appointments/notice-retries?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/appointments/45/delays", async route => { estimate = 12; await route.fulfill({ status: 409, json: { error: "The delay changed. Refresh the follow-up list." } }); });
    await page.goto(baseURL + "/staff/#follow-up");
    await page.getByLabel("Facility date").fill("2031-02-01");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByRole("button", { name: "Clear delay" }).click();
    await page.getByText("The delay changed. Refresh the follow-up list.").waitFor();
    await page.getByRole("button", { name: "Load follow-up" }).click();
    page.once("dialog", dialog => dialog.accept());
    await page.getByRole("button", { name: "Clear checked follow-up" }).click();
    await page.getByRole("region", { name: "Unconfirmed follow-up" }).waitFor({ state: "hidden" });
    assert.equal(await page.evaluate(() => sessionStorage.getItem("vaidyantra.staff.followup.pending.v1")), null);
  } finally { await browser.close(); }
});

test("staff can update an existing delay using its displayed version", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    const visit = { id: 46, instance: "instance", alias: "Demo Patient 0046", service: "general", status: "scheduled" };
    await page.route("**/api/appointments/delays?*", route => route.fulfill({ json: [{ appointment: visit, estimate: { id: 12, minutes: 15, uncertain: false } }] }));
    await page.route("**/api/appointments/notice-retries?*", route => route.fulfill({ json: [] }));
    let submitted;
    await page.route("**/api/appointments/46/delays", async route => { submitted = route.request().postDataJSON(); await route.fulfill({ json: { id: 13 } }); });
    await page.goto(baseURL + "/staff/#follow-up");
    await page.getByLabel("Facility date").fill("2031-02-01");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByLabel("Updated delay in minutes").fill("35");
    const response = page.waitForResponse((result) => result.url().endsWith("/api/appointments/46/delays") && result.request().method() === "POST");
    await page.getByRole("button", { name: "Update estimate" }).click();
    await response;
    assert.deepEqual(submitted, { minutes: 35, uncertain: false, expectedId: 12 });
  } finally { await browser.close(); }
});

test("staff can begin follow-up for an affected visit without overwriting existing records", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    const visit = { id: 47, instance: "instance", alias: "Demo Patient 0047", service: "general", status: "scheduled", latestDelayId: 8, latestNoticeId: 9 };
    await page.route("**/api/appointments/delays?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/appointments/notice-retries?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/scheduling-providers?*", route => route.fulfill({ json: [{ provider: "general", service: "general" }] }));
    await page.route("**/api/appointments/affected?*", route => route.fulfill({ json: [visit] }));
    let submitted;
    await page.route("**/api/appointments/47/delays", async route => { submitted = route.request().postDataJSON(); await route.fulfill({ json: { id: 1 } }); });
    await page.goto(baseURL + "/staff/#follow-up");
    await page.getByLabel("Facility date").fill("2031-02-01");
    await page.getByLabel("Provider for affected visits").selectOption("general");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    const response = page.waitForResponse((result) => result.url().endsWith("/api/appointments/47/delays") && result.request().method() === "POST");
    await page.getByRole("button", { name: "Record unknown delay" }).click();
    await response;
    assert.deepEqual(submitted, { minutes: 0, uncertain: true, expectedId: 8 });
    let contact;
    await page.route("**/api/appointments/47/notice-attempts", async route => { contact = route.request().postDataJSON(); await route.fulfill({ json: { id: 10 } }); });
    await page.getByRole("button", { name: "Load follow-up" }).click();
    const contactResponse = page.waitForResponse((result) => result.url().endsWith("/api/appointments/47/notice-attempts") && result.request().method() === "POST");
    await page.getByRole("button", { name: "Needs assisted contact" }).click();
    await contactResponse;
    assert.deepEqual(contact, { outcome: "assisted_contact", expectedId: 9 });
  } finally { await browser.close(); }
});

test("staff can prepare a delay message without sending it", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    const visit = { id: 48, instance: "instance", alias: "Demo Patient 0048", service: "general", status: "scheduled" };
    await page.route("**/api/appointments/delays?*", route => route.fulfill({ json: [{ appointment: visit, estimate: { id: 22, minutes: 15, uncertain: false } }] }));
    await page.route("**/api/appointments/notice-retries?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/message-templates", route => route.fulfill({ json: [{ id: 7, purpose: "delay", body: "Delayed: {{delay}}" }] }));
    let submitted;
    await page.route("**/api/appointments/48/message-drafts", async route => { submitted = route.request().postDataJSON(); await route.fulfill({ json: { content: "Delayed: approximately 15 minutes" } }); });
    await page.goto(baseURL + "/staff/#follow-up");
    await page.getByLabel("Facility date").fill("2031-02-01");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByLabel("Delay message template").selectOption("7");
    await page.getByRole("button", { name: "Prepare delay message" }).click();
    await page.getByText("Delayed: approximately 15 minutes").waitFor();
    await page.getByText("This draft has not been sent.").waitFor();
    assert.deepEqual(submitted, { templateId: 7, delayId: 22 });
  } finally { await browser.close(); }
});

test("staff can prepare a preparation message with a safe retry", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    await page.route("**/api/appointments/delays?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/appointments/notice-retries?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/message-templates", route => route.fulfill({ json: [{ id: 9, purpose: "preparation", body: "Please bring your documents." }] }));
    await page.route("**/api/appointments?date=*", route => route.fulfill({ json: [{ id: 52, instance: "instance", alias: "Demo Patient 0052", service: "general", status: "scheduled" }, { id: 53, instance: "instance", alias: "Cancelled", service: "general", status: "cancelled" }] }));
    const calls = [];
    await page.route("**/api/appointments/52/message-drafts", async route => { calls.push({ headers: route.request().headers(), body: route.request().postData() }); if (calls.length === 1) await route.abort("connectionfailed"); else await route.fulfill({ json: { content: "Please bring your documents." } }); });
    await page.goto(baseURL + "/staff/#follow-up"); await page.getByLabel("Facility date").fill("2031-02-01"); await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByLabel("Preparation message template").selectOption("9"); await page.getByRole("button", { name: "Load scheduled visits" }).click();
    assert.equal(await page.getByRole("region", { name: "Preparation messages" }).getByText("Cancelled", { exact: false }).count(), 0);
    await page.getByRole("button", { name: "Prepare message", exact: true }).click(); await page.getByRole("button", { name: "Retry follow-up" }).click();
    await page.getByText("This draft has not been sent.").waitFor(); assert.equal(calls.length, 2); assert.equal(calls[0].body, calls[1].body);
    assert.equal(calls[0].headers["idempotency-key"], calls[1].headers["idempotency-key"]); assert.equal(calls[0].headers["demo-instance"], "instance");
    assert.deepEqual(JSON.parse(calls[0].body), { templateId: 9 });
  } finally { await browser.close(); }
});

test("staff rescheduling retries the original destination after a lost response", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    await page.route("**/api/message-templates", route => route.fulfill({ json: [] }));
    await page.route("**/api/appointments/delays?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/appointments/notice-retries?*", route => route.fulfill({ json: [] }));
    await page.route("**/api/scheduling-providers?*", route => route.fulfill({ json: [{ provider: "general", service: "general" }] }));
    await page.route("**/api/appointments/affected?*", route => route.fulfill({ json: [{ id: 49, instance: "instance", alias: "Demo Patient 0049", service: "general", status: "scheduled", latestDelayId: 0, latestNoticeId: 0 }] }));
    await page.route("**/api/availability?*", route => route.fulfill({ json: [{ localTime: "10:00", policyVersion: 2, available: true }] }));
    const calls = [];
    await page.route("**/api/appointments/49/reschedule", async route => { calls.push({ headers: route.request().headers(), body: route.request().postData() }); if (calls.length === 1) await route.abort("connectionfailed"); else await route.fulfill({ json: { id: 50 } }); });
    await page.goto(baseURL + "/staff/#follow-up");
    await page.getByLabel("Facility date").fill("2031-02-01"); await page.getByLabel("Provider for affected visits").selectOption("general");
    await page.getByRole("button", { name: "Load follow-up" }).click();
    await page.getByText("Find a replacement time for Demo Patient 0049").click();
    await page.getByLabel("Replacement date").fill("2031-02-02"); await page.getByRole("button", { name: "Find times" }).click();
    await page.getByLabel("Replacement time").selectOption("10:00");
    page.once("dialog", dialog => dialog.accept()); await page.getByRole("button", { name: "Move appointment" }).click();
    await page.getByRole("button", { name: "Retry follow-up" }).click();
    await page.getByRole("region", { name: "Unconfirmed follow-up" }).waitFor({ state: "hidden" });
    assert.equal(calls.length, 2); assert.equal(calls[0].body, calls[1].body);
    assert.equal(calls[0].headers["demo-instance"], "instance"); assert.equal(calls[0].headers["x-csrf-token"], "csrf");

    assert.deepEqual(JSON.parse(calls[0].body), { localTime: "2031-02-02T10:00", policyVersion: 2 });
  } finally { await browser.close(); }
});

test("staff queue admission retries with the same policy and instance", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    await page.route("**/api/queue-policy", route => route.fulfill({ json: { version: 3, allowExpedited: true } }));
    await page.route("**/api/outpatient-queue", route => route.fulfill({ json: [] }));
    await page.route("**/api/scheduling-policy", route => route.fulfill({ json: { today: "2031-02-01" } }));
    await page.route("**/api/appointments?date=*", route => route.fulfill({ json: [{ id: 51, instance: "instance", alias: "Demo Patient 0051", service: "general", status: "scheduled" }] }));
    const calls = [];
    await page.route("**/api/appointments/51/queue", async route => { calls.push({ headers: route.request().headers(), body: route.request().postData() }); if (calls.length === 1) await route.abort("connectionfailed"); else await route.fulfill({ json: { id: 1 } }); });
    await page.goto(baseURL + "/staff/#queue"); await page.getByRole("button", { name: "Load outpatient queue" }).click();
    await page.getByLabel("Queue action reason").fill("Arrived"); await page.getByLabel("Visit kind").selectOption("walk_in");
    await page.getByRole("button", { name: "Admit to queue" }).click(); await page.getByRole("button", { name: "Retry queue action" }).click();
    await page.getByRole("region", { name: "Unconfirmed queue action" }).waitFor({ state: "hidden" });
    assert.equal(calls.length, 2); assert.equal(calls[0].body, calls[1].body); assert.equal(calls[0].headers["idempotency-key"], calls[1].headers["idempotency-key"]);
    assert.equal(calls[0].headers["demo-instance"], "instance"); assert.equal(calls[0].headers["x-csrf-token"], "csrf");
    assert.deepEqual(JSON.parse(calls[0].body), { policyVersion: 3, entryKind: "walk_in", priority: "routine", reason: "Arrived", expectedId: 0 });
  } finally { await browser.close(); }
});

test("printing a queue ticket includes only the selected visit's ticket", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "owner", role: "receptionist", csrfToken: "csrf" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ json: [] }));
    await page.route("**/api/queue-policy", route => route.fulfill({ json: { version: 3, allowExpedited: true } }));
    await page.route("**/api/outpatient-queue", route => route.fulfill({ json: [
      { appointment: { id: 51, instance: "instance", alias: "Demo Patient 0051", service: "general", status: "checked_in" }, action: { id: 1, ticket: "ticket-one", entryKind: "scheduled", priority: "routine" } },
      { appointment: { id: 52, instance: "instance", alias: "Demo Patient 0052", service: "general", status: "checked_in" }, action: { id: 2, ticket: "ticket-two", entryKind: "scheduled", priority: "routine" } },
    ] }));
    await page.route("**/api/scheduling-policy", route => route.fulfill({ json: { today: "2031-02-01" } }));
    await page.route("**/api/appointments?date=*", route => route.fulfill({ json: [] }));
    await page.goto(baseURL + "/staff/#queue");
    await page.getByRole("button", { name: "Load outpatient queue" }).click();
    await page.emulateMedia({ media: "print" });
    await page.evaluate(() => { window.print = () => { const slip = document.querySelector(".queue-ticket-print"); window.printedTicket = { text: slip.textContent, visible: getComputedStyle(slip).visibility, workspace: getComputedStyle(document.querySelector("#outpatient-heading")).visibility }; }; });
    await page.getByRole("listitem").filter({ hasText: "Demo Patient 0051" }).getByRole("button", { name: "Print queue ticket" }).click();
    const printed = await page.evaluate(() => window.printedTicket);
    assert.match(printed.text, /ticket-one/); assert.match(printed.text, /2031-02-01/);
    assert.doesNotMatch(printed.text, /ticket-two|Demo Patient/);
    assert.equal(printed.visible, "visible"); assert.equal(printed.workspace, "hidden");
    assert.equal(await page.locator("body").evaluate(body => body.classList.contains("printing-queue-ticket")), false);
  } finally { await browser.close(); }
});

test("scheduling admin publishes a policy with recoverable session-bound retry", { timeout: 30_000 }, async () => {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage(); page.setDefaultTimeout(8_000);
    await page.route("**/api/staff/session", route => route.fulfill({ json: { staffId: "admin", role: "scheduling_admin", csrfToken: "csrf", instance: "instance" } }));
    await page.route("**/api/cancellation-reviews", route => route.fulfill({ status: 403, json: { error: "Forbidden" } }));
    const calls = [];
    await page.route("**/api/queue-policy", async route => { calls.push({ headers: route.request().headers(), body: route.request().postData() }); if (calls.length === 1) await route.abort("connectionfailed"); else await route.fulfill({ json: { version: 1 } }); });
    await page.goto(baseURL + "/staff/#policy");
    await page.getByRole("heading", { name: "Reception policy administration" }).waitFor();
    await page.getByLabel("Policy reason").fill("Approved outpatient queue");
    await page.getByRole("button", { name: "Publish queue policy" }).click();
    await page.getByRole("button", { name: "Retry policy action" }).click();
    await page.getByText("Published. Refresh the relevant workspace to use the new version.").waitFor();
    assert.equal(calls.length, 2); assert.equal(calls[0].body, calls[1].body);
    assert.equal(calls[0].headers["idempotency-key"], calls[1].headers["idempotency-key"]);
    assert.equal(calls[0].headers["demo-instance"], "instance"); assert.equal(calls[0].headers["x-csrf-token"], "csrf");
    const targetCalls = [];
    await page.route("**/api/cancellation-review-policy", async route => { targetCalls.push({ headers: route.request().headers(), body: route.request().postData() }); if (targetCalls.length === 1) await route.abort("connectionfailed"); else await route.fulfill({ json: { version: 1 } }); });
    await page.getByLabel("Response target in minutes").fill("60");
    await page.getByLabel("Response target reason").fill("Synthetic target");
    await page.getByRole("button", { name: "Publish response target" }).click();
    await page.getByRole("button", { name: "Retry policy action" }).click();
    await page.getByText("Published. Refresh the relevant workspace to use the new version.").waitFor();
    assert.equal(targetCalls.length, 2); assert.equal(targetCalls[0].body, targetCalls[1].body);
    assert.deepEqual(JSON.parse(targetCalls[0].body), { dueMinutes: 60, reason: "Synthetic target" });
    assert.equal(targetCalls[0].headers["idempotency-key"], targetCalls[1].headers["idempotency-key"]);

  } finally { await browser.close(); }
});
