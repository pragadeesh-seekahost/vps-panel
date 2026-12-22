// usage: node shoot.mjs OUT_DIR page[,page...] [light|dark] [open|closed]
import { chromium } from "../../test/browser/node_modules/playwright/index.mjs";
const [out, list, theme = "light", nav = "open"] = process.argv.slice(2);
const tag = (theme === "dark" ? "-dark" : "") + (nav === "closed" ? "-closed" : "");
const b = await chromium.launch();
for (const page of list.split(",")) {
  for (const [vw, w, h] of [["desktop", 1440, 900], ["phone", 390, 844]]) {
    const p = await b.newPage({ viewport: { width: w, height: h }, deviceScaleFactor: 2 });
    await p.goto(`http://127.0.0.1:5300/?theme=${theme}&nav=${nav}#${page}`, { waitUntil: "load" });
    await p.evaluate(() => document.fonts.ready);
    await p.waitForTimeout(600);
    await p.screenshot({ path: `${out}/${page}-${vw}${tag}.png`, fullPage: true });
    await p.close();
  }
}
await b.close();
