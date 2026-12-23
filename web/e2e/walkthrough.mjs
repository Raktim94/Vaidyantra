// Regressions found by walking the app as staff and patients (safety, data and blocked bugs
// that live in the browser). The server is mocked per page, so these need only the built app.
import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";

const baseURL = process.env.FRONT_DESK_TEST_URL ?? "http://127.0.0.1:8080";

// Opens the staff workspace as `role` on a real (non-demo) installation. `routes` maps a path
// to a JSON value or a route handler; anything not listed answers with an empty list.
async function open(role, hash, routes, body) {
  const browser = await chromium.launch();
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(8_000);
    const all = {
      "/api/staff/session": { staffId: "me", role, csrfToken: "csrf", instance: "instance" },
      "/api/setup/status": { demo: false, setupRequired: false, facilityName: "Synthetic clinic" },
      // Screens that are mounted but not under test still expect these shapes.
      "/api/emergency/intervals": { minutes: [] },
      "/api/beds": { admissions: [], wards: [], cleaning: [], capabilities: [], departments: [] },
      "/api/inventory/stock": { lines: [], hasMore: false },
      "/api/equipment": { equipment: [], outages: [] },
      "/api/facility": { departments: [], operatingTimeZone: "Asia/Kolkata", profile: { name: "Synthetic clinic", type: "clinic", address: "", phone: "", email: "", registrationId: "", publicListing: false } },
      "/api/dashboard": { today: "2030-01-01", patients: 0, services: [], days: [], activity: [], teamByRole: [] },
      "/api/scheduling-policy": { today: "2030-01-01", timeZone: "Asia/Kolkata", opensMinute: 480, closesMinute: 1080, slotMinutes: 30 },
      "/api/facility-clock": { today: "2030-01-01", timeZone: "Asia/Kolkata" },
      "/api/operations/departments": { departments: [], totals: {}, from: "2030-01-01", to: "2030-01-01" },
      "/api/operations/recorded-arrivals": { start: "2030-01-01", endExclusive: "2030-01-02", timeZone: "Asia/Kolkata", days: [] },
      ...routes,
    };
    await page.route("**/api/**", (route) => {
      const handler = all[new URL(route.request().url()).pathname] ?? [];
      return typeof handler === "function" ? handler(route) : route.fulfill({ json: handler });
    });
    await page.goto(`${baseURL}${hash}`);
    await body(page);
  } finally { await browser.close(); }
}

test("a wristband verdict disappears when the identifiers change", { timeout: 30_000 }, () =>
  open("receptionist", "/staff/#wristbands", {
    "/api/wristbands/verify": { outcome: "verified", verified: true },
  }, async (page) => {
    const panel = page.getByRole("tabpanel", { name: "Wristbands" });
    await panel.getByLabel("Band code").fill("a".repeat(32));
    await panel.getByLabel("Full name").fill("Synthetic Patient");
    await panel.getByLabel("Chart code").fill("0001");
    await panel.getByRole("button", { name: "Check", exact: true }).click();
    await panel.getByText(/Verified/).waitFor();
    await panel.getByLabel("Full name").fill("Another Patient");
    await panel.getByText(/Verified/).waitFor({ state: "hidden" });
  }));

test("an incident list reloads when its tab is opened again", { timeout: 30_000 }, () => {
  let items = [];
  return open("receptionist", "/staff/#incidents", {
    "/api/incidents": (route) => route.fulfill({ json: items }),
  }, async (page) => {
    await page.getByText("Report an incident or complaint to start the list.").waitFor();
    items = [{ id: 1, kind: "incident", summary: "Filed by a colleague", severity: "low", state: "reported", revision: 1 }];
    await page.getByRole("tab", { name: "Queue", exact: true }).click();
    await page.getByRole("tab", { name: "Incidents", exact: true }).click();
    await page.getByText(/Filed by a colleague/).waitFor();
  });
});

test("a team role changes only after Save", { timeout: 30_000 }, () => {
  let patches = 0;
  const account = { staffId: "other", displayName: "Synthetic Staff", username: "synthetic", role: "receptionist", enabled: true, mustChangePassword: false, lockedUntil: null, departmentId: null, department: null };
  return open("facility_admin", "/staff/#team", {
    "/api/staff/accounts": [account],
    "/api/staff/accounts/other": (route) => { patches++; return route.fulfill({ json: {} }); },
  }, async (page) => {
    await page.getByLabel("Role: Synthetic Staff").selectOption("doctor");
    await page.getByRole("button", { name: "Save changes" }).waitFor();
    assert.equal(patches, 0);
    await page.getByRole("button", { name: "Save changes" }).click();
    await page.getByText("Role updated. They sign in again to use it.").waitFor();
    assert.equal(patches, 1);
  });
});

test("the queue policy form shows what is published", { timeout: 30_000 }, () =>
  open("scheduling_admin", "/staff/#policy", {
    "/api/queue-policy": { allowExpedited: true },
  }, async (page) => {
    await page.waitForFunction(() => document.querySelector("#queue-policy")?.parentElement?.querySelector("input[type=checkbox]")?.checked);
  }));

test("each stock discrepancy keeps its own note, and a dispatch clears the form", { timeout: 30_000 }, () => {
  const row = (id) => ({ id, dispatchId: id, itemName: `Synthetic item ${id}`, lot: "L", destination: "Ward", missing: 1, baseUnit: "pad", owner: null, ownerEnabled: null, claimNote: null, resolutionNote: null });
  return open("stores_manager", "/staff/#inventory", {
    "/api/inventory/stock": { lines: [{ receiptId: 1, itemName: "Synthetic gauze", baseUnit: "pad", lot: "L", expiry: "2030-01-01", location: "central", quantity: 9, expired: false }], hasMore: false },
    "/api/inventory/discrepancies": [row(1), row(2)],
    "/api/inventory/dispatches": { id: 1 },
  }, async (page) => {
    const notes = page.getByLabel("Follow-up note");
    await notes.first().fill("Only this one");
    assert.equal(await notes.nth(1).inputValue(), "");
    await page.getByLabel("Dispatch from central").selectOption("1");
    await page.getByLabel("Destination").fill("Ward");
    await page.getByLabel("Dispatch quantity").fill("2");
    await page.getByRole("button", { name: "Dispatch stock" }).click();
    await page.getByText("Transfer record saved.").waitFor();
    assert.equal(await page.getByLabel("Dispatch quantity").inputValue(), "");
  });
});

test("an ended session in stores goes back to sign-in", { timeout: 30_000 }, () =>
  open("stores_manager", "/staff/#inventory", {
    "/api/inventory/items": (route) => route.request().method() === "POST" ? route.fulfill({ status: 401, json: { error: "A current staff session is required." } }) : route.fulfill({ json: [] }),
  }, async (page) => {
    for (const field of ["Name", "Form", "Strength", "Base unit"]) await page.getByLabel(field, { exact: true }).fill("pad");
    await page.getByRole("button", { name: "Add item" }).click();
    await page.getByText("Your staff session expired. Sign in again.").waitFor();
  }));

test("a doctor's first screen shows unacknowledged critical results", { timeout: 30_000 }, () =>
  open("doctor", "/staff/", {
    "/api/scheduling-policy": { today: "2030-01-01", timeZone: "Asia/Kolkata" },
    "/api/lab/sendouts": { criticalAcks: [{ acknowledgedAt: null }, { acknowledgedAt: "2030-01-01T00:00:00Z" }] },
  }, async (page) => {
    await page.getByRole("alert").filter({ hasText: "Critical results waiting for acknowledgement: 1" }).waitFor();
  }));

test("a nurse sees whose admission number was typed", { timeout: 30_000 }, () =>
  open("nurse", "/staff/#nursing", {
    "/api/beds": { admissions: [{ id: 7, patientName: "Synthetic Patient", wardName: "Ward A", bedLabel: "A1", status: "placed", requiredCapabilities: [] }], wards: [], cleaning: [], capabilities: [], departments: [] },
    "/api/facility-clock": { today: "2030-01-01", timeZone: "Asia/Kolkata" },
  }, async (page) => {
    await page.getByLabel("Admission ID").fill("7");
    await page.getByText("Recording for: Synthetic Patient · Ward A A1").waitFor();
    await page.getByLabel("Admission ID").fill("8");
    await page.getByText("No open admission has this number.").waitFor();
  }));

test("an ended patient session returns to the sign-in form", { timeout: 30_000 }, () =>
  open("receptionist", "/account/", {
    "/api/customer/me": { name: "Synthetic Patient", email: "p@example.test" },
    "/api/customer/dependents": (route) => route.request().method() === "POST" ? route.fulfill({ status: 401, json: { error: "Sign in to continue." } }) : route.fulfill({ json: [] }),
    "/api/public/facility": { services: [] },
  }, async (page) => {
    const family = page.locator("form").filter({ has: page.getByRole("button", { name: /Add/ }) });
    await family.locator("input:not([type=date])").first().fill("Synthetic Child");
    await family.locator("input[type=date]").fill("2020-01-01");
    await family.getByRole("button", { name: /Add/ }).click();
    await page.getByRole("heading", { name: "Sign in" }).waitFor();
  }));

test("an emergency action is not saved over a colleague's newer change", { timeout: 30_000 }, () => {
  const item = { id: 1, subject: "Synthetic A", arrivalNote: "", triageLevel: 3, state: "in_assessment", revision: 2, destination: "", overdue: false, nextReassessmentAt: "2030-01-01T00:00:00Z" };
  let current = item;
  return open("doctor", "/staff/#emergency", {
    "/api/emergency": (route) => route.fulfill({ json: [current] }),
  }, async (page) => {
    await page.getByRole("button", { name: "Manage case" }).click();
    current = { ...item, triageLevel: 1, revision: 3 };
    await page.getByRole("button", { name: "Refresh workspace" }).click();
    await page.getByRole("alert").filter({ hasText: "A colleague changed this case." }).waitFor();
    assert.equal(await page.getByRole("button", { name: "Save action" }).isDisabled(), true);
  });
});

test("the team list stays usable on a laptop and Assignments opens in view", { timeout: 30_000 }, () => {
  const account = { staffId: "other", displayName: "Synthetic Staff", username: "synthetic", role: "receptionist", enabled: true, mustChangePassword: false, lockedUntil: null, departmentId: null, department: null };
  return open("facility_admin", "/staff/#team", {
    "/api/staff/accounts": Array.from({ length: 8 }, (_, i) => ({ ...account, staffId: `s${i}`, username: `user${i}`, displayName: `Synthetic Staff ${i}` })),
  }, async (page) => {
    const button = page.getByRole("button", { name: "Assignments" }).first();
    for (const width of [768, 1280, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      assert((await button.boundingBox()).width > 80, `button keeps its label at ${width}px`);
      assert(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth), `no sideways scroll at ${width}px`);
    }
    await button.click();
    const top = () => page.getByRole("region", { name: "Manage assignments" }).evaluate((element) => element.getBoundingClientRect().top);
    await page.waitForTimeout(1000);
    assert((await top()) < 800, "the panel is scrolled into view");
  });
});

test("the visit date is locked while a note is typed but unsigned", { timeout: 30_000 }, () => {
  const visit = { id: 1, patientId: 1, service: "consultation", status: "handed_off", startsAt: "2030-01-01T05:00:00Z", waitingSince: null, instance: "instance", alias: "Synthetic Patient", handedOffAt: "2030-01-01T05:00:00Z", readyForDoctor: true };
  return open("doctor", "/staff/#doctor", {
    "/api/appointments": [visit, { ...visit, id: 2, patientId: 2, alias: "Second Patient" }],
    "/api/appointments/2/visit-note": (route) => route.fulfill({ status: 404, json: {} }),
    "/api/appointments/1/visit-note": (route) => route.fulfill({ status: 404, json: {} }),
  }, async (page) => {
    await page.getByRole("button", { name: "Visit note", exact: true }).first().click();
    await page.getByRole("textbox", { name: /^Complaint/ }).fill("Synthetic cough");
    assert.equal(await page.getByLabel("Visit date").isDisabled(), true);
    await page.getByRole("button", { name: "Visit note", exact: true }).first().click();
    await page.getByText("Sign or close the visit note to change the date.").waitFor();
    await page.waitForTimeout(300);
    assert.equal(await page.getByLabel("Visit date").isDisabled(), true);
    await page.getByRole("button", { name: "Hide visit note" }).click();
    await page.getByRole("button", { name: "Visit note", exact: true }).first().click();
    await page.getByRole("textbox", { name: /^Complaint/ }).fill("");
    await page.locator("input[type=date]:enabled").first().waitFor(); // the lock lifts after a re-render
  });
});
