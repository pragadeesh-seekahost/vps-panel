import { ReactNode } from "react";
import { BarChart3, FileQuestion, FileText, Globe2, Link2, Reply } from "lucide-react";
import { Bars } from "../../charts";
import { Card, Choice, Kpi, Row } from "../../ui";
import { SiteTop } from "./common";

const nf = new Intl.NumberFormat("en-GB");

/** A ranked list with a soft bar behind each entry, sized against the first. */
function TopList({ entries }: { entries: [string, number][] }) {
  const top = entries[0][1];
  return (
    <ul className="space-y-1.5">
      {entries.map(([name, n]) => (
        <li key={name} className="relative flex items-center justify-between gap-4 px-3 py-2 text-sm">
          <span
            className="absolute inset-y-0 left-0 rounded-lg bg-brand-soft/70"
            style={{ width: `${(n / top) * 100}%` }}
          />
          <span className="relative min-w-0 truncate">{name}</span>
          <span className="relative tabular-nums text-ink-muted">{nf.format(n)}</span>
        </li>
      ))}
    </ul>
  );
}

const answers = [
  { label: "2xx OK", n: 389214, cls: "bg-green" },
  { label: "3xx Redirect", n: 14880, cls: "bg-brand" },
  { label: "4xx Not found", n: 8206, cls: "bg-amber" },
  { label: "5xx Error", n: 630, cls: "bg-red" },
];

function Detail({ children }: { children: ReactNode }) {
  return <div className="mt-2 text-sm text-ink-muted">{children}</div>;
}

export default function Stats() {
  const sum = answers.reduce((a, p) => a + p.n, 0);
  return (
    <>
      <SiteTop current="Stats" />

      <div className="mt-6 grid grid-cols-2 gap-6 xl:grid-cols-4">
        <Kpi label="Visitors" value="38,412">
          <Detail>Counted once a day</Detail>
        </Kpi>
        <Kpi label="Page views" value="121,806">
          <Detail>Pages people opened</Detail>
        </Kpi>
        <Kpi label="Data sent" value="12.6" unit="GB">
          <Detail>412,930 requests</Detail>
        </Kpi>
        <Kpi label="Bots" value="9,420">
          <Detail>Search engines and tools</Detail>
        </Kpi>
      </div>

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Visitors"
          icon={<BarChart3 />}
          actions={<Choice label="Period" options={["Today", "7 days", "30 days", "12 months"]} value="7 days" />}
        >
          <Choice label="Measure" options={["Visitors", "Page views", "Requests"]} value="Visitors" />
          <div className="mt-5">
            <Bars values={[4920, 5310, 5080, 5640, 6100, 5450, 5912]} height={130} labels={["16 Dec", "Today"]} />
          </div>
        </Card>
        <Card className="xl:col-span-4" follow bodyClass="flex flex-col" title="Answers" icon={<Reply />}>
          <div className="flex h-2.5 gap-0.5 overflow-hidden rounded-full">
            {answers.map((p) => (
              <div key={p.label} className={p.cls} style={{ width: `${Math.max((p.n / sum) * 100, 1.5)}%` }} />
            ))}
          </div>
          <dl className="mt-4 flex flex-1 flex-col justify-between divide-y divide-line">
            {answers.map((p) => (
              <div key={p.label} className="flex items-center gap-2.5 py-3 text-sm">
                <span className={`h-2.5 w-2.5 rounded-full ${p.cls}`} />
                <dt className="text-ink-muted">{p.label}</dt>
                <dd className="ml-auto tabular-nums">{nf.format(p.n)}</dd>
              </div>
            ))}
          </dl>
        </Card>
      </Row>

      <Row className="xl:grid-cols-2">
        <Card title="Top pages" icon={<FileText />}>
          <TopList
            entries={[
              ["/", 41200],
              ["/shop/", 18930],
              ["/product/linen-shirt/", 6410],
              ["/blog/", 5120],
              ["/contact/", 2980],
              ["/product/wool-scarf/", 2240],
            ]}
          />
        </Card>
        <Card follow title="Came from" icon={<Link2 />}>
          <TopList
            entries={[
              ["google.com", 14210],
              ["facebook.com", 3402],
              ["instagram.com", 2118],
              ["bing.com", 1206],
              ["duckduckgo.com", 640],
              ["pinterest.com", 512],
            ]}
          />
        </Card>
      </Row>

      <Row className="xl:grid-cols-2">
        <Card title="Countries" icon={<Globe2 />}>
          <TopList
            entries={[
              ["United Kingdom", 18420],
              ["India", 6210],
              ["United States", 5860],
              ["Germany", 2110],
              ["Ireland", 1340],
              ["Canada", 980],
            ]}
          />
        </Card>
        <Card follow wash="warm" title="Pages not found (404)" icon={<FileQuestion />}>
          <TopList
            entries={[
              ["/old-shop/", 412],
              ["/product/summer-dress/", 236],
              ["/blog/2023/sale/", 118],
              ["/favicon.png", 96],
              ["/images/logo-old.png", 54],
              ["/checkout/old/", 21],
            ]}
          />
        </Card>
      </Row>
    </>
  );
}
