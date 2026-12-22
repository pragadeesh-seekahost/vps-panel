import {
  ArchiveRestore,
  BarChart3,
  Clock,
  CornerUpRight,
  Database,
  Folder,
  HardDrive,
  KeyRound,
  LayoutGrid,
  SquareTerminal,
  Boxes,
  ChevronLeft,
  ExternalLink,
  Lock,
  Settings2,
  Users,
} from "lucide-react";
import { AreaChart } from "../charts";
import { Badge, Button, Card, Delta, Insight, Kpi, Meter, Row, SectionTabs, TabStyle } from "../ui";

const tabs = [
  { label: "Overview" },
  { label: "WordPress" },
  { label: "Stats" },
  { label: "Disk usage" },
  { label: "Files" },
  { label: "Databases", count: 1 },
  { label: "Redirects", count: 3 },
  { label: "Cron jobs", count: 2 },
  { label: "SSH & SFTP" },
  { label: "Terminal" },
  { label: "Backups" },
];

const tabIcons = [
  <LayoutGrid key="o" />,
  <Boxes key="w" />,
  <BarChart3 key="s" />,
  <HardDrive key="d" />,
  <Folder key="f" />,
  <Database key="db" />,
  <CornerUpRight key="r" />,
  <Clock key="c" />,
  <KeyRound key="k" />,
  <SquareTerminal key="t" />,
  <ArchiveRestore key="b" />,
];

function Toggle({ on }: { on: boolean }) {
  return (
    <span className={`flex h-5 w-9 items-center rounded-full p-0.5 ${on ? "bg-brand" : "bg-line-strong"}`}>
      <span className={`h-4 w-4 rounded-full bg-white shadow-sm ${on ? "translate-x-4" : ""}`} />
    </span>
  );
}

function Field({ k, v, action }: { k: string; v: React.ReactNode; action?: string }) {
  return (
    <div className="flex items-center justify-between gap-3 py-3">
      <dt className="text-sm text-ink-muted">{k}</dt>
      <dd className="flex min-w-0 items-center gap-2 text-sm font-medium">
        <span className="truncate">{v}</span>
        {action && <button className="text-xs font-medium text-brand hover:underline">{action}</button>}
      </dd>
    </div>
  );
}

/** The site's header card: who it is, what to do, and its sections. */
export function SiteHeader({ look = "underline", icons = false }: { look?: TabStyle; icons?: boolean }) {
  return (
    <section className="rounded-card border border-line bg-surface shadow-card">
      <div className="flex flex-wrap items-center justify-between gap-6 p-6">
        <div className="flex min-w-0 items-center gap-4">
          <span className="flex h-14 w-14 shrink-0 items-center justify-center rounded-2xl bg-brand-soft text-lg font-semibold text-brand-strong">W</span>
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-3">
              <h1 className="truncate text-xl font-semibold">seekahost-demo.example</h1>
              <Badge tone="green" dot>
                Running
              </Badge>
            </div>
            <p className="mt-1 text-sm text-ink-muted">WordPress on PHP 8.3, created 8 October 2026</p>
          </div>
        </div>
        <div className="flex flex-wrap gap-3">
          <Button variant="secondary" icon={<ExternalLink size={16} />}>
            Visit website
          </Button>
          <Button variant="secondary" icon={<Boxes size={16} />}>
            WordPress admin
          </Button>
          <Button icon={<ArchiveRestore size={16} />}>Back up now</Button>
        </div>
      </div>
      <SectionTabs items={icons ? tabs.map((t, i) => ({ ...t, icon: tabIcons[i] })) : tabs} current="Overview" look={look} />
    </section>
  );
}

export default function Website() {
  return (
    <>
      <a href="#websites" className="mb-5 inline-flex items-center gap-1 text-sm text-ink-muted hover:text-ink">
        <ChevronLeft size={16} /> Websites
      </a>

      <SiteHeader />

      <div className="mt-8 grid grid-cols-2 gap-6 xl:grid-cols-4">
        <Kpi label="Visitors today" value="5,912" delta={<Delta value="+9%" note="vs last Tue" />} />
        <Kpi label="Page views today" value="18,340" delta={<Delta value="+4%" note="vs last Tue" />} />
        <Kpi label="Data sent today" value="1.9" unit="GB" delta={<Delta value="-2%" tone="grey" note="vs last Tue" />} />
        <Kpi label="Disk used" value="4.2" unit="GB" delta={<span className="text-xs text-ink-faint">files 3.6, database 0.6</span>}>
          <div className="mt-3">
            <Meter value={42} tone="amber" />
          </div>
        </Kpi>
      </div>

      <Row className="xl:grid-cols-12">
        <Card title="Visitors" icon={<Users />} className="xl:col-span-8">
          <AreaChart
            values={[3900, 4200, 4100, 4800, 5200, 4900, 5600, 5300, 5800, 5400, 6100, 5912]}
            max={8000}
            unit=""
            height={226}
            labels={["12 Dec", "14 Dec", "16 Dec", "18 Dec", "20 Dec", "Today"]}
            marker={{ index: 10, text: "6,100 on Sunday" }}
          />
          <div className="mt-5">
            <Insight>Visitors grew 24% over the last 12 days. Most arrive between 19:00 and 22:00.</Insight>
          </div>
        </Card>
        <Card title="Details" icon={<Settings2 />} follow className="xl:col-span-4">
          <dl className="divide-y divide-line">
            <Field k="Domain" v="seekahost-demo.example" />
            <Field k="Also answers to" v="www (redirects)" action="Change" />
            <Field k="Web folder" v="/public_html" />
            <Field k="PHP version" v="8.3" action="Change" />
            <Field k="System user" v="s_seekahost_demo" />
            <Field k="Server address" v="203.0.113.10" />
            <Field k="Staging copy" v="staging.seekahost-demo.example" />
          </dl>
        </Card>
      </Row>

      {/* WordPress sets the height; HTTPS and backups fit it. */}
      <Row className="xl:grid-cols-3">
        <Card title="HTTPS" icon={<Lock />} follow actions={<Badge tone="green">Valid</Badge>}>
          <div className="rounded-xl bg-green-soft/60 px-4 py-3 text-sm">
            <div className="font-medium text-green">Let's Encrypt certificate</div>
            <div className="mt-0.5 text-xs text-ink-muted">Valid until 14 March 2027. Renews by itself 30 days before.</div>
          </div>
          <div className="mt-2 divide-y divide-line">
            <div className="flex items-center justify-between py-3 text-sm">
              Always use HTTPS <Toggle on />
            </div>
            <div className="flex items-center justify-between py-3 text-sm">
              Covers www too <Toggle on />
            </div>
          </div>
        </Card>
        <Card title="WordPress" icon={<Boxes />} actions={<Badge tone="amber">2 updates</Badge>}>
          <dl className="divide-y divide-line">
            <Field k="Version" v="6.9.1" />
            <Field k="Plugins" v="14, 2 need updates" action="Update" />
            <Field k="Theme" v="Astra 4.8" />
            <Field k="Cache" v="Redis, on" />
          </dl>
        </Card>
        <Card title="Recent backups" icon={<ArchiveRestore />} follow>
          <ul className="divide-y divide-line">
            {[
              ["Today 03:24", "412 MB"],
              ["Yesterday 03:22", "410 MB"],
              ["Mon 03:31", "409 MB"],
              ["Sun 03:19", "405 MB"],
              ["Sat 03:20", "404 MB"],
              ["Fri 03:26", "401 MB"],
            ].map(([when, size]) => (
              <li key={when} className="flex items-center justify-between py-3 text-sm">
                <span>{when}</span>
                <span className="text-ink-muted tabular-nums">{size}</span>
                <button className="text-xs font-medium text-brand hover:underline">Restore</button>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
