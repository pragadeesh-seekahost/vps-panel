import {
  ArchiveRestore,
  BarChart3,
  Boxes,
  ChevronLeft,
  Clock,
  CornerUpRight,
  Database,
  ExternalLink,
  FolderIcon,
  HardDrive,
  KeyRound,
  LayoutGrid,
  Lock,
  Settings2,
  SquareTerminal,
  Users,
} from "lucide-react";
import { AreaChart } from "../charts";
import { Badge, Button, Card, Delta, Insight, Kpi, Meter, Tabs } from "../ui";

const tabs = [
  { label: "Overview", icon: <LayoutGrid size={15} /> },
  { label: "WordPress", icon: <Boxes size={15} /> },
  { label: "Stats", icon: <BarChart3 size={15} /> },
  { label: "Disk usage", icon: <HardDrive size={15} /> },
  { label: "Files", icon: <FolderIcon size={15} /> },
  { label: "Databases", icon: <Database size={15} />, count: 1 },
  { label: "Redirects", icon: <CornerUpRight size={15} />, count: 3 },
  { label: "Cron jobs", icon: <Clock size={15} />, count: 2 },
  { label: "SSH & SFTP", icon: <KeyRound size={15} /> },
  { label: "Terminal", icon: <SquareTerminal size={15} /> },
  { label: "Backups", icon: <ArchiveRestore size={15} /> },
];

function Toggle({ on }: { on: boolean }) {
  return (
    <span className={`flex h-5 w-9 items-center rounded-full p-0.5 ${on ? "bg-brand" : "bg-line-strong"}`}>
      <span className={`h-4 w-4 rounded-full bg-white shadow ${on ? "translate-x-4" : ""}`} />
    </span>
  );
}

function Row({ k, v, action }: { k: string; v: React.ReactNode; action?: string }) {
  return (
    <div className="flex items-center justify-between gap-3 py-2.5">
      <dt className="text-sm text-ink-muted">{k}</dt>
      <dd className="flex min-w-0 items-center gap-2 text-sm font-medium">
        <span className="truncate">{v}</span>
        {action && <button className="text-xs font-medium text-brand hover:underline">{action}</button>}
      </dd>
    </div>
  );
}

export default function Website() {
  return (
    <>
      <a href="#websites" className="mb-3 inline-flex items-center gap-1 text-sm text-ink-muted hover:text-ink">
        <ChevronLeft size={16} /> Websites
      </a>
      <div className="mb-5 flex flex-wrap items-start justify-between gap-4">
        <div className="flex items-center gap-4">
          <span className="flex h-12 w-12 items-center justify-center rounded-2xl bg-brand-soft text-md font-semibold text-brand-strong">W</span>
          <div>
            <div className="flex flex-wrap items-center gap-2">
              <h1 className="text-xl font-semibold">seekahost-demo.example</h1>
              <Badge tone="green" dot>
                Running
              </Badge>
            </div>
            <p className="mt-0.5 text-sm text-ink-muted">WordPress on PHP 8.3, created 8 October 2026</p>
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="secondary" icon={<ExternalLink size={16} />}>
            Visit website
          </Button>
          <Button variant="secondary" icon={<Boxes size={16} />}>
            WordPress admin
          </Button>
          <Button icon={<ArchiveRestore size={16} />}>Back up now</Button>
        </div>
      </div>
      <Tabs items={tabs} current="Overview" />

      <div className="grid grid-cols-2 gap-4 xl:grid-cols-4">
        <Kpi label="Visitors today" value="5,912" delta={<Delta value="+9%" note="vs last Tue" />} />
        <Kpi label="Page views today" value="18,340" delta={<Delta value="+4%" note="vs last Tue" />} />
        <Kpi label="Data sent today" value="1.9" unit="GB" delta={<Delta value="-2%" tone="grey" note="vs last Tue" />} />
        <Kpi label="Disk used" value="4.2" unit="GB" delta={<span className="text-xs text-ink-faint">files 3.6, database 0.6</span>}>
          <div className="mt-3">
            <Meter value={42} tone="amber" />
          </div>
        </Kpi>
      </div>

      <div className="mt-4 grid grid-cols-1 gap-4 xl:h-[384px] xl:grid-cols-12">
        <Card title="Visitors" icon={<Users />} fill className="xl:col-span-8">
          <AreaChart
            values={[3900, 4200, 4100, 4800, 5200, 4900, 5600, 5300, 5800, 5400, 6100, 5912]}
            max={8000}
            unit=""
            height={292}
            labels={["12 Dec", "14 Dec", "16 Dec", "18 Dec", "20 Dec", "Today"]}
            marker={{ index: 10, text: "6,100 on Sunday" }}
          />
          <div className="mt-3">
            <Insight>Visitors grew 24% over the last 12 days. Most arrive between 19:00 and 22:00.</Insight>
          </div>
        </Card>
        <Card title="Details" icon={<Settings2 />} fill className="xl:col-span-4">
          <dl className="divide-y divide-line">
            <Row k="Domain" v="seekahost-demo.example" />
            <Row k="Also answers to" v="www (redirects)" action="Change" />
            <Row k="Web folder" v="/public_html" />
            <Row k="PHP version" v="8.3" action="Change" />
            <Row k="System user" v="s_seekahost_demo" />
            <Row k="Server address" v="203.0.113.10" />
            <Row k="Staging copy" v="staging.seekahost-demo.example" />
          </dl>
        </Card>
      </div>

      <div className="mt-4 grid grid-cols-1 gap-4 lg:grid-cols-3 xl:h-[244px]">
        <Card title="HTTPS" icon={<Lock />} fill actions={<Badge tone="green">Valid</Badge>}>
          <div className="rounded-xl bg-green-soft/60 px-3 py-2.5 text-sm">
            <div className="font-medium text-green">Let's Encrypt certificate</div>
            <div className="text-xs text-ink-muted">Valid until 14 March 2027. Renews by itself 30 days before.</div>
          </div>
          <div className="mt-3 divide-y divide-line">
            <div className="flex items-center justify-between py-2.5 text-sm">
              Always use HTTPS <Toggle on />
            </div>
            <div className="flex items-center justify-between py-2.5 text-sm">
              Covers www too <Toggle on />
            </div>
          </div>
        </Card>
        <Card title="WordPress" icon={<Boxes />} fill actions={<Badge tone="amber">2 updates</Badge>}>
          <dl className="divide-y divide-line">
            <Row k="Version" v="6.9.1" />
            <Row k="Plugins" v="14, 2 need updates" action="Update" />
            <Row k="Theme" v="Astra 4.8" />
            <Row k="Cache" v="Redis, on" />
          </dl>
        </Card>
        <Card title="Recent backups" icon={<ArchiveRestore />} fill>
          <ul className="divide-y divide-line">
            {[
              ["Today 03:24", "412 MB"],
              ["Yesterday 03:22", "410 MB"],
              ["Mon 03:31", "409 MB"],
              ["Sun 03:19", "405 MB"],
            ].map(([when, size]) => (
              <li key={when} className="flex items-center justify-between py-2.5 text-sm">
                <span>{when}</span>
                <span className="text-ink-muted tabular-nums">{size}</span>
                <button className="text-xs font-medium text-brand hover:underline">Restore</button>
              </li>
            ))}
          </ul>
        </Card>
      </div>
    </>
  );
}
