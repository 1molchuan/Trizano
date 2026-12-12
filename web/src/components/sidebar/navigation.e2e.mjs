// Run with node --test on the local native/web/parity bench after up.sh.
// PLAYWRIGHT_CORE names the same installation used by shoot.mjs.
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { test } from "node:test";

test("opening a session past More scrolls its sidebar row into view", async (t) => {
  const work = process.env.PARITY_WORK;
  const { chromium } = createRequire(import.meta.url)(process.env.PLAYWRIGHT_CORE);
  const browser = await chromium.launch({ executablePath: process.env.CHROMIUM ?? "/usr/bin/chromium" });
  t.after(() => browser.close());
  const page = await browser.newPage({ storageState: `${work}/signin.json`, viewport: { width: 1200, height: 480 } });
  const hub = `http://localhost:${readFileSync(`${work}/port`, "utf8").trim()}`;
  const { sessions } = JSON.parse(readFileSync(`${work}/seed.json`, "utf8"));
  const title = "长会话：多轮对话";
  await page.goto(hub);
  const list = page.locator('[data-slot="sidebar-content"]');
  const more = list.getByText("更多", { exact: true }).first();
  await more.waitFor();
  const row = list.getByRole("link").filter({ hasText: title });
  assert.equal(await row.count(), 0);
  const first = new URL(await list.locator('a[href^="/s/"]').first().getAttribute("href"), hub);
  await page.goto(new URL(sessions[title], first).href);
  // The deep link can load its session before the workspace list arrives.
  await more.waitFor();
  await row.waitFor();
  const bounds = await row.evaluate((el) => {
    const viewport = el.closest('[data-slot="scroll-area-viewport"]');
    const { top, bottom } = viewport.getBoundingClientRect();
    const rect = el.getBoundingClientRect();
    return { top, bottom, rowTop: rect.top, rowBottom: rect.bottom, scroll: viewport.scrollTop };
  });
  assert.ok(bounds.scroll > 0 && bounds.rowTop >= bounds.top && bounds.rowBottom <= bounds.bottom, JSON.stringify(bounds));
});
