# Design samples

Clickable samples of the new panel design, with sample data, for the owner to approve
page by page before each page is rebuilt in `web/`. Not shipped with the panel.

    npm install && npm run dev                  # http://127.0.0.1:5300/#overview
    node shoot.mjs shots overview,websites [light|dark] [open|closed]   # screenshots (uses the browser tests' Playwright)
    node measure.mjs overview,website           # empty space left in cards, at 1280, 1440 and 1920 wide

Pages: `#signin`, `#overview`, `#websites`, `#website` (and `-app`, `-wordpress`, `-stats`, `-usage`, `-files`, `-databases`, `-redirects`, `-cron`, `-access`, `-terminal`, `-backups`, `-settings`), `#add-website` (and `-creating`, `-wordpress`), `#monitoring`, `#logs`, `#alerts`, `#updates`, `#security` (and `-firewall`, `-fail2ban`, `-ssh`, `-malware`), `#backups` (and `-snapshots`, `-destinations`), `#users`, `#activity`, `#account`, `#terminal`, `#help`; without the sidebar: `#setup-1` to `#setup-4`, `#welcome`, `#enrol`.

## Rules the owner set

- White page, white cards with a firm grey border; lines inside cards are lighter.
- Light font weights: medium at most, never bold.
- Light and dark themes both work.
- Cards side by side are the same height; long content scrolls inside. No empty space in a card:
  move cards around instead.
- Each page's main control is a row of pills; the chosen one is filled blue.
- Tables spread across the whole card; the last column sits on the right edge.
- Each page has one highlighted card with a soft gradient, never the page's first card:
  warm for what needs the owner, blue for something good that is ready.
- No extra descriptions. Only what the owner needs to read or do.
- Sample data must be real: only things the panel actually reports.
- Minimal icons: only the small icon beside each card title. No icons inside list rows, option boxes or table cells.
