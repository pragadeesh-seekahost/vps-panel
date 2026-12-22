import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ArchiveRestore, File, Folder, HardDrive, TrendingUp } from "lucide-react";
import { api, errorMessage, Job, Site, UsageDay, UsageDetail, UsageItem, UsageSummary } from "../../api";
import { YAxis, niceBytes, ticks, useBoxSize } from "../../components/chart";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, Row, TableScroll, Td, Th } from "../../components/ui";
import { formatBytes, timeAgo } from "../../format";
import { useCanEdit } from "../../session";

const nf = new Intl.NumberFormat();

const parts = [
  { key: "files", label: "Files", color: "rgb(var(--brand))" },
  { key: "databases", label: "Databases", color: "rgb(var(--violet))" },
  { key: "backups_here", label: "Backups on this server", color: "rgb(var(--ink-faint))" },
] as const;

type PartKey = (typeof parts)[number]["key"];

function dayLabel(day: string, long = false): string {
  const [y, m, d] = day.split("-").map(Number);
  return new Date(y!, m! - 1, d).toLocaleDateString(
    undefined,
    long ? { weekday: "short", day: "numeric", month: "short", year: "numeric" } : { day: "numeric", month: "short" },
  );
}

const axisBytes = (n: number) => formatBytes(n).replace(".0 ", " ");

function History({ days }: { days: UsageDay[] }) {
  const [box, { w }] = useBoxSize<HTMLDivElement>();
  const [hover, setHover] = useState<number | null>(null);
  const h = 220;
  const top = 12;
  const bottom = 26;
  const totals = days.map((d) => d.files + d.databases + d.backups_here);
  const yMax = niceBytes(Math.max(0, ...totals));
  const yTicks = ticks(yMax, 2);
  const left = Math.max(...yTicks.map((t) => axisBytes(t).length)) * 7 + 14;
  const plotH = h - top - bottom;
  const step = (w - left - 8) / Math.max(1, days.length - 1);
  const x = (i: number) => left + i * step;
  const y = (v: number) => top + plotH - (v / yMax) * plotH;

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
      <svg
        width={w}
        height={h}
        viewBox={`0 0 ${w} ${h}`}
        role="img"
        aria-label={`Space on this server over ${days.length} days, now ${formatBytes(totals[totals.length - 1] ?? 0)}`}
        className="block"
      >
        <YAxis values={yTicks} y={y} left={left} right={w} label={axisBytes} />
        {bands.map((b) => (
          <path key={b.key} d={b.path} fill={b.color} opacity={0.85} />
        ))}
        {days.map((d, i) => {
          const last = days.length - 1;
          const show = i === last || (i % every === 0 && last - i >= every / 2);
          return show ? (
            <text
              key={d.day}
              x={x(i)}
              y={h - 8}
              textAnchor={i === 0 ? "start" : i === last ? "end" : "middle"}
              fontSize="12"
              fill="rgb(var(--ink-faint))"
            >
              {dayLabel(d.day)}
            </text>
          ) : null;
        })}
        {hover !== null && (
          <line x1={x(hover)} x2={x(hover)} y1={top} y2={top + plotH} stroke="rgb(var(--ink))" strokeOpacity={0.35} />
        )}
      </svg>
      {hd && hover !== null && (
        <div
          className="pointer-events-none absolute top-2 z-10 -translate-x-1/2 whitespace-nowrap rounded-xl border-card border-edge bg-surface px-3 py-2 text-xs"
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

function PathList({ items, empty }: { items: UsageItem[]; empty: string }) {
  if (items.length === 0) return <p className="text-sm text-ink-muted">{empty}</p>;
  return (
    <ul className="-my-3 divide-y divide-line">
      {items.map((e) => (
        <li key={e.path} className="flex items-center justify-between gap-4 py-3 text-sm">
          <span className="min-w-0 truncate font-mono text-[13px]" title={e.path}>
            {e.path}
          </span>
          <span className="shrink-0 tabular-nums text-ink-muted">{formatBytes(e.bytes)}</span>
        </li>
      ))}
    </ul>
  );
}

/** What the space on this server is made of: the files, each database, and the backups kept here. */
function Breakdown({ d, sum }: { d: UsageDetail; sum: UsageSummary }) {
  const rows = [
    { label: "Files", bytes: sum.files, cls: "bg-brand", mono: false },
    ...d.databases.map((db) => ({ label: db.name, bytes: db.bytes, cls: "bg-violet", mono: true })),
    { label: "Backups on this server", bytes: sum.backups_here, cls: "bg-ink-faint", mono: false },
  ];
  const total = rows.reduce((a, r) => a + r.bytes, 0);
  return (
    <>
      <div className="mt-5 flex h-2.5 gap-0.5 overflow-hidden rounded-full bg-track" aria-hidden>
        {total > 0 &&
          rows
            .filter((r) => r.bytes > 0)
            .map((r) => (
              <div key={r.label} className={r.cls} style={{ width: `${Math.max(0.5, (r.bytes / total) * 100)}%` }} />
            ))}
      </div>
      <dl className="mt-3 divide-y divide-line">
        {rows.map((r) => (
          <div key={r.label} className="flex items-center gap-2.5 py-3 text-sm">
            <span className={`h-2.5 w-2.5 shrink-0 rounded-full ${r.cls}`} aria-hidden />
            <dt className={`min-w-0 truncate text-ink-muted ${r.mono ? "font-mono text-[13px]" : ""}`}>{r.label}</dt>
            <dd className="ml-auto tabular-nums">{formatBytes(r.bytes)}</dd>
          </div>
        ))}
      </dl>
    </>
  );
}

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
  const measureButton = canEdit && (
    <Button size="sm" variant="secondary" disabled={measure.isPending || !!active} onClick={() => measure.mutate()}>
      {active ? "Measuring…" : "Measure now"}
    </Button>
  );
  const progress = (active || measure.isError) && (
    <div className="mb-5 space-y-3">
      {measure.isError && <Alert>{errorMessage(measure.error)}</Alert>}
      {active && <JobProgress key={active.id} jobId={active.id} onFinished={done} compact />}
    </div>
  );

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!r) return <p className="text-sm text-ink-muted">Loading…</p>;
  if (!d || !sum) {
    return (
      <Row>
        <Card title="Disk usage" icon={<HardDrive />} actions={measureButton}>
          {progress}
          {!active && (
            <p className="text-sm text-ink-muted">
              Not measured yet. The first measure runs a few minutes after the panel starts
              {canEdit ? ", or choose Measure now" : ""}.
            </p>
          )}
        </Card>
      </Row>
    );
  }

  return (
    <>
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-5" title="Disk usage" icon={<HardDrive />} actions={measureButton}>
          {progress}
          <div className="text-sm text-ink-muted">On this server</div>
          <div className="mt-1 text-2xl font-medium tabular-nums">{formatBytes(sum.total)}</div>
          <div className="mt-1 text-sm text-ink-muted">
            {nf.format(d.file_count)} files and{" "}
            {d.databases.length === 1 ? "1 database" : `${d.databases.length} databases`}
          </div>
          <Breakdown d={d} sum={sum} />
          {(d.problems?.length ?? 0) > 0 && (
            <div className="mt-3">
              <Alert tone="warning">
                Some parts could not be measured this time:
                <ul className="mt-1 list-disc pl-5">
                  {d.problems!.map((p) => (
                    <li key={p}>{p}</li>
                  ))}
                </ul>
              </Alert>
            </div>
          )}
          <p className="mt-3 text-sm text-ink-faint">
            Measured {timeAgo(d.measured_at)}
            {d.skipped > 0 &&
              `. ${nf.format(d.skipped)} ${d.skipped === 1 ? "item" : "items"} the website's own user cannot read ${d.skipped === 1 ? "is" : "are"} not counted`}
            {d.truncated && ". Only the first 5 million files were counted"}.
          </p>
        </Card>
        <Card className="xl:col-span-7" follow title="Over the last year" icon={<TrendingUp />}>
          {r.history.length < 2 ? (
            <p className="text-sm text-ink-muted">
              The chart appears once the site has been measured on two different days.
            </p>
          ) : (
            <History days={r.history} />
          )}
        </Card>
      </Row>

      <Row className="xl:grid-cols-2">
        <Card title="Largest folders" icon={<Folder />}>
          <PathList items={d.folders} empty="No folders with files yet." />
        </Card>
        <Card follow title="Largest files" icon={<File />}>
          <PathList items={d.largest} empty="No files yet." />
        </Card>
      </Row>

      <Row>
        <Card wash="brand" title="Backups" icon={<ArchiveRestore />}>
          {d.backups.length === 0 ? (
            <p className="text-sm text-ink-muted">No backups of this website yet.</p>
          ) : (
            <>
              <TableScroll label="Backups">
                <table className="w-full">
                  <thead className="border-b border-line">
                    <tr>
                      <Th>Destination</Th>
                      <Th>Kind</Th>
                      <Th>Snapshots</Th>
                      <Th right>Space they add</Th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-line">
                    {d.backups.map((b) => (
                      <tr key={b.destination_id}>
                        <Td className="font-medium">{b.name}</Td>
                        <Td>
                          <Badge>{b.kind === "local" ? "This server" : b.kind.toUpperCase()}</Badge>
                        </Td>
                        <Td className="tabular-nums text-ink-muted">{b.snapshots}</Td>
                        <Td right className="tabular-nums">
                          {formatBytes(b.bytes)}
                        </Td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </TableScroll>
              <p className="mt-3 text-sm text-ink-muted">
                Backups only store what changed, so this is the space this website&apos;s snapshots added. Only those
                kept on this server use its disk.
              </p>
            </>
          )}
        </Card>
      </Row>
    </>
  );
}
