// usage: node test/browser/signedout.mjs SESSIONS.json OUT_DIR
// What a signed-out visitor sees: the sign-in page on a first visit, and the "session ended" notice
// only for someone whose session really ended.
import { chromium } from "playwright";
import fs from "node:fs";
import path from "node:path";
import { openAs, report, seenProblems, visit } from "./session.mjs";

const [cfgFile, outDir] = process.argv.slice(2);
const cfg = JSON.parse(fs.readFileSync(cfgFile, "utf8"));
fs.mkdirSync(outDir, { recursive: true });

const desktop = { width: 1440, height: 900 };
const phone = { width: 390, height: 844 };
const browser = await chromium.launch();
const problems = [];

async function check(where, page, sessionEnded) {
  const found = await seenProblems(page);
  const text = await page.innerText("body");
  if (!text.includes("Sign in")) found.push("the sign-in page is not shown");
  if (/session ended/i.test(text) !== sessionEnded) {
    found.push(sessionEnded ? "does not say the session ended" : "says a session ended that never existed");
  }
  if (found.length) {
    await page.screenshot({ path: path.join(outDir, `signedout-${where.replaceAll(" ", "-")}.png`), fullPage: true });
  }
  problems.push(...found.map((f) => `${where}: ${f}`));
  console.log(`${found.length ? "FAIL" : "ok  "} ${where}`);
}

for (const viewport of [desktop, phone]) {
  const ctx = await browser.newContext({ ignoreHTTPSErrors: true, viewport });
  const page = await ctx.newPage();
  await visit(cfg, page, "/");
  await check(`first visit ${viewport.width}px`, page, false);
  await ctx.close();
}

const { ctx, page } = await openAs(browser, cfg, "owner", desktop);
await visit(cfg, page, "/");
await ctx.clearCookies();
await page.getByRole("button", { name: "Websites" }).first().click();
await page.waitForTimeout(1500);
await check("session ended 1440px", page, true);
await ctx.close();

await browser.close();
report(outDir, problems, "ok: signed-out pages");
