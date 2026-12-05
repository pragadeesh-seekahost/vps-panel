import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Activity, Cpu, HardDrive, MemoryStick, Network } from "lucide-react";
import { api, errorMessage, MetricsResponse } from "../api";
import LineChart, { ChartSeries } from "../components/LineChart";
import { Alert, Badge, Card, Segmented, Stat } from "../components/ui";
import { formatBytes, formatPct, formatRate } from "../format";
import { useLiveSample } from "../hooks";

type Range = "1h" | "6h" | "24h" | "7d" | "30d" | "1y";

/** mountLabel names a filesystem the way people know it. */
function mountLabel(m: string): string {
  if (m === "/") return "Main disk (/)";
  if (m === "/boot" || m === "/boot/efi") return `Boot partition (${m})`;
  return `Disk at ${m}`;
}

const RANGES: { value: Range; label: string }[] = [
  { value: "1h", label: "1 hour" },
  { value: "6h", label: "6 hours" },
  { value: "24h", label: "24 hours" },
  { value: "7d", label: "7 days" },
  { value: "30d", label: "30 days" },
  { value: "1y", label: "1 year" },
];

const SERIES = [
  "cpu.used_pct",
  "cpu.iowait_pct",
  "cpu.steal_pct",
  "mem.used_pct",
  "swap.used_pct",
  "net.rx_bps",
  "net.tx_bps",
  "disk.read_bps",
  "disk.write_bps",
  "load.1",
  "load.5",
  "load.15",
  "fs.used_pct:*",
];

const C = {
  a: "rgb(var(--accent))",
  b: "rgb(var(--good))",
  c: "rgb(var(--warn))",
  d: "rgb(var(--bad))",
  e: "rgb(var(--ink-muted))",
};
const MOUNT_COLORS = [C.a, C.b, C.c, C.d, C.e];

function pick(data: MetricsResponse | undefined, key: string) {
  return data?.series[key] ?? [];
}

function ChartCard({
  title,
  description,
  children,
}: {
  title: string;
  description?: string;
  children: React.ReactNode;
}) {
  return (
    <Card title={title} info={description}>
      {children}
    </Card>
  );
}

export default function Monitoring() {
  const [range, setRange] = useState<Range>("1h");
  const refetch = range === "1h" ? 10_000 : range === "6h" ? 60_000 : 300_000;
  const q = useQuery({
    queryKey: ["metrics", range],
    queryFn: () => api.metrics(range, SERIES),
    refetchInterval: refetch,
  });
  const live = useLiveSample();
  const d = q.data;
  const common = d ? { from: d.from, to: d.to, step: d.step } : { from: 0, to: 1, step: 10 };
  const lv = live?.values ?? {};
  const mounts = Object.keys(d?.series ?? {})
    .filter((k) => k.startsWith("fs.used_pct:"))
    .map((k) => k.slice("fs.used_pct:".length))
    .sort();

  const cpu: ChartSeries[] = [
    { key: "cpu", label: "CPU used", color: C.a, points: pick(d, "cpu.used_pct") },
    { key: "iowait", label: "Waiting for disk (iowait)", color: C.c, points: pick(d, "cpu.iowait_pct") },
    { key: "steal", label: "Taken by host (steal)", color: C.d, points: pick(d, "cpu.steal_pct") },
  ];
  const mem: ChartSeries[] = [
    { key: "mem", label: "Memory used", color: C.a, points: pick(d, "mem.used_pct") },
    { key: "swap", label: "Swap used", color: C.c, points: pick(d, "swap.used_pct") },
  ];
  const disk: ChartSeries[] = mounts.map((m, i) => ({
    key: m,
    label: mountLabel(m),
    color: MOUNT_COLORS[i % MOUNT_COLORS.length]!,
    points: pick(d, `fs.used_pct:${m}`),
  }));
  const net: ChartSeries[] = [
    { key: "rx", label: "Download (in)", color: C.a, points: pick(d, "net.rx_bps") },
    { key: "tx", label: "Upload (out)", color: C.b, points: pick(d, "net.tx_bps") },
  ];
  const io: ChartSeries[] = [
    { key: "read", label: "Read", color: C.a, points: pick(d, "disk.read_bps") },
    { key: "write", label: "Write", color: C.c, points: pick(d, "disk.write_bps") },
  ];
  const load: ChartSeries[] = [
    { key: "l1", label: "1 minute", color: C.a, points: pick(d, "load.1") },
    { key: "l5", label: "5 minutes", color: C.b, points: pick(d, "load.5") },
    { key: "l15", label: "15 minutes", color: C.e, points: pick(d, "load.15") },
  ];

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <Segmented<Range> label="Time range" value={range} onChange={setRange} options={RANGES} />
        <div className="flex items-center gap-2 text-xs text-ink-muted">
          {live ? <Badge tone="good">Live</Badge> : <Badge>Connecting…</Badge>}
          {d && (
            <span>
              One point every{" "}
              {d.step >= 3600 ? `${d.step / 3600} h` : d.step >= 60 ? `${d.step / 60} min` : `${d.step} s`}
            </span>
          )}
        </div>
      </div>

      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}

      <section aria-label="Current values" className="grid grid-cols-1 gap-5 sm:grid-cols-2 xl:grid-cols-4">
        <Stat
          icon={<Cpu size={14} />}
          label="CPU now"
          value={lv["cpu.used_pct"] !== undefined ? formatPct(lv["cpu.used_pct"]!) : "–"}
          detail={lv["load.1"] !== undefined ? `Load ${lv["load.1"]!.toFixed(2)}` : undefined}
          meter={lv["cpu.used_pct"]}
        />
        <Stat
          icon={<MemoryStick size={14} />}
          label="Memory now"
          value={lv["mem.used_pct"] !== undefined ? formatPct(lv["mem.used_pct"]!) : "–"}
          detail={
            lv["mem.used_bytes"] !== undefined
              ? `${formatBytes(lv["mem.used_bytes"]!)} of ${formatBytes(lv["mem.total_bytes"] ?? 0)}`
              : undefined
          }
          meter={lv["mem.used_pct"]}
        />
        <Stat
          icon={<Network size={14} />}
          label="Network now"
          value={lv["net.rx_bps"] !== undefined ? formatRate(lv["net.rx_bps"]!) : "–"}
          detail={lv["net.tx_bps"] !== undefined ? `in · ${formatRate(lv["net.tx_bps"]!)} out` : undefined}
        />
        <Stat
          icon={<HardDrive size={14} />}
          label="Disk activity now"
          value={lv["disk.write_bps"] !== undefined ? formatRate(lv["disk.write_bps"]!) : "–"}
          detail={lv["disk.read_bps"] !== undefined ? `written · ${formatRate(lv["disk.read_bps"]!)} read` : undefined}
        />
      </section>

      <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
        <ChartCard title="CPU" description="Share of processor time in use. High steal means the host machine is busy.">
          <LineChart label="CPU usage" series={cpu} {...common} percent format={formatPct} />
        </ChartCard>
        <ChartCard title="Memory" description="Memory in use by programs (cache excluded) and swap.">
          <LineChart label="Memory usage" series={mem} {...common} percent format={formatPct} />
        </ChartCard>
        <ChartCard title="Disk space" description="How full each filesystem is.">
          <LineChart label="Disk usage per filesystem" series={disk} {...common} percent format={formatPct} />
        </ChartCard>
        <ChartCard title="Network" description="Traffic on the server's network interfaces.">
          <LineChart label="Network traffic" series={net} {...common} format={formatRate} />
        </ChartCard>
        <ChartCard title="Disk activity" description="Data read from and written to disk.">
          <LineChart label="Disk input and output" series={io} {...common} format={formatRate} />
        </ChartCard>
        <ChartCard
          title="Load average"
          description="Programs waiting to run. Above your number of CPU cores means the server is overloaded."
        >
          <LineChart label="Load average" series={load} {...common} format={(v) => v.toFixed(v < 10 ? 2 : 0)} />
        </ChartCard>
      </div>
      <p className="flex items-center gap-2 text-xs text-ink-faint">
        <Activity size={14} aria-hidden /> History is kept for up to 2 years: every 10 seconds for 2 days, then as
        1-minute, 5-minute and hourly averages.
      </p>
    </div>
  );
}
