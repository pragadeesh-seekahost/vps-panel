import { chromium } from "/home/user/vps-panel/test/browser/node_modules/playwright/index.mjs";
const b = await chromium.launch();
for (const w of [1440, 1280, 1920]) {
  const p = await b.newPage({ viewport: { width: w, height: 900 } });
  for (const page of (process.argv[2] ?? "overview,website").split(",")) {
    await p.goto(`http://127.0.0.1:5300/#${page}`); await p.waitForTimeout(400);
    const r = await p.evaluate(() => {
      const out = [];
      document.querySelectorAll("section").forEach((sec) => {
        const h = sec.querySelector("h2"); if (!h) return;
        const body = sec.lastElementChild;
        // empty space = card body height minus the height of its content
        let content = 0; for (const c of body.children) content = Math.max(content, c.getBoundingClientRect().bottom - body.getBoundingClientRect().top);
        const pad = parseFloat(getComputedStyle(body).paddingBottom);
        out.push(`${h.textContent.slice(0,18).padEnd(18)} empty=${Math.round(body.clientHeight - content - pad)} scrolls=${body.scrollHeight > body.clientHeight + 1}`);
      });
      const nav = document.querySelector('nav[aria-label="Sections"]');
      if (nav) out.push(`tabs fit=${nav.scrollWidth <= nav.clientWidth} (${nav.scrollWidth}/${nav.clientWidth})`);
      return out;
    });
    console.log(`--- ${page} @${w}`); console.log(r.join("\n"));
  }
}
await b.close();
