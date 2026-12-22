import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { BarChart3, FileQuestion, FileText, Globe2, Link2, Reply } from "lucide-react";
import { api, errorMessage, Site, SiteStats, StatsEntry, StatsPoint, StatsRange } from "../../api";
import { YAxis, niceMax, ticks, useBoxSize } from "../../components/chart";
import { Alert, Card, Choice, Kpi, Row } from "../../components/ui";
import { formatBytes } from "../../format";

export type Metric = "visitors" | "page_views" | "requests";

const metricLabel: Record<Metric, string> = { visitors: "Visitors", page_views: "Page views", requests: "Requests" };

const nf = new Intl.NumberFormat();
const compact = new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 });

function regionName(code: string): string {
  try {
    return new Intl.DisplayNames(undefined, { type: "region" }).of(code) ?? code;
  } catch {
    return code;
  }
}

function pointLabel(p: StatsPoint, range: StatsRange, long = false): string {
  if (range === "today") return p.label;
  const [y, m, d] = p.label.split("-").map(Number);
  if (range === "12m")
    return new Date(y!, m! - 1, 1).toLocaleDateString(
      undefined,
      long ? { month: "long", year: "numeric" } : { month: "short" },
    );
  return new Date(y!, m! - 1, d).toLocaleDateString(
    undefined,
    long ? { weekday: "short", day: "numeric", month: "short" } : { day: "numeric", month: "short" },
  );
}

export function Bars({
  points,
  metric,
  range,
  h = 240,
}: {
  points: StatsPoint[];
  metric: Metric;
  range: StatsRange;
  h?: number;
}) {
  const [box, { w }] = useBoxSize<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const top = 12;
  const bottom = 26;
  const values = points.map((p) => p[metric]);
  const yMax = niceMax(Math.max(0, ...values), 4);
  const yTicks = ticks(yMax, 2);
  const left = Math.max(...yTicks.map((t) => compact.format(t).length)) * 7.5 + 14;
  const plotH = h - top - bottom;
  const slot = (w - left) / Math.max(1, points.length);
  const barW = Math.max(2, Math.min(36, slot - 2));
  const every = Math.max(1, Math.ceil(54 / slot));
  const hp = hover !== null ? points[hover] : undefined;

  return (
    <div ref={box} className="relative w-full" onMouseLeave={() => setHover(null)}>
      <svg
        width={w}
        height={h}
        viewBox={`0 0 ${w} ${h}`}
        role="group"
        aria-label={`${metricLabel[metric]}, ${points.length} bars, highest ${nf.format(Math.max(0, ...values))}`}
        className="block"
      >
        <YAxis
          values={yTicks}
          y={(t) => top + plotH - (t / yMax) * plotH}
          left={left}
          right={w}
          label={(t) => compact.format(t)}
        />
        {points.map((p, i) => {
          const v = p[metric];
          const bh = v > 0 ? Math.max(3, (v / yMax) * plotH) : 0;
          const x = left + i * slot + (slot - barW) / 2;
          const r = Math.min(4, barW / 2, bh);
          return (
            <g key={p.label}>
              <rect
                x={left + i * slot}
                y={top}
                width={slot}
                height={plotH}
                fill={hover === i ? "rgb(var(--brand) / 0.08)" : "transparent"}
                onMouseEnter={() => setHover(i)}
                tabIndex={0}
                onFocus={() => setHover(i)}
                onBlur={() => setHover(null)}
                role="img"
                aria-label={`${pointLabel(p, range, true)}: ${nf.format(v)} ${metricLabel[metric].toLowerCase()}`}
              />
              {bh > 0 && (
                <path
                  d={`M${x},${top + plotH} v${-(bh - r)} q0,${-r} ${r},${-r} h${barW - 2 * r} q${r},0 ${r},${r} v${bh - r} z`}
                  fill="rgb(var(--brand))"
                  opacity={hover === null || hover === i ? 1 : 0.55}
                  pointerEvents="none"
                />
              )}
              {i % every === 0 && (
                <text
                  x={left + i * slot + slot / 2}
                  y={h - 8}
                  textAnchor="middle"
                  fontSize="12"
                  fill="rgb(var(--ink-faint))"
                  pointerEvents="none"
                >
                  {pointLabel(p, range)}
                </text>
              )}
            </g>
          );
        })}
      </svg>
      {hp && hover !== null && (
        <div
          className="pointer-events-none absolute top-2 z-10 -translate-x-1/2 whitespace-nowrap rounded-xl border-card border-edge bg-surface px-3 py-2 text-xs"
          style={{ left: Math.min(Math.max(left + hover * slot + slot / 2, 80), w - 80) }}
        >
          <div className="font-medium text-ink">{pointLabel(hp, range, true)}</div>
          <div className="mt-1 grid grid-cols-[auto_auto] gap-x-3 tabular-nums text-ink-muted">
            <span>Visitors</span>
            <span className="text-right text-ink">{nf.format(hp.visitors)}</span>
            <span>Page views</span>
            <span className="text-right text-ink">{nf.format(hp.page_views)}</span>
            <span>Requests</span>
            <span className="text-right text-ink">{nf.format(hp.requests)}</span>
          </div>
        </div>
      )}
    </div>
  );
}

/** A ranked list with a soft bar behind each entry, sized against the first. */
function TopList({
  entries,
  empty,
  render,
}: {
  entries: StatsEntry[];
  empty: string;
  render?: (key: string) => string;
}) {
  if (entries.length === 0) return <p className="text-sm text-ink-muted">{empty}</p>;
  const first = entries[0]!.count || 1;
  return (
    <ol className="space-y-1.5">
      {entries.map((e) => (
        <li key={e.key} className="relative flex items-center justify-between gap-4 px-3 py-2 text-sm">
          <span
            className="absolute inset-y-0 left-0 rounded-lg bg-brand-soft/70"
            style={{ width: `${(e.count / first) * 100}%` }}
            aria-hidden
          />
          <span className="relative min-w-0 truncate" title={e.key}>
            {render ? render(e.key) : e.key}
          </span>
          <span className="relative shrink-0 tabular-nums text-ink-muted">{nf.format(e.count)}</span>
        </li>
      ))}
    </ol>
  );
}

function Answers({ t }: { t: SiteStats["totals"] }) {
  const parts = [
    { label: "2xx OK", n: t.s2xx, cls: "bg-green" },
    { label: "3xx Redirect", n: t.s3xx, cls: "bg-brand" },
    { label: "4xx Not found", n: t.s4xx, cls: "bg-amber" },
    { label: "5xx Error", n: t.s5xx, cls: "bg-red" },
  ];
  const sum = parts.reduce((a, p) => a + p.n, 0);
  return (
    <Card className="xl:col-span-4" follow bodyClass="flex flex-col" title="Answers" icon={<Reply />}>
      <div className="flex h-2.5 gap-0.5 overflow-hidden rounded-full bg-track" aria-hidden>
        {sum > 0 &&
          parts
            .filter((p) => p.n > 0)
            .map((p) => (
              <div key={p.label} className={p.cls} style={{ width: `${Math.max((p.n / sum) * 100, 1.5)}%` }} />
            ))}
      </div>
      <dl className="mt-4 flex flex-1 flex-col justify-between divide-y divide-line">
        {parts.map((p) => (
          <div key={p.label} className="flex items-center gap-2.5 py-3 text-sm">
            <span className={`h-2.5 w-2.5 rounded-full ${p.cls}`} aria-hidden />
            <dt className="text-ink-muted">{p.label}</dt>
            <dd className="ml-auto tabular-nums">{nf.format(p.n)}</dd>
          </div>
        ))}
      </dl>
    </Card>
  );
}

const ranges: { value: StatsRange; label: string }[] = [
  { value: "today", label: "Today" },
  { value: "7d", label: "7 days" },
  { value: "30d", label: "30 days" },
  { value: "12m", label: "12 months" },
];

export default function Stats({ site }: { site: Site }) {
  const [range, setRange] = useState<StatsRange>("7d");
  const [metric, setMetric] = useState<Metric>("visitors");
  const q = useQuery({
    queryKey: ["site-stats", site.id, range],
    queryFn: () => api.siteStats(site.id, range),
    refetchInterval: 60_000,
  });
  const s = q.data;
  const t = s?.totals;

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!s || !t) return <p className="text-sm text-ink-muted">Loading…</p>;
  if (s.since === "") {
    return (
      <Row>
        <Card title="Visitors" icon={<BarChart3 />}>
          <p className="text-sm text-ink-muted">
            No visits yet. Stats appear here a few minutes after the site&apos;s first visitors.
          </p>
        </Card>
      </Row>
    );
  }
  const notFound = s.top.not_found.length > 0;
  const geo = s.geo;
  return (
    <>
      <div className="grid grid-cols-2 gap-6 xl:grid-cols-4">
        <Kpi label="Visitors" value={nf.format(t.visitors)}>
          <div className="mt-2 text-sm text-ink-muted">
            {range === "today" ? "Different people today" : "Counted once a day"}
          </div>
        </Kpi>
        <Kpi label="Page views" value={nf.format(t.page_views)}>
          <div className="mt-2 text-sm text-ink-muted">
            {t.visitors > 0 ? `${(t.page_views / t.visitors).toFixed(1)} per visitor` : "Pages people opened"}
          </div>
        </Kpi>
        <Kpi label="Data sent" value={formatBytes(t.bytes)}>
          <div className="mt-2 text-sm text-ink-muted">{nf.format(t.requests)} requests</div>
        </Kpi>
        <Kpi label="Bots" value={nf.format(t.bots)}>
          <div className="mt-2 text-sm text-ink-muted">Search engines and tools</div>
        </Kpi>
      </div>

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title={metricLabel[metric]}
          icon={<BarChart3 />}
          actions={<Choice label="Period" value={range} options={ranges} onChange={setRange} />}
        >
          <Choice
            label="Measure"
            value={metric}
            options={(Object.keys(metricLabel) as Metric[]).map((m) => ({ value: m, label: metricLabel[m] }))}
            onChange={setMetric}
          />
          <div className="mt-5">
            <Bars points={s.series} metric={metric} range={range} />
          </div>
        </Card>
        <Answers t={t} />
      </Row>

      <Row className="xl:grid-cols-2">
        <Card title="Top pages" icon={<FileText />}>
          <TopList entries={s.top.pages} empty="No page views in this period." />
        </Card>
        <Card follow title="Came from" icon={<Link2 />}>
          <TopList
            entries={s.top.referrers}
            empty="No links from other sites in this period: visitors typed the address or used a bookmark or app."
          />
        </Card>
      </Row>

      <Row className="xl:grid-cols-2">
        <Card title="Countries" icon={<Globe2 />}>
          <TopList
            entries={s.top.countries}
            empty={
              geo
                ? "No visitors in this period."
                : "Countries appear once the free country database has been downloaded (the server needs internet access)."
            }
            render={regionName}
          />
        </Card>
        <Card follow wash={notFound ? "warm" : undefined} title="Pages not found (404)" icon={<FileQuestion />}>
          <TopList entries={s.top.not_found} empty="No missing pages were asked for." />
        </Card>
      </Row>

      <p className="mt-6 text-xs text-ink-faint">
        Stats since{" "}
        {new Date(s.since + "T12:00:00").toLocaleDateString(undefined, {
          day: "numeric",
          month: "long",
          year: "numeric",
        })}
        {s.collected_at &&
          `, log read at ${new Date(s.collected_at).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}`}
        {geo && (
          <>
            .{" "}
            <a
              href="https://db-ip.com"
              target="_blank"
              rel="noopener noreferrer"
              className="underline decoration-line-strong underline-offset-2 hover:text-ink"
            >
              IP Geolocation by DB-IP
            </a>
          </>
        )}
      </p>
    </>
  );
}
