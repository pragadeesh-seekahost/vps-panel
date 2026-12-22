import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Cpu, Gauge, HardDrive, MemoryStick, Network, Server } from "lucide-react";
import { api, errorMessage, MetricsResponse } from "../api";
import LineChart, { ChartSeries } from "../components/LineChart";
import { Alert, Badge, Card, Kpi, Meter, PageHeader, Row, SegmentBar } from "../components/ui";
import { formatBytes, formatPct, formatRate } from "../format";
import { useLiveSample } from "../hooks";

type Range = "1h" | "6h" | "24h" | "7d" | "30d" | "1y";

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
  brand: "rgb(var(--brand))",
  green: "rgb(var(--green))",
  amber: "rgb(var(--amber))",
  red: "rgb(var(--red))",
  violet: "rgb(var(--violet))",
  faint: "rgb(var(--ink-faint))",
};
const MOUNT_COLORS = [C.brand, C.amber, C.green, C.violet, C.red];

/** A filesystem this full is worth the owner's eye. */
const FULL_PCT = 85;

function pick(data: MetricsResponse | undefined, key: string) {
  return data?.series[key] ?? [];
}

/** "2.4 MB/s" → ["2.4", "MB/s"], so the number can be large and the unit small. */
function split(v: string): [string, string] {
  const i = v.indexOf(" ");
  return i < 0 ? [v, ""] : [v.slice(0, i), v.slice(i + 1)];
}

export default function Monitoring() {
  const [range, setRange] = useState<Range>("24h");
  const refetch = range === "1h" ? 10_000 : range === "6h" ? 60_000 : 300_000;
  const q = useQuery({
    queryKey: ["metrics", range],
    queryFn: () => api.metrics(range, SERIES),
    refetchInterval: refetch,
  });
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo, refetchInterval: 60_000 });
  const live = useLiveSample();
  const d = q.data;
  const common = d ? { from: d.from, to: d.to, step: d.step } : { from: 0, to: 1, step: 10 };
  const lv = live?.values ?? {};
  const mounts = Object.keys(d?.series ?? {})
    .filter((k) => k.startsWith("fs.used_pct:"))
    .map((k) => k.slice("fs.used_pct:".length))
    .sort();
  const lastOf = (key: string) => pick(d, key).slice(-1)[0]?.v;
  const full = mounts
    .map((m) => ({ m, pct: lastOf(`fs.used_pct:${m}`) }))
    .filter((x): x is { m: string; pct: number } => x.pct !== undefined && x.pct >= FULL_PCT)
    .sort((a, b) => b.pct - a.pct);

  const cpu: ChartSeries[] = [
    { key: "cpu", label: "In use", color: C.brand, points: pick(d, "cpu.used_pct") },
    { key: "iowait", label: "Waiting for disk", color: C.amber, points: pick(d, "cpu.iowait_pct") },
    { key: "steal", label: "Taken by the host", color: C.red, points: pick(d, "cpu.steal_pct") },
  ];
  const mem: ChartSeries[] = [
    { key: "mem", label: "Memory", color: C.violet, points: pick(d, "mem.used_pct") },
    { key: "swap", label: "Swap", color: C.amber, points: pick(d, "swap.used_pct") },
  ];
  const disk: ChartSeries[] = mounts.map((m, i) => ({
    key: m,
    label: mountLabel(m),
    color: MOUNT_COLORS[i % MOUNT_COLORS.length]!,
    points: pick(d, `fs.used_pct:${m}`),
  }));
  const net: ChartSeries[] = [
    { key: "rx", label: "In", color: C.brand, points: pick(d, "net.rx_bps") },
    { key: "tx", label: "Out", color: C.green, points: pick(d, "net.tx_bps") },
  ];
  const io: ChartSeries[] = [
    { key: "read", label: "Read", color: C.brand, points: pick(d, "disk.read_bps") },
    { key: "write", label: "Written", color: C.amber, points: pick(d, "disk.write_bps") },
  ];
  const load: ChartSeries[] = [
    { key: "l1", label: "1 minute", color: C.brand, points: pick(d, "load.1") },
    { key: "l5", label: "5 minutes", color: C.green, points: pick(d, "load.5") },
    { key: "l15", label: "15 minutes", color: C.faint, points: pick(d, "load.15") },
  ];

  const sys = info.data;
  const cpuNow = lv["cpu.used_pct"];
  const memNow = lv["mem.used_pct"];
  const [rxV, rxU] = lv["net.rx_bps"] !== undefined ? split(formatRate(lv["net.rx_bps"])) : ["–", ""];
  const [wrV, wrU] = lv["disk.write_bps"] !== undefined ? split(formatRate(lv["disk.write_bps"])) : ["–", ""];
  const memUsed = lv["mem.used_bytes"] !== undefined ? split(formatBytes(lv["mem.used_bytes"])) : undefined;

  return (
    <>
      <PageHeader
        title="Monitoring"
        subtitle={
          sys
            ? `${sys.hostname}, ${sys.cpus} core${sys.cpus === 1 ? "" : "s"}, ${formatBytes(sys.mem_total_bytes)} memory, ${formatBytes(sys.disk_total_bytes)} disk`
            : undefined
        }
      />
      <SegmentBar
        label="Time range"
        current={range}
        onSelect={(id) => setRange(id as Range)}
        items={RANGES.map((r) => ({ id: r.value, label: r.label }))}
        trailing={
          live ? (
            <Badge tone="green" dot>
              Live
            </Badge>
          ) : (
            <Badge dot>Connecting…</Badge>
          )
        }
      />

      {q.isError && (
        <div className="mt-6">
          <Alert>{errorMessage(q.error)}</Alert>
        </div>
      )}

      <section aria-label="Current values" className="mt-6 grid grid-cols-1 gap-6 sm:grid-cols-2 xl:grid-cols-4">
        <Kpi
          label="CPU now"
          value={cpuNow !== undefined ? String(Math.round(cpuNow)) : "–"}
          unit={cpuNow !== undefined ? "%" : undefined}
        >
          <div className="mt-4">
            <Meter value={cpuNow ?? 0} label="CPU in use" />
          </div>
        </Kpi>
        <Kpi
          label="Memory now"
          value={memUsed ? memUsed[0] : "–"}
          unit={memUsed && lv["mem.total_bytes"] ? `${memUsed[1]} of ${formatBytes(lv["mem.total_bytes"])}` : undefined}
        >
          <div className="mt-4">
            <Meter value={memNow ?? 0} tone="violet" label="Memory in use" />
          </div>
        </Kpi>
        <Kpi label="Network now" value={rxV} unit={rxU ? `${rxU} in` : undefined}>
          {lv["net.tx_bps"] !== undefined && (
            <div className="mt-2 text-sm text-ink-muted">{formatRate(lv["net.tx_bps"])} out</div>
          )}
        </Kpi>
        <Kpi label="Disk activity now" value={wrV} unit={wrU ? `${wrU} written` : undefined}>
          {lv["disk.read_bps"] !== undefined && (
            <div className="mt-2 text-sm text-ink-muted">{formatRate(lv["disk.read_bps"])} read</div>
          )}
        </Kpi>
      </section>

      <Row className="xl:grid-cols-2">
        <Card title="CPU" icon={<Cpu />}>
          <LineChart label="CPU usage" series={cpu} {...common} percent format={formatPct} />
        </Card>
        <Card title="Memory" icon={<MemoryStick />}>
          <LineChart label="Memory usage" series={mem} {...common} percent format={formatPct} />
        </Card>
        <Card
          title="Disk space"
          icon={<HardDrive />}
          wash={full.length ? "warm" : undefined}
          actions={full[0] && <Badge tone="amber">{`${full[0].m} ${Math.round(full[0].pct)}% full`}</Badge>}
        >
          <LineChart label="Disk usage per filesystem" series={disk} {...common} percent format={formatPct} />
        </Card>
        <Card title="Network" icon={<Network />}>
          <LineChart label="Network traffic" series={net} {...common} format={formatRate} />
        </Card>
        <Card title="Disk activity" icon={<Server />}>
          <LineChart label="Disk input and output" series={io} {...common} format={formatRate} />
        </Card>
        <Card title="Load average" icon={<Gauge />}>
          <LineChart label="Load average" series={load} {...common} format={(v) => v.toFixed(v < 10 ? 2 : 0)} />
        </Card>
      </Row>
    </>
  );
}
