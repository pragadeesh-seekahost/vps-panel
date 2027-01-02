// usage: node test/browser/crawl.mjs SESSIONS.json OUT_DIR
// Opens every page as every role and fails on script errors, server errors, refused requests,
// error messages, broken text, sideways scrolling and serious accessibility problems, on the dark
// starting theme and on light.
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";
import { launch, openAs, pages, report, seenProblems, visit } from "./session.mjs";

const require = createRequire(import.meta.url);
const axe = fs.readFileSync(require.resolve("axe-core/axe.min.js"), "utf8");
const [cfgFile, outDir] = process.argv.slice(2);
const cfg = JSON.parse(fs.readFileSync(cfgFile, "utf8"));
fs.mkdirSync(outDir, { recursive: true });

const { server, everyone, otherSites } = pages(cfg);
const desktop = { width: 1440, height: 900 };
const phone = { width: 390, height: 844 };
const runs = [
  { role: "owner", viewport: desktop, pages: [...server, ...everyone, ...otherSites] },
  { role: "owner", viewport: phone, pages: [...server, ...everyone, ...otherSites] },
  { role: "owner", viewport: desktop, theme: "light", pages: [...server, ...everyone, ...otherSites] },
  { role: "admin", viewport: desktop, pages: [...server, ...everyone] },
  { role: "site_manager", viewport: desktop, pages: [...server, ...everyone] },
  { role: "viewer", viewport: phone, pages: [...server, ...everyone] },
];

const browser = await launch();
const problems = [];
for (const run of runs) {
  const { ctx, page, found } = await openAs(browser, cfg, run.role, run.viewport, run.theme);
  for (const p of run.pages) {
    found.length = 0;
    await visit(cfg, page, p);
    found.push(...(await seenProblems(page)));
    // A list of deploys or other jobs: its newest log opens over the page.
    const log = page.getByRole("button", { name: "View log" }).first();
    if (await log.isVisible().catch(() => false)) {
      await log.click();
      await page.waitForTimeout(800);
      found.push(...(await seenProblems(page)));
    }
    await page.evaluate(axe);
    const a11y = await page.evaluate(async () => {
      const r = await window.axe.run(document, { runOnly: ["wcag2a", "wcag2aa"], resultTypes: ["violations"] });
      return r.violations
        .filter((v) => v.impact === "critical" || v.impact === "serious")
        .map(
          (v) =>
            `${v.id}: ${v.nodes
              .map((n) => n.target.join(" "))
              .slice(0, 3)
              .join(", ")}`,
        );
    });
    found.push(...a11y.map((v) => `accessibility: ${v}`));
    const where = `${run.role} ${run.viewport.width}px${run.theme ? ` ${run.theme}` : ""} ${p}`;
    // Taken before the screenshot, which adds a style of its own that the panel's CSP refuses.
    const seen = [...new Set(found)];
    if (seen.length) {
      await page.screenshot({
        path: path.join(outDir, `${run.role}-${run.viewport.width}${run.theme ?? ""}${p.replaceAll("/", "_")}.png`),
        fullPage: true,
      });
      problems.push(...seen.map((f) => `${where}: ${f}`));
    }
    console.log(`${seen.length ? "FAIL" : "ok  "} ${where}`);
  }
  await ctx.close();
}
await browser.close();
report(outDir, problems, "ok: every page, every role, desktop and phone, dark and light");
