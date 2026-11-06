import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import {
  ArchiveRestore,
  Clock3,
  Cpu,
  HardDrive,
  LifeBuoy,
  MemoryStick,
  ShieldCheck,
  Sparkles,
} from "lucide-react";
import { api, errorMessage, Me, ServiceStatus } from "../api";
import LiveBars from "../components/LiveBars";
import {
  Alert,
  Badge,
  Button,
  Card,
  Segmented,
  Stat,
  Tile,
} from "../components/ui";
import { formatBytes, formatUptime, timeAgo } from "../format";
import { navigate } from "../router";

function stateTone(s: ServiceStatus) {
  if (s.active_state === "active") return "good" as const;
  if (s.active_state === "failed") return "bad" as const;
  return "neutral" as const;
}

function ServiceActions({
  s,
  canManage,
}: {
  s: ServiceStatus;
  canManage: boolean;
}) {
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
    ? ["restart", ...(s.unit === "ssh" ? [] : ["stop"])]
    : ["start"];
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
  return (
    <div className="flex flex-col items-end gap-1">
      <div className="flex justify-end gap-1.5">
        {actions.map((a) => (
          <Button
            key={a}
            size="sm"
            variant="secondary"
            className="capitalize"
            onClick={() => setConfirming(a)}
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

function SecurityInsight({ me, isAdmin }: { me: Me; isAdmin: boolean }) {
  const verify = useQuery({
    queryKey: ["audit-verify"],
    queryFn: api.auditVerify,
    enabled: isAdmin,
  });
  const facts = [
    me.user.totp_enabled ? "Two-step login is on" : "Two-step login is off",
    `${me.recovery_codes_left} of 10 recovery codes left`,
    isAdmin && verify.data
      ? verify.data.ok
        ? `Activity log intact (${verify.data.entries} ${verify.data.entries === 1 ? "entry" : "entries"})`
        : `Activity log tampered at entry #${verify.data.broken_at}`
      : null,
  ].filter(Boolean) as string[];
  const healthy =
    me.user.totp_enabled &&
    me.recovery_codes_left > 3 &&
    (!verify.data || verify.data.ok);
  return (
    <section className="relative overflow-hidden rounded-card bg-gradient-to-br from-accent to-accent-strong p-6 text-accent-ink shadow-glow">
      <div
        className="pointer-events-none absolute -right-10 -top-10 h-40 w-40 rounded-full bg-white/10"
        aria-hidden
      />
      <Sparkles
        className="absolute right-6 top-6 opacity-80"
        size={26}
        aria-hidden
      />
      <span className="inline-flex items-center gap-1.5 rounded-pill bg-black/25 px-3 py-1 text-xs font-medium">
        <ShieldCheck size={14} aria-hidden /> Account security
      </span>
      <p className="mt-5 text-[22px] font-semibold leading-snug tracking-tight">
        {healthy
          ? "Your panel is locked down with two-step login and a verified activity log."
          : "Your account needs attention to stay protected."}
      </p>
      <ul className="mt-4 space-y-1 text-sm text-white/85">
        {facts.map((f) => (
          <li key={f}>· {f}</li>
        ))}
      </ul>
      <button
        type="button"
        onClick={() => navigate("/settings/security")}
        className="mt-5 rounded-control bg-black/25 px-4 py-2 text-sm font-medium hover:bg-black/35"
      >
        Review security
      </button>
    </section>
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
          className="xl:col-span-2"
          title={series === "memory" ? "Memory in use" : "CPU usage"}
          description={
            <>
              The last 4 minutes, one bar every 10 seconds.{" "}
              <button
                className="font-medium text-accent hover:underline"
                onClick={() => navigate("/monitoring")}
              >
                See full history
              </button>
            </>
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
          />
        </Card>
        <SecurityInsight me={me} isAdmin={isAdmin} />
      </div>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-3">
        <Card
          className="xl:col-span-2"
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
          <div className="px-5 pb-5 pt-3">
            {services.isError && <Alert>{errorMessage(services.error)}</Alert>}
            {services.data && total === 0 && (
              <p className="text-sm text-ink-muted">
                No managed services are installed yet. Install the web stack
                under Websites.
              </p>
            )}
            {services.data && total > 0 && (
              <ul className="space-y-2">
                {services.data.services.map((s) => (
                  <li
                    key={s.unit}
                    className="flex flex-wrap items-center justify-between gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3"
                  >
                    <div className="flex min-w-0 items-center gap-3">
                      <span
                        className={`h-2 w-2 shrink-0 rounded-full ${s.active_state === "active" ? "bg-good" : s.active_state === "failed" ? "bg-bad" : "bg-ink-faint"}`}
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
                      <Badge tone={stateTone(s)}>
                        {s.active_state}
                        {s.sub_state && s.sub_state !== s.active_state
                          ? ` · ${s.sub_state}`
                          : ""}
                      </Badge>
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
    <Card title="Need help?" description="Send SeekaHost support a file that shows what is going on with this server">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-xl text-sm text-ink-muted">
          The support file holds health checks, service states, versions and recent logs. Passwords, keys and tokens are removed, and your website
          files, databases and backups are never included.
        </p>
        <Button variant="secondary" disabled={busy} onClick={() => void download()}>
          <LifeBuoy size={16} aria-hidden /> {busy ? "Collecting… (up to a minute)" : "Download support file"}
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
