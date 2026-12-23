// Run against the staff-mode demo server with synthetic sign-in enabled.
import assert from "node:assert/strict";
import { test } from "node:test";
import { chromium } from "playwright";

const baseURL = process.env.FRONT_DESK_TEST_URL ?? "http://127.0.0.1:8080";

async function signIn(page, label) {
  await page.goto(`${baseURL}/staff/`);
  await page.getByRole("button", { name: label, exact: true }).click();
  await page.getByRole("button", { name: "Sign out" }).waitFor();
  await page.getByRole("tab").first().waitFor();
}

async function checkTab(page, tab) {
  await page.getByRole("tab", { name: tab, exact: true }).click();
  await page.getByRole("tabpanel", { name: tab, exact: true }).waitFor();

  const issues = await page.evaluate(() => {
    const errors = [];
    const headings = document.querySelectorAll("h1").length;
    if (headings !== 1) errors.push(`Expected one h1, found ${headings}`);
    const width = document.documentElement.scrollWidth;
    if (innerWidth === 375 && width > innerWidth) errors.push(`Page width ${width}px exceeds 375px`);
    return errors;
  });

  // Use Playwright's accessible name computation for controls, including SVG buttons.
  const named = role => page.getByRole(role, { name: /\S/ });
  const actions = named("button").or(named("link")).or(named("tab"));
  for (const [selector, names] of [
    ["input, select, textarea", page.getByLabel(/\S/)],
    ['button, a[href], [role="button"], [role="link"]', actions],
  ]) {
    const controls = page.locator(selector).filter({ visible: true });
    if (await controls.and(names).count() === await controls.count()) continue;
    for (const control of await controls.all()) {
      if (!await control.and(names).count()) {
        issues.push(`Missing accessible name: ${await control.evaluate(element => element.outerHTML)}`);
      }
    }
  }

  await page.keyboard.press("Tab");
  const focusError = await page.evaluate(() => {
    const element = document.activeElement;
    if (!element || element === document.body) return "Tab did not focus a page element";
    const style = getComputedStyle(element);
    if (style.outlineStyle === "none" && style.boxShadow === "none") {
      return `Missing focus indicator: ${element.outerHTML}`;
    }
  });
  if (focusError) issues.push(focusError);
  return issues;
}

test("staff workspace accessibility across all demo accounts and tabs", { timeout: 300_000 }, async (t) => {
  const browser = await chromium.launch();
  t.signal.addEventListener("abort", () => void browser.close());
  const violations = [];
  let visits = 0;
  try {
    const page = await browser.newPage();
    page.setDefaultTimeout(10_000);
    await page.goto(`${baseURL}/staff/`);
    const buttons = page.locator(".staff-account-list button");
    await buttons.first().waitFor();
    const accounts = await buttons.evaluateAll(items => items.map(item => item.getAttribute("aria-label")));
    for (const label of [
      "Demo receptionist", "Demo nurse", "Demo doctor", "Demo laboratory technician",
      "Demo pharmacist", "Demo stores manager", "Demo stores viewer",
      "Demo scheduling administrator", "Demo identity steward",
    ]) {
      if (!accounts.includes(label)) violations.push(`Missing sign-in button: ${label}`);
    }
    for (const account of accounts) {
      let desktopTabs;
      for (const width of [1280, 375]) {
        await page.setViewportSize({ width, height: 900 });
        try {
          await signIn(page, account);
        } catch (error) {
          violations.push(`${account} / ${width}px / sign-in: ${error.message}`);
          await page.context().clearCookies();
          continue;
        }
        const tabs = await page.getByRole("tab").allTextContents();
        if (width === 1280) desktopTabs = tabs;
        for (const tab of desktopTabs ?? []) {
          if (!tabs.includes(tab)) violations.push(`${account} / ${width}px / missing tab: ${tab}`);
        }
        for (const tab of tabs) {
          const context = `${account} / ${width}px / ${tab}`;
          t.signal.throwIfAborted();
          try {
            const issues = await checkTab(page, tab);
            visits++;
            for (const issue of issues) violations.push(`${context}: ${issue}`);
          } catch (error) {
            violations.push(`${context}: ${error.message}`);
          }
        }
        await page.getByRole("button", { name: "Sign out" }).click();
        await buttons.first().waitFor();
      }
    }
    console.log(`actual coverage: checked ${visits} tab visits across ${accounts.length} demo accounts`);
  } finally {
    await browser.close();
  }
  assert.equal(violations.length, 0, violations.map(issue => `AccessibilityError: ${issue}`).join("\n"));
});
