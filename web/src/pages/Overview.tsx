import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { ArchiveRestore, Cpu, Globe, History, Plus, ShieldCheck } from "lucide-react";
import { api, CheckStatus, errorMessage, Me } from "../api";
import LineChart from "../components/LineChart";
import { Dial } from "../components/chart";
import {
  Alert,
  Badge,
  Button,
  Card,
  Insight,
  Kpi,
  Meter,
  PageHeader,
  Row,
  TableScroll,
  Td,
  Th,
  rowClass,
} from "../components/ui";
import { describeAudit, formatBytes, formatPct, formatUptime, timeAgo, timeUntil } from "../format";
import { navigate } from "../router";
import { NeedsAttention } from "./overview/NeedsAttention";
import { ServiceList } from "./overview/Services";
import { SupportCard } from "./overview/Cards";
import { siteKindLabel, siteStatus } from "./site/common";

const nf = new Intl.NumberFormat();

type Range = "1h" | "24h" | "7d";

export default function Overview({ me }: { me: Me }) {
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo, refetchInterval: 10_000 });
  const d = info.data;
  const memUsed = d ? d.mem_total_bytes - d.mem_available_bytes : 0;
  const memPct = d && d.mem_total_bytes > 0 ? (memUsed / d.mem_total_bytes) * 100 : 0;
  const loadPct = d ? (d.load[0] / Math.max(1, d.cpus)) * 100 : 0;
  const diskUsed = d ? d.disk_total_bytes - d.disk_free_bytes : 0;
  const diskPct = d && d.disk_total_bytes > 0 ? (diskUsed / d.disk_total_bytes) * 100 : 0;

  return (
    <>
      <PageHeader
        title="Overview"
        subtitle={d ? `${d.hostname}, ${d.os}` : undefined}
        actions={
          isAdmin && (
            <Button onClick={() => navigate("/sites/new")}>
              <Plus size={16} aria-hidden /> Add website
            </Button>
          )
        }
      />
      {info.isError && (
        <div className="mb-6">
          <Alert>{errorMessage(info.error)}</Alert>
        </div>
      )}

      <section aria-label="Server summary" className="grid grid-cols-2 gap-6 xl:grid-cols-4">
        <Kpi label="CPU load" value={d ? d.load[0].toFixed(2) : "–"} unit={d ? `of ${d.cpus} cores` : undefined}>
          <div className="mt-4">
            <Meter value={loadPct} label="CPU load" />
          </div>
        </Kpi>
        <Kpi
          label="Memory"
          value={d ? `${Math.round(memPct)}%` : "–"}
          unit={d ? `of ${formatBytes(d.mem_total_bytes)}` : undefined}
        >
          <div className="mt-4">
            <Meter value={memPct} tone={memPct >= 90 ? "red" : memPct >= 75 ? "amber" : "violet"} label="Memory" />
          </div>
        </Kpi>
        <Kpi
          label="Disk"
          value={d ? formatBytes(diskUsed) : "–"}
          unit={d ? `of ${formatBytes(d.disk_total_bytes)}` : undefined}
        >
          <div className="mt-4">
            <Meter value={diskPct} label="Disk" />
          </div>
        </Kpi>
        <Kpi label="Up for" value={d ? formatUptime(d.uptime_seconds) : "–"}>
          <div className="mt-3 truncate text-xs text-ink-muted">{d ? `Panel ${d.panel_version}` : ""}</div>
        </Kpi>
      </section>

      {/* The chart sets the height; the to-do list fits it and scrolls. */}
      <Row className="xl:grid-cols-12">
        <ServerLoad className="xl:col-span-8" />
        <NeedsAttention me={me} className="xl:col-span-4" />
      </Row>

      {/* Protection sets the height; services and activity fit it and scroll. */}
      {isAdmin && (
        <Row className="xl:grid-cols-3">
          <ServiceList me={me} />
          <Protection />
          <RecentActivity />
        </Row>
      )}

      <Row className={isAdmin ? "xl:grid-cols-12" : ""}>
        <Websites className={isAdmin ? "xl:col-span-8" : ""} />
        {isAdmin && <Backups className="xl:col-span-4" />}
      </Row>

      {isAdmin && (
        <Row>
          <SupportCard />
        </Row>
      )}
    </>
  );
}

const ranges: { id: Range; label: string }[] = [
  { id: "1h", label: "1 hour" },
  { id: "24h", label: "24 hours" },
  { id: "7d", label: "7 days" },
];

function ServerLoad({ className }: { className: string }) {
  const [range, setRange] = useState<Range>("24h");
  const q = useQuery({
    queryKey: ["overview-load", range],
    queryFn: () => api.metrics(range, ["cpu.used_pct", "mem.used_pct"]),
    refetchInterval: 30_000,
  });
  const cpu = q.data?.series["cpu.used_pct"] ?? [];
  const peak = cpu.reduce<(typeof cpu)[number] | undefined>((best, p) => (!best || p.v > best.v ? p : best), undefined);
  const peakAt = peak
    ? new Date(peak.t * 1000).toLocaleString(undefined, {
        ...(range === "7d" ? { weekday: "short" } : {}),
        hour: "2-digit",
        minute: "2-digit",
      })
    : "";
  return (
    <Card
      title="Server load"
      icon={<Cpu />}
      className={className}
      actions={
        <div className="flex rounded-full bg-track p-0.5 text-xs font-medium" role="radiogroup" aria-label="Period">
          {ranges.map((r) => (
            <button
              key={r.id}
              type="button"
              role="radio"
              aria-checked={range === r.id}
              onClick={() => setRange(r.id)}
              className={`whitespace-nowrap rounded-full px-3 py-1 ${range === r.id ? "bg-raised text-brand-strong shadow-card ring-1 ring-line" : "text-ink-muted hover:text-ink"}`}
            >
              {r.label}
            </button>
          ))}
        </div>
      }
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && (
        <LineChart
          label="Server load"
          series={[
            { key: "cpu", label: "CPU used", color: "rgb(var(--brand))", points: cpu },
            {
              key: "mem",
              label: "Memory used",
              color: "rgb(var(--violet))",
              points: q.data.series["mem.used_pct"] ?? [],
            },
          ]}
          from={q.data.from}
          to={q.data.to}
          step={q.data.step}
          percent
          format={formatPct}
        />
      )}
      <div className="mt-5">
        <Insight
          action={
            <Button size="sm" variant="secondary" onClick={() => navigate("/monitoring")}>
              Monitoring
            </Button>
          }
        >
          {peak ? `CPU peaked at ${Math.round(peak.v)}% at ${peakAt}.` : "The first readings appear within a minute."}
        </Insight>
      </div>
    </Card>
  );
}

function Protection() {
  const sec = useQuery({ queryKey: ["security"], queryFn: api.security, staleTime: 5 * 60_000 });
  const s = sec.data;
  const dot: Record<CheckStatus, string> = { pass: "bg-green", warn: "bg-amber", fail: "bg-red", na: "bg-ink-faint" };
  const top = s ? [...s.checks].sort((a, b) => b.weight - a.weight).slice(0, 4) : [];
  const next = s?.checks
    .filter((c) => c.status === "fail" || c.status === "warn")
    .sort((a, b) => b.weight - a.weight)[0];
  return (
    <Card
      title="Protection"
      icon={<ShieldCheck />}
      actions={
        <Button variant="ghost" size="sm" onClick={() => navigate("/security")}>
          Security
        </Button>
      }
    >
      {sec.isError && <Alert>{errorMessage(sec.error)}</Alert>}
      {s && (
        <>
          <Dial value={s.score} label="Security score" />
          <div className="mt-5 grid grid-cols-2 gap-4">
            {top.map((c) => (
              <div key={c.id} className="flex gap-2">
                <span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${dot[c.status]}`} />
                <div className="min-w-0">
                  <div className="truncate text-sm font-medium" title={c.title}>
                    {c.title}
                  </div>
                  <div className="truncate text-xs text-ink-muted" title={c.detail}>
                    {c.detail}
                  </div>
                </div>
              </div>
            ))}
          </div>
          <div className="mt-5">
            <Insight>{next ? `Next: ${next.title}.` : "Every security check passes."}</Insight>
          </div>
        </>
      )}
    </Card>
  );
}

const activityTone = (action: string) => {
  const area = action.split(".")[0];
  if (area === "backup" || area === "backups") return "green" as const;
  if (area === "site" || area === "sites") return "brand" as const;
  if (area === "security" || area === "firewall" || area === "fail2ban" || area === "malware") return "violet" as const;
  if (area === "update" || area === "updates") return "pink" as const;
  if (area === "user" || area === "users" || area === "auth") return "amber" as const;
  return "grey" as const;
};

const activityTag = (action: string) => {
  const area = action.split(".")[0] ?? "";
  const names: Record<string, string> = {
    auth: "Sign-in",
    backup: "Backup",
    backups: "Backup",
    site: "Website",
    sites: "Website",
    security: "Security",
    firewall: "Firewall",
    fail2ban: "Security",
    malware: "Malware",
    update: "Update",
    updates: "Update",
    user: "Users",
    users: "Users",
    service: "Service",
    panel: "Panel",
  };
  return names[area] ?? area.charAt(0).toUpperCase() + area.slice(1);
};

function RecentActivity() {
  const q = useQuery({ queryKey: ["audit-recent"], queryFn: () => api.audit(), refetchInterval: 60_000 });
  const entries = q.data?.entries.slice(0, 12) ?? [];
  return (
    <Card
      title="Recent activity"
      icon={<History />}
      follow
      actions={
        <Button variant="ghost" size="sm" onClick={() => navigate("/activity")}>
          All activity
        </Button>
      }
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && entries.length === 0 && <p className="text-sm text-ink-muted">Nothing has happened yet.</p>}
      <ul className="space-y-4">
        {entries.map((e) => (
          <li key={e.id}>
            <div className="flex items-center justify-between gap-2">
              <Badge tone={e.result === "failed" ? "red" : activityTone(e.action)}>{activityTag(e.action)}</Badge>
              <span className="text-2xs text-ink-faint">{timeAgo(e.time)}</span>
            </div>
            <div className="mt-2 text-sm font-medium [overflow-wrap:anywhere]">{describeAudit(e)}</div>
          </li>
        ))}
      </ul>
    </Card>
  );
}

function Websites({ className }: { className: string }) {
  const q = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const sites = [...(q.data?.sites ?? [])]
    .sort((a, b) => (q.data?.usage[b.id]?.total ?? 0) - (q.data?.usage[a.id]?.total ?? 0))
    .slice(0, 6);
  const visitors = q.data?.visitors ?? {};
  const allVisitors = Object.values(visitors).reduce((a, n) => a + n, 0);
  return (
    <Card
      title="Websites"
      icon={<Globe />}
      className={className}
      actions={
        <span className="flex items-center gap-3">
          {q.data && q.data.sites.length > 0 && (
            <span className="whitespace-nowrap text-sm tabular-nums text-ink-muted">
              {nf.format(allVisitors)} visitor{allVisitors === 1 ? "" : "s"} today
            </span>
          )}
          <Button variant="ghost" size="sm" onClick={() => navigate("/sites")}>
            All websites
          </Button>
        </span>
      }
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && sites.length === 0 && <p className="text-sm text-ink-muted">No websites yet.</p>}
      {sites.length > 0 && (
        <TableScroll label="Websites">
          <table className="w-full">
            <thead className="border-b border-line">
              <tr>
                <Th>Website</Th>
                <Th className="hidden sm:table-cell">Type</Th>
                <Th>Status</Th>
                <Th right>Visitors</Th>
                <Th right>Disk</Th>
              </tr>
            </thead>
            <tbody>
              {sites.map((s) => {
                const st = siteStatus(s);
                return (
                  <tr key={s.id} className={rowClass}>
                    <Td className="font-medium">
                      <a
                        href={`/sites/${s.id}`}
                        onClick={(e) => {
                          e.preventDefault();
                          navigate(`/sites/${s.id}`);
                        }}
                        className="hover:text-brand-strong hover:underline [overflow-wrap:anywhere]"
                      >
                        {s.display_domain}
                      </a>
                    </Td>
                    <Td className="hidden whitespace-nowrap text-ink-muted sm:table-cell">{siteKindLabel(s)}</Td>
                    <Td>
                      <Badge tone={st.tone} dot>
                        {st.label}
                      </Badge>
                    </Td>
                    <Td right className="whitespace-nowrap tabular-nums">
                      {nf.format(visitors[s.id] ?? 0)}
                    </Td>
                    <Td right className="whitespace-nowrap tabular-nums">
                      {q.data?.usage[s.id] ? formatBytes(q.data.usage[s.id]!.total) : "–"}
                    </Td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </TableScroll>
      )}
    </Card>
  );
}

function Backups({ className }: { className: string }) {
  const q = useQuery({ queryKey: ["backups"], queryFn: api.backups, staleTime: 60_000 });
  const plans = q.data?.plans.filter((p) => p.enabled && p.next_run) ?? [];
  const next = plans.sort((a, b) => a.next_run!.localeCompare(b.next_run!))[0];
  const runs = q.data?.runs.filter((r) => r.origin !== "pre_restore").slice(0, 8) ?? [];
  const last = runs[0];
  const badge = !q.data ? null : !next ? (
    <Badge tone="amber">No plan</Badge>
  ) : last && (last.state === "failed" || last.state === "partial") ? (
    <Badge tone="red">Last one failed</Badge>
  ) : (
    <Badge tone="green">On schedule</Badge>
  );
  return (
    <Card title="Backups" icon={<ArchiveRestore />} follow className={className} actions={badge}>
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && (
        <>
          <button
            type="button"
            onClick={() => navigate("/backups")}
            className="block w-full rounded-xl bg-surface-muted p-4 text-left ring-1 ring-inset ring-line hover:ring-line-strong"
          >
            <div className="text-xs text-ink-muted">Next backup</div>
            <div className="mt-1 text-md font-medium">{next ? timeUntil(next.next_run!) : "None planned"}</div>
            <div className="text-xs text-ink-muted">
              {next ? `To ${next.destination}, ${next.name}` : "Add a backup plan to keep copies off this server."}
            </div>
          </button>
          <ul className="mt-2 divide-y divide-line">
            {runs.map((r) => (
              <li key={r.id} className="flex items-center justify-between gap-3 py-3 text-sm">
                <span className="min-w-0 truncate">{timeAgo(r.started_at)}</span>
                <span
                  className={`shrink-0 tabular-nums ${r.state === "done" ? "text-ink-muted" : r.state === "running" ? "text-brand-strong" : "text-red"}`}
                >
                  {r.state === "done"
                    ? formatBytes(r.bytes)
                    : r.state === "running"
                      ? "Running"
                      : r.state === "partial"
                        ? "Partly failed"
                        : "Failed"}
                </span>
              </li>
            ))}
          </ul>
        </>
      )}
    </Card>
  );
}
