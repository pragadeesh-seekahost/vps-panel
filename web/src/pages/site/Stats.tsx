import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { BarChart3 } from "lucide-react";
import { api, errorMessage, Site, SiteStats, StatsEntry, StatsPoint, StatsRange } from "../../api";
import { YAxis, niceMax, ticks, useBoxSize } from "../../components/chart";
import { Alert, Card, EmptyState, Segmented, Tile } from "../../components/ui";
import { formatBytes } from "../../format";

type Metric = "visitors" | "page_views" | "requests";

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

/** A bar's label for people: "10:00", "Wed 3 Dec" or "Dec 2026". */
function pointLabel(p: StatsPoint, range: StatsRange, long = false): string {
  if (range === "today") return p.label;
  const [y, m, d] = p.label.split("-").map(Number);
  if (range === "12m")
    return new Date(y!, m! - 1, 1).toLocaleDateString(
      undefined,
      long ? { month: "long", year: "numeric" } : { month: "short" },
    );
  return new Date(y!, m! - 1, d!).toLocaleDateString(
    undefined,
    long ? { weekday: "short", day: "numeric", month: "short" } : { day: "numeric", month: "short" },
  );
}

/** Bars over time for one measure, with a readout on hover or focus. */
function Bars({ points, metric, range }: { points: StatsPoint[]; metric: Metric; range: StatsRange }) {
  const [box, { w }] = useBoxSize<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const h = 240;
  const top = 12;
  const bottom = 26;
  const values = points.map((p) => p[metric]);
  const yMax = niceMax(Math.max(0, ...values), 4);
  const yTicks = ticks(yMax, 2);
  const left = Math.max(...yTicks.map((t) => compact.format(t).length)) * 7.5 + 14;
  const plotH = h - top - bottom;
  const slot = (w - left) / Math.max(1, points.length);
  const barW = Math.max(2, Math.min(36, slot - 2));
  // Label every bar when they fit, else every few.
  const every = Math.max(1, Math.ceil(54 / slot));
  const hp = hover !== null ? points[hover] : undefined;

  return (
    <div ref={box} className="relative w-full" onMouseLeave={() => setHover(null)}>
      <svg
        width={w}
        height={h}
        viewBox={`0 0 ${w} ${h}`}
        role="img"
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
              {/* The hit area is the whole slot, taller than the bar. */}
              <rect
                x={left + i * slot}
                y={top}
                width={slot}
                height={plotH}
                fill={hover === i ? "rgb(var(--accent) / 0.08)" : "transparent"}
                onMouseEnter={() => setHover(i)}
                tabIndex={0}
                onFocus={() => setHover(i)}
                onBlur={() => setHover(null)}
                aria-label={`${pointLabel(p, range, true)}: ${nf.format(v)} ${metricLabel[metric].toLowerCase()}`}
              />
              {bh > 0 && (
                <path
                  d={`M${x},${top + plotH} v${-(bh - r)} q0,${-r} ${r},${-r} h${barW - 2 * r} q${r},0 ${r},${r} v${bh - r} z`}
                  fill="rgb(var(--accent))"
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
          className="pointer-events-none absolute top-2 z-10 -translate-x-1/2 whitespace-nowrap rounded-tile border border-line bg-white px-3 py-2 text-xs shadow-card"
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

function Figure({ label, value, detail }: { label: string; value: string; detail?: string }) {
  return (
    <Tile>
      <div className="text-xs font-medium text-ink-muted">{label}</div>
      <div className="mt-2 text-3xl font-light tabular-nums text-ink">{value}</div>
      {detail && <div className="mt-1 text-xs text-ink-muted">{detail}</div>}
    </Tile>
  );
}

/** A top list: each entry with its count and a bar for its share of the first. */
function TopList({
  title,
  entries,
  empty,
  render,
}: {
  title: string;
  entries: StatsEntry[];
  empty: string;
  render?: (key: string) => string;
}) {
  const first = entries[0]?.count ?? 1;
  return (
    <Tile className="min-w-0">
      <h3 className="text-sm font-semibold text-ink">{title}</h3>
      {entries.length === 0 ? (
        <p className="mt-3 text-sm text-ink-muted">{empty}</p>
      ) : (
        <ol className="mt-3 space-y-1.5">
          {entries.map((e) => (
            <li
              key={e.key}
              className="relative flex items-center justify-between gap-3 overflow-hidden rounded-control px-2 py-1 text-sm"
            >
              <span
                className="absolute inset-y-0 left-0 rounded-control bg-accent/[0.12]"
                style={{ width: `${(e.count / first) * 100}%` }}
                aria-hidden
              />
              <span className="relative min-w-0 truncate text-ink" title={e.key}>
                {render ? render(e.key) : e.key}
              </span>
              <span className="relative shrink-0 tabular-nums text-ink-muted">{nf.format(e.count)}</span>
            </li>
          ))}
        </ol>
      )}
    </Tile>
  );
}

function StatusBar({ t }: { t: SiteStats["totals"] }) {
  const parts = [
    { label: "2xx OK", n: t.s2xx, cls: "bg-good" },
    { label: "3xx Redirect", n: t.s3xx, cls: "bg-ink-faint" },
    { label: "4xx Not found", n: t.s4xx, cls: "bg-warn" },
    { label: "5xx Error", n: t.s5xx, cls: "bg-bad" },
  ];
  const sum = parts.reduce((a, p) => a + p.n, 0);
  return (
    <Tile>
      <h3 className="text-sm font-semibold text-ink">Answers</h3>
      <div className="mt-3 flex h-2.5 gap-0.5 overflow-hidden rounded-pill bg-surface-sunken" aria-hidden>
        {sum > 0 &&
          parts
            .filter((p) => p.n > 0)
            .map((p) => <div key={p.label} className={p.cls} style={{ width: `${(p.n / sum) * 100}%` }} />)}
      </div>
      <dl className="mt-3 grid grid-cols-1 gap-x-6 gap-y-1.5 text-sm sm:grid-cols-2 xl:grid-cols-4">
        {parts.map((p) => (
          <div key={p.label} className="flex items-center gap-2">
            <span className={`h-2.5 w-2.5 shrink-0 rounded-full ${p.cls}`} aria-hidden />
            <dt className="truncate text-ink-muted">{p.label}</dt>
            <dd className="ml-auto tabular-nums text-ink">{nf.format(p.n)}</dd>
          </div>
        ))}
      </dl>
    </Tile>
  );
}

const ranges: { value: StatsRange; label: string }[] = [
  { value: "today", label: "Today" },
  { value: "7d", label: "7 days" },
  { value: "30d", label: "30 days" },
  { value: "12m", label: "12 months" },
];

/** Visitor stats, read from the site's own web server log. */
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

  return (
    <Card
      title="Visitor stats"
      info="Counted from this site's own web server log every few minutes: nothing is added to your pages and no visitor's address is kept. A visitor is counted once a day. Page views are pages people opened (not images, scripts or WordPress admin calls). Search engines and other bots are counted apart. Stats are kept for 12 months."
      actions={<Segmented label="Period" value={range} options={ranges} onChange={setRange} />}
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {!s && !q.isError && <p className="text-sm text-ink-muted">Loading…</p>}
      {s && t && (
        <div className="space-y-5">
          {s.since === "" ? (
            <EmptyState icon={<BarChart3 size={22} aria-hidden />} title="No visits yet">
              Stats appear here a few minutes after the site's first visitors.
            </EmptyState>
          ) : (
            <>
              <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
                <Figure
                  label="Visitors"
                  value={nf.format(t.visitors)}
                  detail={range === "today" ? "Different people today" : "Counted once a day"}
                />
                <Figure
                  label="Page views"
                  value={nf.format(t.page_views)}
                  detail={t.visitors > 0 ? `${(t.page_views / t.visitors).toFixed(1)} per visitor` : undefined}
                />
                <Figure label="Data sent" value={formatBytes(t.bytes)} detail={`${nf.format(t.requests)} requests`} />
                <Figure label="Bots" value={nf.format(t.bots)} detail="Requests from search engines and tools" />
              </div>

              <Tile>
                <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
                  <h3 className="text-sm font-semibold text-ink">{metricLabel[metric]}</h3>
                  <Segmented
                    label="Measure"
                    value={metric}
                    options={(Object.keys(metricLabel) as Metric[]).map((m) => ({ value: m, label: metricLabel[m] }))}
                    onChange={setMetric}
                  />
                </div>
                <Bars points={s.series} metric={metric} range={range} />
              </Tile>

              <StatusBar t={t} />

              <div className="grid gap-3 lg:grid-cols-2">
                <TopList title="Top pages" entries={s.top.pages} empty="No page views in this period." />
                <TopList
                  title="Came from"
                  entries={s.top.referrers}
                  empty="No links from other sites in this period (visitors typed the address or used a bookmark or app)."
                />
                <TopList
                  title="Countries"
                  entries={s.top.countries}
                  empty={
                    s.geo
                      ? "No visitors in this period."
                      : "Countries appear once the free country database has been downloaded (the server needs internet access)."
                  }
                  render={regionName}
                />
                <TopList
                  title="Pages not found (404)"
                  entries={s.top.not_found}
                  empty="No missing pages were asked for."
                />
              </div>

              <p className="text-xs text-ink-muted">
                Stats since{" "}
                {new Date(s.since + "T12:00:00").toLocaleDateString(undefined, {
                  day: "numeric",
                  month: "long",
                  year: "numeric",
                })}
                {s.collected_at && (
                  <>
                    {" "}
                    · Log read at{" "}
                    {new Date(s.collected_at).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}
                  </>
                )}
                {s.geo && (
                  <>
                    {" "}
                    ·{" "}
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
          )}
        </div>
      )}
    </Card>
  );
}
