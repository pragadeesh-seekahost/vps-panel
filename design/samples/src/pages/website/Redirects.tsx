import { CornerUpRight, FileQuestion } from "lucide-react";
import { Button, Card, Input, Row, Select } from "../../ui";
import { SiteTop } from "./common";

const redirects = [
  { from: "/old-shop/", to: "/shop/", type: "301 Permanent" },
  { from: "/summer-sale/", to: "/shop/sale/", type: "302 Temporary" },
  { from: "/blog/old-post/", to: "https://blog.example/new-post/", type: "301 Permanent" },
];

/** Paths visitors asked for this week that do not exist, from the Stats tab. */
const missing = [
  ["/product/summer-dress/", "236"],
  ["/blog/2023/sale/", "118"],
  ["/images/logo-old.png", "54"],
  ["/checkout/old/", "21"],
];

export default function Redirects() {
  return (
    <>
      <SiteTop current="Redirects" />

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Redirects"
          icon={<CornerUpRight />}
          actions={
            <Button size="sm" variant="secondary">
              Add redirect
            </Button>
          }
        >
          <div className="hidden grid-cols-[1fr_1.4fr_11rem] gap-3 pb-2 text-xs text-ink-faint md:grid">
            <span>From (path on this site)</span>
            <span>To (path or full address)</span>
            <span>Type</span>
          </div>
          <ul className="space-y-3">
            {redirects.map((r) => (
              <li key={r.from} className="grid grid-cols-1 gap-3 md:grid-cols-[1fr_1.4fr_11rem]">
                <Input value={r.from} />
                <Input value={r.to} />
                <Select value={r.type} className="w-full justify-between" />
              </li>
            ))}
          </ul>
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button>Save redirects</Button>
            <span className="text-sm text-ink-muted">Visitors' ?query is kept.</span>
          </div>
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash="warm"
          bodyClass="flex flex-col"
          title="Pages not found (404)"
          icon={<FileQuestion />}
          actions={<span className="text-sm text-ink-faint">7 days</span>}
        >
          <ul className="flex flex-1 flex-col justify-between divide-y divide-line">
            {missing.map(([path, n]) => (
              <li key={path} className="flex items-center justify-between gap-3 py-3 text-sm">
                <span className="min-w-0 truncate">{path}</span>
                <span className="flex shrink-0 items-center gap-4">
                  <span className="tabular-nums text-ink-muted">{n}</span>
                  <button className="text-xs font-medium text-brand hover:underline">Redirect</button>
                </span>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
