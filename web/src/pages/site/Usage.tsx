import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useLayoutEffect, useRef, useState } from "react";
import { HardDrive, RefreshCw } from "lucide-react";
import { api, errorMessage, Job, Site, UsageDay, UsageItem } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Button, Card, EmptyState, Tile } from "../../components/ui";
import { formatBytes, timeAgo } from "../../format";
import { useCanEdit } from "../../session";

const nf = new Intl.NumberFormat();

/** The parts of a site's space, in the order they stack. */
const parts = [
  { key: "files", label: "Files", color: "rgb(var(--accent))" },
  { key: "databases", label: "Databases", color: "rgb(60 110 156)" },
  { key: "backups_here", label: "Backups on this server", color: "rgb(var(--ink-faint))" },
] as const;

type PartKey = (typeof parts)[number]["key"];

function dayLabel(day: string, long = false): string {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(y!, m! - 1, d!).toLocaleDateString(undefined, long ? { weekday: "short", day: "numeric", month: "short", year: "numeric" } : { day: "numeric", month: "short" });
}

/** An axis label: "512 MB", not "512.0 MB". */
const axisBytes = (n: number) => formatBytes(n).replace(".0 ", " ");

function niceMax(v: number): number {
  if (v <= 0) return 1024 * 1024;
  const exp = Math.pow(1024, Math.floor(Math.log(v) / Math.log(1024)));
  const n = v / exp;
  const steps = [1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024];
  return (steps.find((s) => s >= n) ?? 1024) * exp;
}

/** One bar split into the parts, with a legend. */
function Split({ values }: { values: Record<PartKey, number> }) {
  const sum = parts.reduce((a, p) => a + values[p.key], 0);
  return (
    <div>
      <div className="flex h-3 gap-0.5 overflow-hidden rounded-pill bg-surface-sunken" aria-hidden>
        {sum > 0 &&
          parts
            .filter((p) => values[p.key] > 0)
            .map((p) => <div key={p.key} style={{ width: `${Math.max(0.5, (values[p.key] / sum) * 100)}%`, background: p.color }} />)}
      </div>
      <dl className="mt-3 grid grid-cols-1 gap-x-6 gap-y-1.5 text-sm sm:grid-cols-3">
        {parts.map((p) => (
          <div key={p.key} className="flex items-center gap-2">
            <span className="h-2.5 w-2.5 shrink-0 rounded-full" style={{ background: p.color }} aria-hidden />
            <dt className="text-ink-muted">{p.label}</dt>
            <dd className="ml-auto tabular-nums text-ink">{formatBytes(values[p.key])}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

/** The space on this server over the last year, stacked by part. */
function History({ days }: { days: UsageDay[] }) {
  const box = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(720);
  const [hover, setHover] = useState<number | null>(null);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(([e]) => {
      const width = Math.round(e!.contentRect.width);
      if (width > 0) setW(width);
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  const h = 220;
  const top = 12;
  const bottom = 26;
  const totals = days.map((d) => d.files + d.databases + d.backups_here);
  const yMax = niceMax(Math.max(0, ...totals));
  const ticks = [0, 0.5, 1].map((f) => f * yMax);
  const left = Math.max(...ticks.map((t) => axisBytes(t).length)) * 7 + 14;
  const plotH = h - top - bottom;
  const step = (w - left - 8) / Math.max(1, days.length - 1);
  const x = (i: number) => left + i * step;
  const y = (v: number) => top + plotH - (v / yMax) * plotH;

  // Each part's band: the running sum below it to the running sum with it.
  const bands = parts.map((p, pi) => {
    const lower = days.map((d) => parts.slice(0, pi).reduce((a, q) => a + d[q.key], 0));
    const upper = days.map((d, i) => lower[i]! + d[p.key]);
    const path =
      upper.map((v, i) => `${i === 0 ? "M" : "L"}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join("") +
      lower
        .map((v, i) => [i, v] as const)
        .reverse()
        .map(([i, v]) => `L${x(i).toFixed(1)},${y(v).toFixed(1)}`)
        .join("") +
      "Z";
    return { ...p, path };
  });
  const every = Math.max(1, Math.ceil(70 / Math.max(step, 1)));
  const hd = hover !== null ? days[hover] : undefined;

  const pick = (clientX: number) => {
    const rect = box.current?.getBoundingClientRect();
    if (!rect) return;
    const i = Math.round((clientX - rect.left - left) / Math.max(step, 1));
    setHover(Math.min(days.length - 1, Math.max(0, i)));
  };

  return (
    <div
      ref={box}
      className="relative w-full outline-none"
      onMouseMove={(e) => pick(e.clientX)}
      onMouseLeave={() => setHover(null)}
      tabIndex={0}
      onFocus={() => setHover(days.length - 1)}
      onBlur={() => setHover(null)}
      onKeyDown={(e) => {
        if (e.key === "ArrowLeft") setHover((v) => Math.max(0, (v ?? days.length) - 1));
        if (e.key === "ArrowRight") setHover((v) => Math.min(days.length - 1, (v ?? -1) + 1));
      }}
    >
      <svg width={w} height={h} viewBox={`0 0 ${w} ${h}`} role="img" aria-label={`Space on this server over ${days.length} days, now ${formatBytes(totals[totals.length - 1] ?? 0)}`} className="block">
        {ticks.map((t) => (
          <g key={t}>
            <line x1={left} x2={w} y1={y(t)} y2={y(t)} stroke="rgb(var(--line))" strokeDasharray={t === 0 ? undefined : "2 4"} />
            <text x={left - 8} y={y(t) + 4} textAnchor="end" fontSize="12" fill="rgb(var(--ink-faint))">
              {axisBytes(t)}
            </text>
          </g>
        ))}
        {bands.map((b) => (
          <path key={b.key} d={b.path} fill={b.color} opacity={0.85} />
        ))}
        {days.map((d, i) => {
          const last = days.length - 1;
          const show = i === last || (i % every === 0 && last - i >= every / 2);
          return show ? (
            <text key={d.day} x={x(i)} y={h - 8} textAnchor={i === 0 ? "start" : i === last ? "end" : "middle"} fontSize="12" fill="rgb(var(--ink-faint))">
              {dayLabel(d.day)}
            </text>
          ) : null;
        })}
        {hover !== null && <line x1={x(hover)} x2={x(hover)} y1={top} y2={top + plotH} stroke="rgb(var(--ink))" strokeOpacity={0.35} />}
      </svg>
      {hd && hover !== null && (
        <div
          className="pointer-events-none absolute top-2 z-10 -translate-x-1/2 whitespace-nowrap rounded-tile border border-line bg-white px-3 py-2 text-xs shadow-card"
          style={{ left: Math.min(Math.max(x(hover), 100), w - 100) }}
        >
          <div className="font-medium text-ink">{dayLabel(hd.day, true)}</div>
          <div className="mt-1 grid grid-cols-[auto_auto] gap-x-3 tabular-nums text-ink-muted">
            {parts.map((p) => (
              <span key={p.key} className="contents">
                <span>{p.label}</span>
                <span className="text-right text-ink">{formatBytes(hd[p.key])}</span>
              </span>
            ))}
            <span className="font-medium text-ink">On this server</span>
            <span className="text-right font-medium text-ink">{formatBytes(totals[hover]!)}</span>
          </div>
        </div>
      )}
    </div>
  );
}

/** A list of paths with their sizes and a bar for their share of the first. */
function PathList({ title, items, empty }: { title: string; items: UsageItem[]; empty: string }) {
  const first = items[0]?.bytes || 1;
  return (
    <Tile className="min-w-0">
      <h3 className="text-sm font-semibold text-ink">{title}</h3>
      {items.length === 0 ? (
        <p className="mt-3 text-sm text-ink-muted">{empty}</p>
      ) : (
        <ol className="mt-3 space-y-1.5">
          {items.map((e) => (
            <li key={e.path} className="relative flex items-center justify-between gap-3 overflow-hidden rounded-control px-2 py-1 text-sm">
              <span className="absolute inset-y-0 left-0 rounded-control bg-accent/[0.12]" style={{ width: `${(e.bytes / first) * 100}%` }} aria-hidden />
              <span className="relative min-w-0 break-all font-mono text-[13px] text-ink">
                {e.path}
              </span>
              <span className="relative shrink-0 tabular-nums text-ink-muted">{formatBytes(e.bytes)}</span>
            </li>
          ))}
        </ol>
      )}
    </Tile>
  );
}

/** Disk usage: the space the site takes, what takes it, and how it grew. */
export default function Usage({ site }: { site: Site }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const q = useQuery({ queryKey: ["site-usage", site.id], queryFn: () => api.siteUsage(site.id) });
  const running = useQuery({
    queryKey: ["jobs", "usage", site.slug],
    queryFn: () => api.jobs(100),
    select: (d) => d.jobs.find((j) => j.target === `usage:${site.slug}` && j.state === "running"),
  });
  const [job, setJob] = useState<Job>();
  const measure = useMutation({ mutationFn: () => api.siteUsageMeasure(site.id), onSuccess: (r) => setJob(r.job) });
  const active = job ?? running.data;
  const done = () => {
    setJob(undefined);
    void qc.invalidateQueries({ queryKey: ["site-usage", site.id] });
    void qc.invalidateQueries({ queryKey: ["jobs", "usage", site.slug] });
    void qc.invalidateQueries({ queryKey: ["sites"] });
  };
  const r = q.data;
  const d = r?.detail;
  const sum = r?.summary;

  return (
    <div className="space-y-6">
      <Card
        title="Disk usage"
        info="The space this website takes: its files (in its home folder, as stored on disk), its databases and its backups. Measured every 6 hours. Backups kept on other destinations (S3, SFTP) do not use this server's disk; they are shown apart."
        actions={
          canEdit && (
            <Button variant="secondary" disabled={measure.isPending || !!active} onClick={() => measure.mutate()}>
              <RefreshCw size={16} aria-hidden /> {active ? "Measuring…" : "Measure now"}
            </Button>
          )
        }
      >
        {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
        {measure.isError && <Alert>{errorMessage(measure.error)}</Alert>}
        {active && (
          <div className="mb-5">
            <JobProgress key={active.id} jobId={active.id} onFinished={done} compact />
          </div>
        )}
        {!r && !q.isError && <p className="text-sm text-ink-muted">Loading…</p>}
        {r && !d && !active && (
          <EmptyState icon={<HardDrive size={22} aria-hidden />} title="Not measured yet">
            The first measure runs a few minutes after the panel starts{canEdit ? ", or click “Measure now”" : ""}.
          </EmptyState>
        )}
        {d && sum && (
          <div className="space-y-5">
            <div className="flex flex-wrap items-end justify-between gap-x-8 gap-y-2">
              <div>
                <div className="text-xs font-medium text-ink-muted">On this server</div>
                <div className="mt-1 text-4xl font-light tabular-nums text-ink">{formatBytes(sum.total)}</div>
              </div>
              <div className="text-sm text-ink-muted">
                {nf.format(d.file_count)} files · {d.databases.length === 1 ? "1 database" : `${d.databases.length} databases`}
                {sum.backups_elsewhere > 0 && <> · {formatBytes(sum.backups_elsewhere)} of backups elsewhere</>}
              </div>
            </div>
            <Split values={{ files: sum.files, databases: sum.databases, backups_here: sum.backups_here }} />
            {(d.problems?.length ?? 0) > 0 && (
              <Alert tone="warning">
                Some parts could not be measured this time:
                <ul className="mt-1 list-disc pl-5">
                  {d.problems!.map((p) => (
                    <li key={p}>{p}</li>
                  ))}
                </ul>
              </Alert>
            )}
            {d.skipped > 0 && (
              <p className="text-xs text-ink-muted">
                {nf.format(d.skipped)} {d.skipped === 1 ? "item" : "items"} could not be read by the website's own user and {d.skipped === 1 ? "is" : "are"} not counted.
              </p>
            )}
            {d.truncated && <p className="text-xs text-ink-muted">The site has more than 5 million files: only the first 5 million were counted.</p>}
            <p className="text-xs text-ink-muted">
              Measured {timeAgo(d.measured_at)}. A file with several names (a hard link) is counted once.
            </p>
          </div>
        )}
      </Card>

      {d && r && (
        <>
          <Card title="Over the last year" info="The space on this server at the last measure of each day: files, databases and the backups kept here.">
            {r.history.length < 2 ? (
              <p className="text-sm text-ink-muted">The chart appears once the site has been measured on two different days.</p>
            ) : (
              <History days={r.history} />
            )}
          </Card>

          <div className="grid gap-6 lg:grid-cols-2">
            <PathList title="Largest folders" items={d.folders} empty="No folders with files yet." />
            <PathList title="Largest files" items={d.largest} empty="No files yet." />
          </div>

          {(d.databases.length > 0 || d.backups.length > 0) && (
            <div className="grid gap-6 lg:grid-cols-2">
              <Tile className="min-w-0">
                <h3 className="text-sm font-semibold text-ink">Databases</h3>
                {d.databases.length === 0 ? (
                  <p className="mt-3 text-sm text-ink-muted">This website has no databases.</p>
                ) : (
                  <ul className="mt-3 space-y-1.5 text-sm">
                    {d.databases.map((db) => (
                      <li key={db.engine + db.name} className="flex items-center justify-between gap-3 px-2">
                        <span className="min-w-0 truncate font-mono text-[13px] text-ink">{db.name}</span>
                        <span className="shrink-0 text-xs text-ink-muted">{db.engine === "postgres" ? "PostgreSQL" : "MariaDB"}</span>
                        <span className="ml-auto shrink-0 tabular-nums text-ink-muted">{formatBytes(db.bytes)}</span>
                      </li>
                    ))}
                  </ul>
                )}
              </Tile>
              <Tile className="min-w-0">
                <h3 className="text-sm font-semibold text-ink">Backups</h3>
                {d.backups.length === 0 ? (
                  <p className="mt-3 text-sm text-ink-muted">No backups of this website yet.</p>
                ) : (
                  <ul className="mt-3 space-y-1.5 text-sm">
                    {d.backups.map((b) => (
                      <li key={b.destination_id} className="flex items-center justify-between gap-3 px-2">
                        <span className="min-w-0 truncate text-ink">{b.name}</span>
                        <span className="shrink-0 text-xs text-ink-muted">
                          {b.kind === "local" ? "" : `${b.kind.toUpperCase()} · `}
                          {b.snapshots} {b.snapshots === 1 ? "snapshot" : "snapshots"}
                        </span>
                        <span className="ml-auto shrink-0 tabular-nums text-ink-muted">{formatBytes(b.bytes)}</span>
                      </li>
                    ))}
                  </ul>
                )}
                <p className="mt-3 text-xs text-ink-muted">Backups only store what changed, so this is the space each website's snapshots added.</p>
              </Tile>
            </div>
          )}
        </>
      )}
    </div>
  );
}
