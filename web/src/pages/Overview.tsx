import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, Me } from "../api";
import LiveBars from "../components/LiveBars";
import { Alert, Badge, Card, Segmented, Stat, StatRow } from "../components/ui";
import { formatBytes, formatUptime, timeAgo } from "../format";
import { navigate } from "../router";
import { ServiceActions, stateLabel, stateTone } from "./overview/Services";
import { NeedsAttention, useAttention } from "./overview/NeedsAttention";
import { ProtectionCard, SupportCard } from "./overview/Cards";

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
  const memPct = d && d.mem_total_bytes > 0 ? (memUsed / d.mem_total_bytes) * 100 : undefined;
  const loadPct = d ? Math.min(100, (d.load[0] / Math.max(1, d.cpus)) * 100) : undefined;
  const diskUsed = d ? d.disk_total_bytes - d.disk_free_bytes : 0;
  const diskPct = d && d.disk_total_bytes > 0 ? (diskUsed / d.disk_total_bytes) * 100 : undefined;
  const hist = useQuery({
    queryKey: ["overview-history"],
    queryFn: () => api.metrics("1h", ["mem.used_pct", "cpu.used_pct"]),
    refetchInterval: 10_000,
  });
  const toSamples = (key: string) =>
    (hist.data?.series[key] ?? []).slice(-24).map((p) => ({ t: p.t * 1000, value: p.v }));
  const memSamples = toSamples("mem.used_pct");
  const loadSamples = toSamples("cpu.used_pct");

  const running = services.data?.services.filter((s) => s.active_state === "active").length ?? 0;
  const total = services.data?.services.length ?? 0;

  return (
    <div className="space-y-6">
      {info.isError && <Alert>{errorMessage(info.error)}</Alert>}

      <ServerStatus me={me} />

      <StatRow label="Server summary">
        <Stat
          label="Uptime"
          value={d ? formatUptime(d.uptime_seconds) : "–"}
          detail={d ? `Since ${new Date(Date.now() - d.uptime_seconds * 1000).toLocaleDateString()}` : undefined}
        />
        <Stat
          label="CPU load"
          value={d ? d.load[0].toFixed(2) : "–"}
          detail={d ? `${d.cpus} cores, 5 min ${d.load[1].toFixed(2)}, 15 min ${d.load[2].toFixed(2)}` : undefined}
          meter={loadPct}
        />
        <Stat
          label="Memory"
          value={memPct !== undefined ? `${Math.round(memPct)}%` : "–"}
          detail={d ? `${formatBytes(memUsed)} of ${formatBytes(d.mem_total_bytes)}` : undefined}
          meter={memPct}
        />
        <Stat
          label="Disk"
          value={diskPct !== undefined ? `${Math.round(diskPct)}%` : "–"}
          detail={d ? `${formatBytes(diskUsed)} of ${formatBytes(d.disk_total_bytes)} on /` : undefined}
          meter={diskPct}
        />
      </StatRow>

      <div className="grid grid-cols-1 gap-6 xl:grid-cols-3">
        <Card
          className="xl:col-span-2 xl:h-[440px]"
          fill
          title={series === "memory" ? "Memory in use" : "CPU usage"}
          info="The last 4 minutes, one bar every 10 seconds."
          description={
            <button className="font-medium text-accent-strong hover:underline" onClick={() => navigate("/monitoring")}>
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

      <div className="grid grid-cols-1 gap-6 xl:grid-cols-3">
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
          <div className="flex min-h-0 flex-1 flex-col px-6 pb-3 pt-2">
            {services.isError && <Alert>{errorMessage(services.error)}</Alert>}
            {services.data && total === 0 && (
              <p className="pb-3 text-sm text-ink-muted">
                No managed services are installed yet. Install the web stack under Websites.
              </p>
            )}
            {services.data && total > 0 && (
              <ul className="min-h-0 flex-1 divide-y divide-line overflow-y-auto">
                {services.data.services.map((s) => (
                  <li key={s.unit} className="flex flex-wrap items-center justify-between gap-3 py-3">
                    <div className="flex min-w-0 items-center gap-3">
                      <span
                        className={`h-2 w-2 shrink-0 rounded-full ${s.active_state === "active" ? "bg-good" : s.active_state === "failed" ? "bg-bad" : s.stopped_by ? "bg-warn" : "bg-ink-faint"}`}
                        aria-hidden
                      />
                      <div className="min-w-0">
                        <div className="text-sm font-medium">{s.unit}</div>
                        <div className="truncate text-xs text-ink-muted">{s.description}</div>
                      </div>
                    </div>
                    <div className="flex items-center gap-3">
                      <span
                        title={s.stopped_at ? `Stopped ${timeAgo(s.stopped_at)}` : `${s.active_state}, ${s.sub_state}`}
                      >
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
        <div className="space-y-6">
          <ProtectionCard />
          <Card title="Server" padded={false}>
            <dl className="divide-y divide-line px-6 pb-3 text-sm">
              {[
                ["Hostname", d?.hostname],
                ["Operating system", d?.os],
                ["Kernel", d?.kernel],
                ["Architecture", d?.arch],
                ["Panel version", d?.panel_version],
              ].map(([k, v]) => (
                <div key={k} className="flex items-center justify-between gap-3 py-3">
                  <dt className="text-ink-muted">{k}</dt>
                  <dd className="truncate font-medium">{v ?? "–"}</dd>
                </div>
              ))}
            </dl>
          </Card>
        </div>
      </div>
      {isAdmin && <SupportCard />}
    </div>
  );
}

/** One line that says how the server is doing, before any numbers. */
function ServerStatus({ me }: { me: Me }) {
  const { items, loading } = useAttention(me);
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo });
  const n = items.length;
  const tone = loading ? "bg-ink-faint" : n === 0 ? "bg-good" : items[0]?.tone === "bad" ? "bg-bad" : "bg-warn";
  const text = loading
    ? "Checking the server…"
    : n === 0
      ? "Everything is running well"
      : `${n} thing${n === 1 ? " needs" : "s need"} your attention`;
  return (
    <div role="status">
      <p className="flex items-center gap-2.5 text-xl font-medium text-ink">
        <span className={`h-2.5 w-2.5 shrink-0 rounded-full ${tone}`} aria-hidden />
        {text}
      </p>
      {info.data && (
        <p className="mt-1 pl-5 text-sm text-ink-muted">
          {info.data.hostname} runs {info.data.os} on {info.data.cpus} CPU{info.data.cpus === 1 ? "" : "s"} with{" "}
          {formatBytes(info.data.mem_total_bytes)} of memory.
        </p>
      )}
    </div>
  );
}
