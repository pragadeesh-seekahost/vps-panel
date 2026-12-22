import { Cpu, Gauge, HardDrive, MemoryStick, Network, Server } from "lucide-react";
import { LineChart, Line } from "../charts";
import { Badge, Card, Kpi, Meter, PageHeader, Row, SegmentBar } from "../ui";

const axis = ["16:00", "20:00", "00:00", "04:00", "08:00", "12:00", "Now"];

/** A day of samples, one per hour, shaped like a real small server: quiet nights, a backup spike at 03:00. */
const cpu = [22, 19, 18, 24, 31, 28, 26, 35, 62, 48, 33, 29, 27, 25, 30, 34, 29, 26, 24, 27, 31, 28, 26, 18];
const iowait = [2, 2, 1, 2, 3, 3, 2, 4, 14, 9, 3, 2, 2, 2, 3, 3, 2, 2, 2, 2, 3, 2, 2, 1];
const steal = [1, 1, 1, 1, 1, 1, 1, 1, 2, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1, 1];
const mem = [33, 33, 34, 34, 35, 35, 35, 36, 41, 38, 35, 34, 34, 34, 35, 35, 35, 35, 34, 35, 35, 35, 35, 35];
const swap = [4, 4, 4, 4, 4, 4, 4, 4, 6, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5];
const diskRoot = [35, 35, 35, 35, 35, 35, 35, 35, 37, 36, 36, 36, 36, 36, 36, 36, 36, 36, 36, 36, 36, 36, 36, 36];
const diskBoot = [84, 84, 84, 84, 84, 84, 84, 84, 87, 87, 87, 87, 87, 87, 87, 87, 87, 87, 87, 87, 87, 87, 87, 87];
const netIn = [
  1.6, 1.2, 1.1, 1.4, 2.2, 2.0, 1.8, 2.6, 3.1, 2.4, 1.9, 1.5, 1.4, 1.2, 1.6, 2.1, 2.4, 2.6, 2.3, 2.7, 3.0, 2.8, 2.6,
  2.4,
];
const netOut = [
  0.3, 0.2, 0.2, 0.3, 0.4, 0.4, 0.3, 0.5, 4.2, 2.8, 0.4, 0.3, 0.3, 0.2, 0.3, 0.4, 0.4, 0.5, 0.4, 0.5, 0.5, 0.4, 0.4,
  0.4,
];
const read = [
  0.4, 0.3, 0.3, 0.4, 0.6, 0.5, 0.5, 0.8, 6.8, 4.1, 0.6, 0.4, 0.4, 0.3, 0.4, 0.5, 0.5, 0.6, 0.5, 0.6, 0.6, 0.5, 0.5,
  0.4,
];
const write = [
  0.9, 0.7, 0.7, 0.8, 1.2, 1.1, 1.0, 1.4, 5.2, 3.3, 1.2, 0.9, 0.9, 0.8, 0.9, 1.1, 1.1, 1.2, 1.1, 1.2, 1.3, 1.2, 1.1,
  1.1,
];
const load1 = [
  0.42, 0.36, 0.33, 0.48, 0.66, 0.58, 0.52, 0.74, 1.64, 1.12, 0.7, 0.6, 0.55, 0.5, 0.61, 0.72, 0.6, 0.54, 0.5, 0.56,
  0.66, 0.58, 0.54, 0.42,
];
const load5 = load1.map((v, i) => +((v + (load1[i - 1] ?? v) + (load1[i - 2] ?? v)) / 3).toFixed(2));
const load15 = load5.map(
  (v, i) => +((v + (load5[i - 1] ?? v) + (load5[i - 2] ?? v) + (load5[i - 3] ?? v)) / 4).toFixed(2),
);

const mb = (v: number) => (v === 0 ? "0" : `${v.toFixed(v < 1 ? 1 : 0)} MB/s`);

const charts: {
  title: string;
  icon: JSX.Element;
  lines: Line[];
  max: number;
  format?: (v: number) => string;
  wash?: "warm";
  note?: JSX.Element;
}[] = [
  {
    title: "CPU",
    icon: <Cpu />,
    max: 100,
    lines: [
      { label: "In use", color: "brand", values: cpu },
      { label: "Waiting for disk", color: "amber", values: iowait },
      { label: "Taken by the host", color: "red", values: steal },
    ],
  },
  {
    title: "Memory",
    icon: <MemoryStick />,
    max: 100,
    lines: [
      { label: "Memory", color: "violet", values: mem },
      { label: "Swap", color: "amber", values: swap },
    ],
  },
  {
    title: "Disk space",
    icon: <HardDrive />,
    max: 100,
    wash: "warm",
    note: <Badge tone="amber">/boot 87% full</Badge>,
    lines: [
      { label: "Main disk (/)", color: "brand", values: diskRoot },
      { label: "Boot partition (/boot)", color: "amber", values: diskBoot },
    ],
  },
  {
    title: "Network",
    icon: <Network />,
    max: 5,
    format: mb,
    lines: [
      { label: "In", color: "brand", values: netIn },
      { label: "Out", color: "green", values: netOut },
    ],
  },
  {
    title: "Disk activity",
    icon: <Server />,
    max: 8,
    format: mb,
    lines: [
      { label: "Read", color: "brand", values: read },
      { label: "Written", color: "amber", values: write },
    ],
  },
  {
    title: "Load average",
    icon: <Gauge />,
    max: 2,
    format: (v) => v.toFixed(1),
    lines: [
      { label: "1 minute", color: "brand", values: load1 },
      { label: "5 minutes", color: "green", values: load5 },
      { label: "15 minutes", color: "ink-faint", values: load15 },
    ],
  },
];

export default function Monitoring() {
  return (
    <>
      <PageHeader title="Monitoring" subtitle="web-lon-1, 2 cores, 4 GB memory, 80 GB disk" />
      <SegmentBar
        label="Time range"
        current="24 hours"
        items={[
          { label: "1 hour" },
          { label: "6 hours" },
          { label: "24 hours" },
          { label: "7 days" },
          { label: "30 days" },
          { label: "1 year" },
        ]}
        trailing={
          <Badge tone="green" dot>
            Live
          </Badge>
        }
      />
      <div className="mt-6 grid grid-cols-1 gap-6 sm:grid-cols-2 xl:grid-cols-4">
        <Kpi label="CPU now" value="18" unit="%">
          <div className="mt-4">
            <Meter value={18} />
          </div>
        </Kpi>
        <Kpi label="Memory now" value="1.4" unit="of 4 GB">
          <div className="mt-4">
            <Meter value={35} tone="violet" />
          </div>
        </Kpi>
        <Kpi label="Network now" value="2.4" unit="MB/s in">
          <div className="mt-2 text-sm text-ink-muted">0.4 MB/s out</div>
        </Kpi>
        <Kpi label="Disk activity now" value="1.1" unit="MB/s written">
          <div className="mt-2 text-sm text-ink-muted">0.4 MB/s read</div>
        </Kpi>
      </div>
      <Row className="xl:grid-cols-2">
        {charts.map((c) => (
          <Card key={c.title} title={c.title} icon={c.icon} wash={c.wash} actions={c.note}>
            <LineChart lines={c.lines} max={c.max} labels={axis} format={c.format} />
          </Card>
        ))}
      </Row>
    </>
  );
}
