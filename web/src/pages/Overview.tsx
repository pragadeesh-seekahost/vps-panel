import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import {
  ArchiveRestore,
  Clock3,
  Cpu,
  HardDrive,
  LifeBuoy,
  MemoryStick,
  CheckCircle2,
  ChevronRight,
  ShieldCheck,
} from "lucide-react";
import { api, errorMessage, Me, ServiceStatus } from "../api";
import LiveBars from "../components/LiveBars";
import {
  Alert,
  Badge,
  Button,
  Card,
  Modal,
  Segmented,
  Stat,
  Tile,
} from "../components/ui";
import { formatBytes, formatUptime, timeAgo } from "../format";
import { navigate } from "../router";

function stateTone(s: ServiceStatus) {
  if (s.active_state === "active") return "good" as const;
  if (s.active_state === "failed") return "bad" as const;
  if (s.stopped_by) return "warn" as const;
  return "neutral" as const;
}

/** stateLabel says what a service is doing in plain words. */
function stateLabel(s: ServiceStatus, me: Me) {
  switch (s.active_state) {
    case "active":
      return "Running";
    case "failed":
      return "Failed";
    case "activating":
      return "Starting…";
    case "deactivating":
      return "Stopping…";
  }
  if (s.stopped_by) {
    return `Stopped by ${s.stopped_by === me.user.email ? "you" : s.stopped_by}`;
  }
  return "Stopped";
}

/**
 * stopImpact says what stops working with a service, so a stop is never a
 * surprise. Units are the distribution's names (Ubuntu today).
 */
function stopImpact(unit: string): string {
  const php = /^php(\d+\.\d+)-fpm$/.exec(unit);
  if (php) return `Websites on PHP ${php[1]} stop working and show an error to visitors.`;
  if (unit === "nginx") return "All your websites go offline. Visitors see an error until you start it again.";
  if (unit === "mariadb" || unit === "mysql") return "Every website that uses a database stops working, WordPress included.";
  if (unit === "fail2ban") return "Attackers who keep guessing passwords are no longer blocked.";
  if (unit === "cron") return "Scheduled tasks stop: every website's cron jobs, and WordPress's scheduled posts and updates.";
  if (unit.startsWith("redis")) return "Apps and caches that use Redis may stop working.";
  if (unit.startsWith("clamav")) return "Malware signatures stop updating, so new threats are missed.";
  return "Anything on the server that depends on it stops working.";
}

function ServiceActions({
  s,
  canManage,
}: {
  s: ServiceStatus;
  canManage: boolean;
}) {
  const [stopping, setStopping] = useState(false);
  const qc = useQueryClient();
  const [confirming, setConfirming] = useState<string | null>(null);
  const m = useMutation({
    mutationFn: (action: string) => api.serviceAction(s.unit, action),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["services"] }),
    onSettled: () => setConfirming(null),
  });
  if (!canManage) return null;
  const running = s.active_state === "active";
  const actions = running
    ? ["restart", ...(s.protected ? [] : ["stop"])]
    : ["start"];
  if (stopping) {
    return (
      <>
        <Buttons />
        <StopDialog s={s} onClose={() => setStopping(false)} />
      </>
    );
  }
  if (confirming) {
    return (
      <div className="flex items-center justify-end gap-2">
        <span className="text-xs text-ink-muted">
          {confirming} {s.unit}?
        </span>
        <Button
          size="sm"
          variant={confirming === "stop" ? "danger" : "primary"}
          disabled={m.isPending}
          onClick={() => m.mutate(confirming)}
        >
          {m.isPending ? "Working…" : "Yes"}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          disabled={m.isPending}
          onClick={() => setConfirming(null)}
        >
          Cancel
        </Button>
      </div>
    );
  }
  function Buttons() {
    return (
      <div className="flex flex-col items-end gap-1">
        <div className="flex justify-end gap-1.5">
          {actions.map((a) => (
            <Button
              key={a}
              size="sm"
              variant="secondary"
              className="capitalize"
              onClick={() => (a === "stop" ? setStopping(true) : setConfirming(a))}
            >
              {a}
            </Button>
          ))}
        </div>
        {m.isError && (
          <span className="text-xs text-bad">{errorMessage(m.error)}</span>
        )}
      </div>
    );
  }
  return <Buttons />;
}

/** StopDialog asks before a stop and says plainly what goes down with it. */
function StopDialog({ s, onClose }: { s: ServiceStatus; onClose: () => void }) {
  const qc = useQueryClient();
  const m = useMutation({
    mutationFn: () => api.serviceAction(s.unit, "stop"),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["services"] });
      onClose();
    },
  });
  return (
    <Modal title={`Stop ${s.unit}?`} onClose={() => !m.isPending && onClose()}>
      <div className="space-y-4">
        <Alert tone="warning">
          <strong className="font-semibold">{stopImpact(s.unit)}</strong>
        </Alert>
        <p className="text-sm text-ink-muted">
          It stays stopped until you start it again here, or the server
          restarts. The panel will not start it by itself, and shows it as
          stopped by you, not as a failure.
        </p>
        {m.isError && <Alert>{errorMessage(m.error)}</Alert>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="secondary" disabled={m.isPending} onClick={onClose}>
            Keep it running
          </Button>
          <Button variant="danger" disabled={m.isPending} onClick={() => m.mutate()}>
            {m.isPending ? "Stopping…" : `Stop ${s.unit}`}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

type Attention = {
  tone: "bad" | "warn";
  text: string;
  detail?: string;
  to: string;
};

/**
 * NeedsAttention gathers everything on the server that wants an action,
 * worst first, each linking to where it is fixed.
 */
function NeedsAttention({ me }: { me: Me }) {
  const alerts = useQuery({
    queryKey: ["alerts"],
    queryFn: api.alerts,
    refetchInterval: 30_000,
  });
  const sec = useQuery({
    queryKey: ["security"],
    queryFn: api.security,
    staleTime: 5 * 60_000,
  });
  const bk = useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    staleTime: 60_000,
  });
  const sites = useQuery({
    queryKey: ["sites"],
    queryFn: api.sites,
    staleTime: 60_000,
  });
  const upd = useQuery({
    queryKey: ["updates"],
    queryFn: api.updates,
    staleTime: 5 * 60_000,
  });
  const verify = useQuery({
    queryKey: ["audit-verify"],
    queryFn: api.auditVerify,
    staleTime: 5 * 60_000,
  });
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo });
  const admin = me.user.role === "owner" || me.user.role === "admin";
  const repair = useQuery({
    queryKey: ["repair-status"],
    queryFn: api.repairStatus,
    staleTime: 5 * 60_000,
    enabled: admin,
  });

  const items: Attention[] = [];
  if (info.data?.platform_error)
    items.push({
      tone: "bad",
      text: "The panel does not support this system",
      detail: `${info.data.platform_error}. Websites keep running, but the panel cannot install or change anything until the system is supported.`,
      to: "/help",
    });
  for (const a of alerts.data?.active ?? []) {
    items.push({
      tone: a.severity === "critical" ? "bad" : "warn",
      text: a.rule,
      detail: a.message || a.subject,
      to: "/alerts",
    });
  }
  for (const site of sites.data?.sites ?? []) {
    if (site.state === "error")
      items.push({
        tone: "bad",
        text: `${site.display_domain} has a problem`,
        detail: "Open the website to see what failed and try again.",
        to: `/sites/${site.id}`,
      });
    if (site.ssl_state === "error")
      items.push({
        tone: "bad",
        text: `HTTPS failed for ${site.display_domain}`,
        detail: site.ssl_error,
        to: `/sites/${site.id}`,
      });
    else if (site.ssl_expires && site.ssl_state === "active") {
      const days = Math.floor(
        (new Date(site.ssl_expires).getTime() - Date.now()) / 86_400_000,
      );
      if (days < 14)
        items.push({
          tone: days < 3 ? "bad" : "warn",
          text: `Certificate for ${site.display_domain} expires ${days <= 0 ? "today" : `in ${days} day${days === 1 ? "" : "s"}`}`,
          to: `/sites/${site.id}`,
        });
    }
  }
  if (bk.data) {
    const plans = bk.data.plans.filter((p) => p.enabled).length;
    const last = bk.data.runs.find((r) => r.origin !== "pre_restore");
    if (bk.data.destinations.length === 0 || plans === 0)
      items.push({
        tone: "warn",
        text: "No scheduled backups",
        detail:
          "Set up a backup plan so a mistake or a failed disk cannot cost you your websites.",
        to: "/backups",
      });
    else if (last && (last.state === "failed" || last.state === "partial"))
      items.push({
        tone: "bad",
        text:
          last.state === "failed"
            ? "The last backup failed"
            : "The last backup partly failed",
        detail: last.title,
        to: "/backups",
      });
  }
  for (const c of (sec.data?.checks ?? [])
    .filter((c) => c.status === "fail")
    .slice(0, 4)) {
    // The check's title states the goal ("Firewall is on"); its detail says what is wrong.
    items.push({ tone: "bad", text: c.detail || c.title, to: "/security" });
  }
  if (upd.data?.status.available)
    items.push({
      tone: upd.data.status.forced ? "bad" : "warn",
      text: `Panel update ${upd.data.status.latest ?? ""} is ready`,
      to: "/updates",
    });
  if (!me.user.totp_enabled)
    items.push({
      tone: "bad",
      text: "Two-step login is off",
      to: "/settings/security",
    });
  else if (me.recovery_codes_left <= 2)
    items.push({
      tone: "warn",
      text: `Only ${me.recovery_codes_left} recovery code${me.recovery_codes_left === 1 ? "" : "s"} left`,
      detail:
        "Create new ones so you can still sign in if you lose your phone.",
      to: "/settings/security",
    });
  if (verify.data && !verify.data.ok)
    items.push({
      tone: "bad",
      text: "The activity log was changed",
      detail: `Entry #${verify.data.broken_at} does not match the record.`,
      to: "/activity",
    });
  if (repair.data) {
    const drifted = repair.data.sites;
    const first = drifted[0];
    if (first)
      items.push({
        tone: "bad",
        text:
          drifted.length === 1
            ? `${first.domain}'s configuration differs from its settings`
            : `${drifted.length} websites' configuration differs from their settings`,
        detail: first.problems[0]?.text,
        to: drifted.length === 1 ? `/sites/${first.id}` : "/sites",
      });
    const last = repair.data.last;
    if (last && last.state === "failed" && drifted.length === 0)
      items.push({
        tone: "warn",
        text: "The last repair of the server could not fix everything",
        detail: last.error,
        to: "/sites",
      });
  }
  items.sort((a, b) => (a.tone === b.tone ? 0 : a.tone === "bad" ? -1 : 1));

  const loading = [alerts, sec, bk, sites, upd, ...(admin ? [repair] : [])].some((q) => q.isLoading);
  return (
    <Card
      title="Needs attention"
      description={
        loading
          ? "Checking the server…"
          : items.length === 0
            ? "Everything is in order"
            : `${items.length} thing${items.length === 1 ? "" : "s"} to look at`
      }
      padded={false}
      fill
      className="xl:h-[460px]"
    >
      {/* Same height as the chart beside it; a long list scrolls inside. */}
      <div className="flex min-h-0 flex-1 flex-col px-5 pb-5 pt-3">
        {!loading && items.length === 0 ? (
          <div className="flex items-start gap-3 rounded-control border border-line bg-surface-sunken p-4">
            <CheckCircle2
              size={20}
              className="mt-0.5 shrink-0 text-good"
              aria-hidden
            />
            <p className="text-sm text-ink-muted">
              No alerts, security problems, failed backups or expiring
              certificates. Two-step login is on and the activity log checks
              out.
            </p>
          </div>
        ) : (
          <ul className="-mr-2 max-h-[420px] min-h-0 flex-1 space-y-2 overflow-y-auto pr-2 xl:max-h-none">
              {items.map((it, i) => (
                <li key={i}>
                  <button
                    type="button"
                    onClick={() => navigate(it.to)}
                    className="flex w-full items-start gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3 text-left hover:border-line-strong"
                  >
                    <span
                      className={`mt-[7px] h-2 w-2 shrink-0 rounded-full ${it.tone === "bad" ? "bg-bad" : "bg-warn"}`}
                      aria-hidden
                    />
                    <span className="min-w-0 flex-1">
                      <span className="line-clamp-2 block text-sm font-medium text-ink">
                        {it.text}
                      </span>
                      {it.detail && (
                        <span className="mt-0.5 block truncate text-xs text-ink-muted">
                          {it.detail}
                        </span>
                      )}
                    </span>
                    <ChevronRight
                      size={16}
                      className="mt-[3px] shrink-0 text-ink-faint"
                      aria-hidden
                    />
                  </button>
                </li>
              ))}
          </ul>
        )}
      </div>
    </Card>
  );
}

type Series = "memory" | "load";

export default function Overview({ me }: { me: Me }) {
  const isAdmin = me.user.role === "owner" || me.user.role === "admin";
  const info = useQuery({
    queryKey: ["system-info"],
    queryFn: api.systemInfo,
    refetchInterval: 10_000,
  });
  const services = useQuery({
    queryKey: ["services"],
    queryFn: api.services,
    refetchInterval: 15_000,
  });
  const [series, setSeries] = useState<Series>("memory");

  const d = info.data;
  const memUsed = d ? d.mem_total_bytes - d.mem_available_bytes : 0;
  const memPct =
    d && d.mem_total_bytes > 0
      ? (memUsed / d.mem_total_bytes) * 100
      : undefined;
  const loadPct = d
    ? Math.min(100, (d.load[0] / Math.max(1, d.cpus)) * 100)
    : undefined;
  const diskUsed = d ? d.disk_total_bytes - d.disk_free_bytes : 0;
  const diskPct =
    d && d.disk_total_bytes > 0
      ? (diskUsed / d.disk_total_bytes) * 100
      : undefined;
  const hist = useQuery({
    queryKey: ["overview-history"],
    queryFn: () => api.metrics("1h", ["mem.used_pct", "cpu.used_pct"]),
    refetchInterval: 10_000,
  });
  const toSamples = (key: string) =>
    (hist.data?.series[key] ?? [])
      .slice(-24)
      .map((p) => ({ t: p.t * 1000, value: p.v }));
  const memSamples = toSamples("mem.used_pct");
  const loadSamples = toSamples("cpu.used_pct");

  const running =
    services.data?.services.filter((s) => s.active_state === "active").length ??
    0;
  const total = services.data?.services.length ?? 0;

  return (
    <div className="space-y-5">
      {info.isError && <Alert>{errorMessage(info.error)}</Alert>}

      <section
        aria-label="Server summary"
        className="grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-4"
      >
        <Stat
          icon={<Clock3 size={14} />}
          label="Uptime"
          value={d ? formatUptime(d.uptime_seconds) : "–"}
          detail={d ? `${d.hostname} · ${d.os}` : undefined}
          badge={d && <Badge tone="good">Online</Badge>}
        />
        <Stat
          icon={<Cpu size={14} />}
          label="CPU load"
          value={d ? d.load[0].toFixed(2) : "–"}
          detail={
            d
              ? `${d.cpus} cores · 5 min ${d.load[1].toFixed(2)} · 15 min ${d.load[2].toFixed(2)}`
              : undefined
          }
          meter={loadPct}
        />
        <Stat
          icon={<MemoryStick size={14} />}
          label="Memory"
          value={memPct !== undefined ? `${Math.round(memPct)}%` : "–"}
          detail={
            d
              ? `${formatBytes(memUsed)} of ${formatBytes(d.mem_total_bytes)}`
              : undefined
          }
          meter={memPct}
        />
        <Stat
          icon={<HardDrive size={14} />}
          label="Disk"
          value={diskPct !== undefined ? `${Math.round(diskPct)}%` : "–"}
          detail={
            d
              ? `${formatBytes(diskUsed)} of ${formatBytes(d.disk_total_bytes)} on /`
              : undefined
          }
          meter={diskPct}
        />
      </section>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-3">
        <Card
          className="xl:col-span-2 xl:h-[460px]"
          fill
          title={series === "memory" ? "Memory in use" : "CPU usage"}
          info="The last 4 minutes, one bar every 10 seconds."
          description={
            <button
              className="font-medium text-accent-strong hover:underline"
              onClick={() => navigate("/monitoring")}
            >
              See full history
            </button>
          }
          actions={
            <Segmented<Series>
              label="Chart"
              value={series}
              onChange={setSeries}
              options={[
                { value: "memory", label: "Memory" },
                { value: "load", label: "CPU" },
              ]}
            />
          }
        >
          <LiveBars
            samples={series === "memory" ? memSamples : loadSamples}
            label={series === "memory" ? "Memory in use" : "CPU usage"}
            className="flex-1"
          />
        </Card>
        <NeedsAttention me={me} />
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-3">
        {/* As tall as the two cards beside it (contain: size keeps its own
            list from setting the row's height); the list scrolls inside. */}
        <Card
          className="xl:col-span-2 xl:min-h-[360px] xl:[contain:size]"
          fill
          title="Services"
          description={
            services.data
              ? `${running} of ${total} running`
              : services.isError
                ? "Couldn't check services"
                : "Checking services…"
          }
          padded={false}
        >
          <div className="flex min-h-0 flex-1 flex-col px-5 pb-5 pt-3">
            {services.isError && <Alert>{errorMessage(services.error)}</Alert>}
            {services.data && total === 0 && (
              <p className="text-sm text-ink-muted">
                No managed services are installed yet. Install the web stack
                under Websites.
              </p>
            )}
            {services.data && total > 0 && (
              <ul className="-mr-2 min-h-0 flex-1 space-y-2 overflow-y-auto pr-2">
                {services.data.services.map((s) => (
                  <li
                    key={s.unit}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3"
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      <span
                        className={`h-2 w-2 shrink-0 rounded-full ${s.active_state === "active" ? "bg-good" : s.active_state === "failed" ? "bg-bad" : s.stopped_by ? "bg-warn" : "bg-ink-faint"}`}
                        aria-hidden
                      />
                      <div className="min-w-0">
                        <div className="text-sm font-medium">{s.unit}</div>
                        <div className="truncate text-xs text-ink-muted">
                          {s.description}
                        </div>
                      </div>
                    </div>
                    <div className="flex items-center gap-3">
                      <span title={s.stopped_at ? `Stopped ${timeAgo(s.stopped_at)}` : `${s.active_state} · ${s.sub_state}`}>
                        <Badge tone={stateTone(s)}>{stateLabel(s, me)}</Badge>
                      </span>
                      <ServiceActions s={s} canManage={isAdmin} />
                    </div>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </Card>
        <div className="space-y-5">
          <ProtectionCard />
          <Card title="Server">
            <dl className="space-y-3 text-sm">
              {[
                ["Hostname", d?.hostname],
                ["Operating system", d?.os],
                ["Kernel", d?.kernel],
                ["Architecture", d?.arch],
                ["Panel version", d?.panel_version],
              ].map(([k, v]) => (
                <Tile
                  key={k}
                  className="flex items-center justify-between gap-3 py-3"
                >
                  <dt className="text-ink-muted">{k}</dt>
                  <dd className="truncate font-medium">{v ?? "–"}</dd>
                </Tile>
              ))}
            </dl>
          </Card>
        </div>
      </div>
      {isAdmin && <SupportCard />}
    </div>
  );
}

/** ProtectionCard sums up the security score and the latest backup. */
function ProtectionCard() {
  const sec = useQuery({
    queryKey: ["security"],
    queryFn: api.security,
    staleTime: 5 * 60_000,
  });
  const bk = useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    staleTime: 60_000,
  });
  const score = sec.data?.score;
  const scoreTone =
    score === undefined
      ? "neutral"
      : score >= 90
        ? "good"
        : score >= 75
          ? "accent"
          : score >= 50
            ? "warn"
            : "bad";
  const last = bk.data?.runs.find((r) => r.origin !== "pre_restore");
  const plans = bk.data?.plans.filter((p) => p.enabled).length ?? 0;
  let backup: {
    tone: "good" | "warn" | "bad" | "neutral" | "accent";
    text: string;
  } = { tone: "neutral", text: "Checking…" };
  if (bk.data) {
    if (bk.data.destinations.length === 0 || plans === 0)
      backup = { tone: "bad", text: "No backup plan" };
    else if (!last) backup = { tone: "warn", text: "No backup yet" };
    else if (last.state === "running")
      backup = { tone: "accent", text: "Backing up now" };
    else if (last.state === "done")
      backup = {
        tone: "good",
        text: `Last backup ${timeAgo(last.started_at)}`,
      };
    else
      backup = {
        tone: "bad",
        text:
          last.state === "partial"
            ? "Last backup partly failed"
            : "Last backup failed",
      };
  }
  return (
    <Card title="Protection">
      <div className="space-y-3">
        <button
          type="button"
          onClick={() => navigate("/security")}
          className="flex w-full items-center justify-between gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3 text-left hover:border-line-strong"
        >
          <span className="flex items-center gap-2 text-sm">
            <ShieldCheck size={16} className="text-ink-faint" aria-hidden />{" "}
            Security score
          </span>
          <Badge tone={scoreTone}>
            {score === undefined
              ? sec.isError
                ? "Unavailable"
                : "Checking…"
              : `${score} / 100`}
          </Badge>
        </button>
        <button
          type="button"
          onClick={() => navigate("/backups")}
          className="flex w-full items-center justify-between gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3 text-left hover:border-line-strong"
        >
          <span className="flex items-center gap-2 text-sm">
            <ArchiveRestore size={16} className="text-ink-faint" aria-hidden />{" "}
            Backups
          </span>
          <Badge tone={backup.tone}>
            {bk.isError ? "Unavailable" : backup.text}
          </Badge>
        </button>
      </div>
    </Card>
  );
}

/** SupportCard downloads a support file for SeekaHost support. */
function SupportCard() {
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const download = async () => {
    setError(undefined);
    setBusy(true);
    try {
      await api.supportBundle();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card
      title="Need help?"
      info="The support file holds health checks, service states, versions and recent logs, for SeekaHost support. Passwords, keys and tokens are removed; your website files, databases and backups are never included."
    >
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-xl text-sm text-ink">Send SeekaHost support a file that shows what is going on with this server.</p>
        <Button
          variant="secondary"
          disabled={busy}
          onClick={() => void download()}
        >
          <LifeBuoy size={16} aria-hidden />{" "}
          {busy ? "Collecting… (up to a minute)" : "Download support file"}
        </Button>
      </div>
      {error && (
        <div className="mt-3">
          <Alert>{error}</Alert>
        </div>
      )}
    </Card>
  );
}
