import { Cpu, Package, ScrollText, SlidersHorizontal } from "lucide-react";
import { Badge, Button, Card, Input, Row } from "../../ui";
import { SiteTop } from "./common";

const variables = [
  ["DATABASE_URL", "mysql://shop:••••••••@localhost/shop"],
  ["STRIPE_SECRET_KEY", "••••••••••••••••"],
  ["NODE_ENV", "production"],
];

const log = [
  "> shop@2.4.0 start",
  "> node dist/server.js",
  "",
  "[14:02:11] Listening on 127.0.0.1:3001",
  "[14:02:11] Connected to the database",
  "[14:06:40] GET /api/products 200 38 ms",
  "[14:06:41] GET /api/cart 200 12 ms",
  "[14:07:02] POST /api/checkout 201 214 ms",
  "[14:09:15] GET /api/products?page=2 200 41 ms",
];

export default function App() {
  return (
    <>
      <SiteTop site="shop" current="App" />

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="App"
          icon={<Cpu />}
          actions={
            <Badge tone="green" dot>
              Running
            </Badge>
          }
        >
          <dl className="grid grid-cols-1 gap-6 sm:grid-cols-3">
            {[
              ["Running since", "2 hours ago"],
              ["Memory in use", "182 MB"],
              ["Restarts after a crash", "0"],
            ].map(([k, v]) => (
              <div key={k}>
                <dt className="text-sm text-ink-muted">{k}</dt>
                <dd className="mt-1 text-xl font-medium tabular-nums">{v}</dd>
              </div>
            ))}
          </dl>
          <div className="mt-6 flex flex-wrap gap-3">
            <Button variant="secondary">Restart</Button>
            <Button variant="secondary">Stop</Button>
          </div>
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash="brand"
          bodyClass="flex flex-col"
          title="Dependencies"
          icon={<Package />}
        >
          <p className="text-sm text-ink-muted">
            Runs npm install, then npm run build if package.json has a build script, then restarts the app.
          </p>
          <div className="mt-auto pt-4">
            <Button>Install dependencies</Button>
          </div>
        </Card>
      </Row>

      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="Settings" icon={<SlidersHorizontal />}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <Input label="Node.js version" value="22" />
            <Input label="Memory limit" value="512" suffix="MB" />
            <Input label="Port" value="3001" />
          </div>
          <Input className="mt-4" label="Start command" value="npm start" />

          <span className="mb-1.5 mt-5 block text-sm text-ink-muted">Environment variables</span>
          <ul className="divide-y divide-line rounded-xl ring-1 ring-inset ring-line">
            {variables.map(([k, v]) => (
              <li key={k} className="flex items-center justify-between gap-4 px-4 py-3 text-sm">
                <span className="font-mono text-[13px]">{k}</span>
                <span className="min-w-0 truncate font-mono text-[13px] text-ink-muted">{v}</span>
              </li>
            ))}
          </ul>

          <span className="mb-1.5 mt-5 block text-sm text-ink-muted">Static files</span>
          <div className="flex items-center justify-between gap-4 rounded-xl px-4 py-3 text-sm ring-1 ring-inset ring-line">
            <span className="font-mono text-[13px]">/assets/</span>
            <span className="font-mono text-[13px] text-ink-muted">dist/public/assets</span>
          </div>

          <div className="mt-6 flex flex-wrap items-center gap-3">
            <Button>Save and restart</Button>
            <Button variant="secondary">Add variable</Button>
            <Button variant="secondary">Add static folder</Button>
          </div>
        </Card>
        <Card
          className="xl:col-span-5"
          follow
          bodyClass="flex flex-col"
          title="Log"
          icon={<ScrollText />}
          actions={<span className="text-sm text-ink-faint">Updated every few seconds</span>}
        >
          <pre className="min-h-[280px] flex-1 overflow-auto rounded-xl bg-[#0f141c] p-5 font-mono text-[12.5px] leading-6 text-[#d6dde8]">
            {log.join("\n")}
          </pre>
        </Card>
      </Row>
    </>
  );
}
