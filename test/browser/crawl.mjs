// usage: node test/browser/crawl.mjs SESSIONS.json OUT_DIR
// Opens every page as every role and fails on script errors, server errors, refused requests,
// error messages, broken text, sideways scrolling and serious accessibility problems.
import { chromium } from "playwright";
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const require = createRequire(import.meta.url);
const axe = fs.readFileSync(require.resolve("axe-core/axe.min.js"), "utf8");
const [cfgFile, outDir] = process.argv.slice(2);
const cfg = JSON.parse(fs.readFileSync(cfgFile, "utf8"));
fs.mkdirSync(outDir, { recursive: true });

const siteTabs = ["overview", "app", "wordpress", "stats", "usage", "files", "databases", "redirects", "cron", "access", "terminal", "backups"];
const serverPages = [
  "/",
  "/monitoring",
  "/activity",
  "/logs",
  "/alerts",
  "/users",
  "/terminal",
  "/updates",
  ...["overview", "firewall", "fail2ban", "ssh", "malware"].map((t) => `/security/${t}`),
  ...["plans", "snapshots", "destinations"].map((t) => `/backups/${t}`),
];
const everyonePages = ["/sites", "/help", "/settings/security", "/no-such-page", ...siteTabs.map((t) => `/sites/${cfg.site}/${t}`)];
const otherSites = cfg.sites.filter((s) => s.id !== cfg.site).map((s) => `/sites/${s.id}/overview`);
const runs = [
  { role: "owner", viewport: { width: 1440, height: 900 }, pages: [...serverPages, ...everyonePages, ...otherSites] },
  { role: "owner", viewport: { width: 390, height: 844 }, pages: [...serverPages, ...everyonePages] },
  { role: "admin", viewport: { width: 1440, height: 900 }, pages: [...serverPages, ...everyonePages] },
  { role: "site_manager", viewport: { width: 1440, height: 900 }, pages: [...serverPages, ...everyonePages] },
  { role: "viewer", viewport: { width: 390, height: 844 }, pages: [...serverPages, ...everyonePages] },
];
const brokenText = /\bundefined\b|\bNaN\b|\[object Object\]|Invalid Date/;

const browser = await chromium.launch();
const problems = [];
for (const run of runs) {
  const ctx = await browser.newContext({ ignoreHTTPSErrors: true, viewport: run.viewport });
  const s = cfg.sessions[run.role];
  await ctx.addCookies([{ name: "__Host-skp_session", value: s.cookie, url: cfg.base + "/", secure: true, httpOnly: true, sameSite: "Strict" }]);
  const page = await ctx.newPage();
  let found = [];
  page.on("pageerror", (e) => found.push(`script error: ${e.message}`));
  page.on("console", (m) => m.type() === "error" && !m.text().startsWith("Failed to load resource") && found.push(`console: ${m.text()}`));
  page.on("response", (r) => {
    const u = new URL(r.url());
    if (u.pathname.startsWith("/api/") && (r.status() >= 500 || r.status() === 401 || r.status() === 403)) {
      found.push(`${r.request().method()} ${u.pathname} answered ${r.status()}`);
    }
  });
  for (const p of run.pages) {
    found = [];
    await page.goto(cfg.base + p, { waitUntil: "load" });
    await page.waitForTimeout(1500);
    const seen = await page.evaluate(() => ({
      text: document.body.innerText,
      alerts: [...document.querySelectorAll('[role="alert"]')].map((a) => a.textContent.trim()),
      overflow: document.documentElement.scrollWidth - window.innerWidth,
    }));
    if (seen.overflow > 1) found.push(`scrolls sideways by ${seen.overflow}px`);
    for (const a of seen.alerts) found.push(`error shown: ${a}`);
    const bad = seen.text.match(brokenText);
    if (bad) found.push(`broken text: ...${seen.text.slice(Math.max(0, bad.index - 40), bad.index + 40)}...`);
    await page.evaluate(axe);
    const a11y = await page.evaluate(async () => {
      const r = await window.axe.run(document, { runOnly: ["wcag2a", "wcag2aa"], resultTypes: ["violations"] });
      return r.violations.filter((v) => v.impact === "critical" || v.impact === "serious").map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).slice(0, 3).join(", ")}`);
    });
    for (const v of a11y) found.push(`accessibility: ${v}`);
    const where = `${run.role} ${run.viewport.width}px ${p}`;
    if (found.length) {
      const shot = path.join(outDir, `${run.role}-${run.viewport.width}${p.replaceAll("/", "_")}.png`);
      await page.screenshot({ path: shot, fullPage: true });
      problems.push(...[...new Set(found)].map((f) => `${where}: ${f}`));
    }
    console.log(`${found.length ? "FAIL" : "ok  "} ${where}`);
  }
  await ctx.close();
}
await browser.close();
fs.writeFileSync(path.join(outDir, "problems.txt"), problems.join("\n") + "\n");
if (problems.length) {
  console.error(`\n${problems.length} problems:\n${problems.join("\n")}`);
  process.exit(1);
}
console.log("ok: every page, every role, desktop and phone");
