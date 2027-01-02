// Shared by the browser tests: the pages to visit and a signed-in page that records what goes wrong.
import fs from "node:fs";
import path from "node:path";
import { chromium, firefox, webkit } from "playwright";

// BROWSER picks the engine: chromium (Chrome, Edge), firefox, or webkit (Safari).
export const browserName = process.env.BROWSER || "chromium";

export function launch() {
  const engine = { chromium, firefox, webkit }[browserName];
  if (!engine) throw new Error(`unknown BROWSER ${browserName}: choose chromium, firefox or webkit`);
  return engine.launch();
}

const siteTabs = [
  "overview",
  "app",
  "wordpress",
  "deploy",
  "stats",
  "usage",
  "files",
  "databases",
  "redirects",
  "cron",
  "access",
  "terminal",
  "backups",
  "settings",
];

export const brokenText = /\bundefined\b|\bNaN\b|\[object Object\]|Invalid Date/;

export function pages(cfg) {
  return {
    server: [
      "/",
      "/monitoring",
      "/activity",
      "/logs",
      "/alerts",
      "/users",
      "/terminal",
      "/updates",
      "/email",
      ...["overview", "firewall", "fail2ban", "ssh", "malware"].map((t) => `/security/${t}`),
      ...["plans", "snapshots", "destinations"].map((t) => `/backups/${t}`),
    ],
    everyone: [
      "/sites",
      "/help",
      "/settings/security",
      "/no-such-page",
      ...siteTabs.map((t) => `/sites/${cfg.site}/${t}`),
    ],
    otherSites: cfg.sites
      .filter((s) => s.id !== cfg.site)
      .flatMap((s) => [`/sites/${s.id}/overview`, `/sites/${s.id}/deploy`]),
  };
}

export async function openAs(browser, cfg, role, viewport, theme) {
  const ctx = await browser.newContext({ ignoreHTTPSErrors: true, viewport });
  // No theme leaves the panel on its own starting theme; a theme is what a person picked.
  if (theme) await ctx.addInitScript((t) => localStorage.setItem("skp-theme", t), theme);
  await ctx.addCookies([
    {
      name: "__Host-skp_session",
      value: cfg.sessions[role].cookie,
      url: cfg.base + "/",
      secure: true,
      httpOnly: true,
      sameSite: "Strict",
    },
  ]);
  const page = await ctx.newPage();
  const found = [];
  page.on("pageerror", (e) => found.push(`script error: ${e.message}`));
  page.on(
    "console",
    (m) =>
      m.type() === "error" && !m.text().startsWith("Failed to load resource") && found.push(`console: ${m.text()}`),
  );
  page.on("dialog", (d) => {
    found.push(`browser dialog opened: ${d.message()}`);
    void d.dismiss();
  });
  // A wrong password (401 "invalid") and a request to confirm the password (403) are normal answers.
  page.on("response", async (r) => {
    const u = new URL(r.url());
    if (!u.pathname.startsWith("/api/") || (r.status() < 500 && r.status() !== 401 && r.status() !== 403)) return;
    const code = r.status() < 500 ? (await r.json().catch(() => ({}))).error?.code : "";
    if (code === "invalid" || code === "confirm_required") return;
    found.push(`${r.request().method()} ${u.pathname} answered ${r.status()}${code ? ` (${code})` : ""}`);
  });
  return { ctx, page, found };
}

// The requests a page has started and not yet finished, to name what a page that never loads waits for.
const inFlight = new WeakMap();

function track(page) {
  if (inFlight.has(page)) return;
  const open = new Set();
  inFlight.set(page, open);
  page.on("request", (r) => open.add(r));
  page.on("requestfinished", (r) => open.delete(r));
  page.on("requestfailed", (r) => open.delete(r));
}

export async function visit(cfg, page, path) {
  track(page);
  const url = new URL(path, cfg.base).href;
  try {
    await page.goto(url, { waitUntil: "load" });
  } catch (e) {
    const seen = await page
      .evaluate(() => ({ url: location.href, readyState: document.readyState }))
      .catch((x) => ({ error: x.message.split("\n")[0] }));
    // Playwright sometimes loses track of a Firefox navigation in a new context: goto never
    // settles though the page loaded (microsoft/playwright#42183, closed without a fix; 5 times in a
    // week here, always Firefox). The browser's word that this very page is complete settles it.
    if (browserName === "firefox" && e.name === "TimeoutError" && seen.url === url && seen.readyState === "complete") {
      console.log(`note: Playwright lost Firefox's navigation to ${path}; the browser says the page loaded`);
    } else {
      // A new error: Node prints an uncaught error's stack, which keeps the message it was made with.
      const open = [...inFlight.get(page)].map((r) => `${r.method()} ${r.url()} (${r.resourceType()})`);
      throw new Error(
        `${e.message}\nstill waiting for: ${open.join(", ") || "no request"}\nthe page says: ${JSON.stringify(seen)}`,
        { cause: e },
      );
    }
  }
  await page.waitForTimeout(1500);
  await settled(page);
}

// The checks look at the page as a person sees it once it has settled: its fonts in and its
// entrance animations and transitions over (endless ones, like a spinner, never settle). A fading
// page is see-through for a moment, which a contrast check would measure as faint text.
export async function settled(page) {
  await page.evaluate(() => document.fonts.ready);
  await page.waitForFunction(() =>
    document.getAnimations().every((a) => a.playState !== "running" || a.effect?.getTiming().iterations === Infinity),
  );
}

// What a person would see as broken on the page now.
export async function seenProblems(page) {
  const seen = await page.evaluate(() => ({
    text: document.body.innerText,
    alerts: [...document.querySelectorAll('[role="alert"]')].map((a) => a.textContent.trim()),
    overflow: document.documentElement.scrollWidth - window.innerWidth,
  }));
  const found = seen.alerts.map((a) => `error shown: ${a}`);
  if (seen.overflow > 1) found.push(`scrolls sideways by ${seen.overflow}px`);
  const bad = seen.text.match(brokenText);
  if (bad) found.push(`broken text: ...${seen.text.slice(Math.max(0, bad.index - 40), bad.index + 40)}...`);
  return found;
}

export function report(outDir, problems, done) {
  fs.writeFileSync(path.join(outDir, "problems.txt"), problems.join("\n") + "\n");
  if (problems.length) {
    console.error(`\n${problems.length} problems:\n${problems.join("\n")}`);
    process.exit(1);
  }
  console.log(`${done} (${browserName})`);
}
