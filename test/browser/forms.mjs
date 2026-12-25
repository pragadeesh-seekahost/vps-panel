// usage: node test/browser/forms.mjs SESSIONS.json OUT_DIR
// Fills every form the owner can reach with empty, very long, Unicode and hostile values and sends it.
// A refusal is fine; a script error, server error, browser dialog, broken or technical message is not.
// Then opens every page again to check that whatever was saved shows as plain text.
import fs from "node:fs";
import { launch, openAs, pages, report, seenProblems, visit } from "./session.mjs";

const [cfgFile, outDir] = process.argv.slice(2);
const cfg = JSON.parse(fs.readFileSync(cfgFile, "utf8"));
fs.mkdirSync(outDir, { recursive: true });

const values = [
  { name: "empty", text: "", number: "" },
  { name: "long", text: "a".repeat(5000), number: "99999999999999999999" },
  { name: "unicode", text: "Ünïcödé 名前 🙂 مرحبا ‮evil", number: "-1" },
  { name: "markup", text: `"><img src=x onerror=alert(1)><script>alert(2)</script>{{7*7}}`, number: "1.5" },
  { name: "path", text: "../../../../etc/passwd", number: "0" },
  { name: "spaces", text: "   ", number: "-0" },
];
const opener = /^(add|new|create|edit|change|set up|install|invite|connect|upload|import|rename|move|copy)\b/i;
const sender = /^(add|save|create|apply|set|install|upload|import|connect|rename|move|copy|change|search|show|send)\b/i;
const risky = /delete|remove|sign out|log ?out|reset|revoke|disable|turn o|uninstall|restore|new password/i;
const technical = /panic|goroutine|runtime error|sql:|sqlite|stack trace|exit status \d|errno|\{".*":/i;
const fields = [
  "",
  '[type="text"]',
  '[type="email"]',
  '[type="url"]',
  '[type="search"]',
  '[type="password"]',
  '[type="number"]',
]
  .map((t) => (t ? `input${t}:visible:enabled` : "input:not([type]):visible:enabled"))
  .concat("textarea:visible:enabled")
  .join(", ");

const label = async (el) => ((await el.getAttribute("aria-label")) || (await el.innerText())).trim();

// Where text can be typed and sent: forms, cards with inputs, and whatever an "add" or "edit" button opens.
async function places(page) {
  const found = [];
  for (let i = 0; i < (await page.locator("form").count()); i++) found.push({ form: i });
  const cards = page.locator("main section");
  for (let i = 0; i < (await cards.count()); i++) {
    const card = cards.nth(i);
    if ((await card.locator(fields).count()) > 0 && (await card.locator("form").count()) === 0) found.push({ card: i });
  }
  const buttons = page.locator("main button:visible");
  for (let i = 0; i < (await buttons.count()); i++) {
    const name = await label(buttons.nth(i));
    if (opener.test(name) && !risky.test(name)) found.push({ opener: name, nth: i });
  }
  return found;
}

async function open(page, place) {
  if (place.form !== undefined) return page.locator("form").nth(place.form);
  if (place.card !== undefined) return page.locator("main section").nth(place.card);
  const button = page.locator("main button:visible").nth(place.nth);
  if ((await label(button)) !== place.opener) return null;
  await button.evaluate((b) => (b.closest("section") ?? b.closest("main")).setAttribute("data-form-test", ""));
  await button.click();
  await page.waitForTimeout(300);
  const dialog = page.locator('[role="dialog"]:visible').last();
  return (await dialog.count()) ? dialog : page.locator("[data-form-test]");
}

// Buttons that another part of the page covers, so they cannot be clicked.
async function covered(area) {
  return area.locator("button:visible").evaluateAll((buttons) =>
    buttons.flatMap((b) => {
      b.scrollIntoView({ block: "center" });
      const r = b.getBoundingClientRect();
      return b.contains(document.elementFromPoint(r.x + r.width / 2, r.y + r.height / 2))
        ? []
        : [(b.innerText || b.getAttribute("aria-label") || "").trim()];
    }),
  );
}

// The form's own submit button, else the first button named like an action.
async function sendButton(area) {
  const buttons = area.locator("button:visible");
  let named = null;
  for (let i = 0; i < (await buttons.count()); i++) {
    const button = buttons.nth(i);
    const name = await label(button);
    if (risky.test(name)) continue;
    if ((await button.getAttribute("type")) === "submit") return (await button.isEnabled()) ? { button, name } : null;
    if (!named && sender.test(name)) named = { button, name };
  }
  return named && (await named.button.isEnabled()) ? named : null;
}

const browser = await launch();
const problems = [];
const { ctx, page, found } = await openAs(browser, cfg, "owner", { width: 1440, height: 900 });
const { server, everyone } = pages(cfg);
let sent = 0;
for (const p of [...server, ...everyone]) {
  await visit(cfg, page, p);
  for (const place of await places(page)) {
    // Every field at once, then each field alone while the others keep their defaults.
    for (let only = -1, fieldCount = 0; only < fieldCount; only++) {
      for (const v of values) {
        await visit(cfg, page, p);
        found.length = 0;
        const area = await open(page, place).catch(() => null);
        const inputs = area?.locator(fields);
        fieldCount = inputs ? await inputs.count() : 0;
        if (fieldCount === 0) break;
        const what = place.opener ?? (place.form !== undefined ? `form ${place.form}` : `card ${place.card}`);
        if (only === -1 && v === values[0]) {
          problems.push(
            ...(await covered(area)).map((b) => `${p} ${what}: button "${b}" is covered by another part of the page`),
          );
        }
        for (let i = 0; i < fieldCount; i++) {
          if (only !== -1 && i !== only) continue;
          const input = inputs.nth(i);
          await input.fill((await input.getAttribute("type")) === "number" ? v.number : v.text).catch(() => {});
        }
        const boxes = area.locator('input[type="checkbox"]:visible:enabled');
        if ((await boxes.count()) > 0 && (await area.locator('input[type="checkbox"]:checked').count()) === 0)
          await boxes.first().check();
        const send = await sendButton(area);
        if (
          !send ||
          !(await send.button.click({ timeout: 5000 }).then(
            () => true,
            () => false,
          ))
        )
          continue;
        sent++;
        await page.waitForTimeout(1200);
        for (const s of await seenProblems(page)) {
          if (!s.startsWith("error shown: ") || technical.test(s) || s.length > 400) found.push(s);
        }
        const where = `${p} ${what} → "${send.name}" with ${v.name} in ${only === -1 ? "every field" : `field ${only + 1}`}`;
        problems.push(...[...new Set(found)].map((f) => `${where}: ${f.slice(0, 300)}`));
        console.log(`${found.length ? "FAIL" : "ok  "} ${where}`);
      }
    }
  }
}
for (const p of [...server, ...everyone]) {
  await visit(cfg, page, p);
  found.length = 0;
  found.push(...(await seenProblems(page)).filter((s) => !s.startsWith("error shown: ")));
  problems.push(...[...new Set(found)].map((f) => `after the forms, ${p}: ${f.slice(0, 300)}`));
}
await ctx.close();
await browser.close();
report(outDir, problems, `ok: ${sent} forms sent with hostile values, nothing broke`);
