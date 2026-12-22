import {
  ArchiveRestore,
  ChevronRight,
  Cpu,
  Globe,
  Plus,
  RotateCw,
  Server,
  ShieldCheck,
  SquareTerminal,
  BellRing,
  History,
  Activity,
} from "lucide-react";
import { AreaChart, Dial, Spark } from "../charts";
import { Badge, Button, Card, Delta, IconButton, Insight, Kpi, Meter, PageHeader, Row, Td, Th, Tone } from "../ui";
import { sites } from "../data";

const load = [22, 19, 18, 24, 31, 28, 26, 35, 62, 48, 33, 29, 27, 25, 30, 34, 29, 26, 24, 27, 31, 28, 26, 35];

const attention: { tone: "red" | "amber" | "brand"; title: string; detail: string; when: string }[] = [
  { tone: "red", title: "HTTPS failed for blog.example", detail: "The domain does not point to this server yet.", when: "12 min ago" },
  { tone: "amber", title: "3 security updates are waiting", detail: "openssl, libssl3 and sudo", when: "Today" },
  { tone: "amber", title: "Certificate for shop.example expires in 9 days", detail: "Renewal failed twice. Check the DNS records.", when: "Yesterday" },
  { tone: "amber", title: "SSH still accepts passwords", detail: "Use keys only to block password guessing for good.", when: "3 days ago" },
  { tone: "brand", title: "Panel update 1.0.1 is ready", detail: "Installs tonight between 03:00 and 05:00.", when: "2 days ago" },
];
const bar = { red: "bg-red", amber: "bg-amber", brand: "bg-brand" };

const services = [
  { unit: "nginx", desc: "Web server", up: "9 days" },
  { unit: "php8.3-fpm", desc: "PHP 8.3", up: "9 days" },
  { unit: "mariadb", desc: "Database server", up: "9 days" },
  { unit: "redis-server", desc: "Object cache", up: "9 days" },
  { unit: "cron", desc: "Scheduled tasks", up: "9 days" },
  { unit: "fail2ban", desc: "Blocks password guessing", up: "9 days" },
  { unit: "skp-app-shop", desc: "Node.js app for shop.example", up: "3 hours" },
];

const activity: { tag: string; tone: Tone; text: string; who: string; when: string }[] = [
  { tag: "Backup", tone: "green", text: "Nightly backup finished: 8 websites, 2.1 GB", who: "Scheduled", when: "03:24" },
  { tag: "Website", tone: "brand", text: "Added shop.example (Node.js 22)", who: "priya@seekahost.example", when: "Yesterday" },
  { tag: "Security", tone: "violet", text: "Blocked 14 addresses guessing SSH passwords", who: "fail2ban", when: "Yesterday" },
  { tag: "Update", tone: "pink", text: "Installed PHP 8.3.14 security update", who: "Automatic", when: "2 days ago" },
  { tag: "Users", tone: "amber", text: "Invited arjun@seekahost.example as a developer", who: "priya@seekahost.example", when: "3 days ago" },
  { tag: "Website", tone: "brand", text: "Turned on HTTPS for docs.example", who: "priya@seekahost.example", when: "4 days ago" },
  { tag: "Backup", tone: "green", text: "Restored crm.example from Sunday's backup", who: "arjun@seekahost.example", when: "5 days ago" },
];

export default function Overview() {
  return (
    <>
      <PageHeader
        title="Overview"
        subtitle="web-lon-1 on Ubuntu 24.04.3 LTS, running for 9 days and 4 hours"
        actions={
          <>
            <IconButton label="Server terminal">
              <SquareTerminal size={18} />
            </IconButton>
            <IconButton label="2 active alerts" badge={2}>
              <BellRing size={18} />
            </IconButton>
            <Button icon={<Plus size={16} />}>Add website</Button>
          </>
        }
      />

      <div className="grid grid-cols-2 gap-6 xl:grid-cols-4">
        <Kpi label="CPU load" value="0.42" unit="of 2 cores" delta={<Delta value="-8%" note="vs 1 h ago" />}>
          <div className="mt-3">
            <Meter value={21} />
          </div>
        </Kpi>
        <Kpi label="Memory" value="35%" delta={<Delta value="+3%" tone="amber" note="vs 1 h ago" />}>
          <div className="mt-3">
            <Meter value={35} tone="violet" />
          </div>
        </Kpi>
        <Kpi label="Disk" value="29" unit="of 80 GB" delta={<Delta value="+0.4 GB" tone="grey" note="this week" />}>
          <div className="mt-3">
            <Meter value={36} tone="amber" />
          </div>
        </Kpi>
        <Kpi label="Visitors today" value="12,480" delta={<Delta value="+12%" note="vs yesterday" />}>
          <div className="mt-2">
            <Spark values={[8, 9, 7, 11, 12, 10, 14, 13, 15]} />
          </div>
        </Kpi>
      </div>

      {/* The chart sets the height; the to-do list fits it and scrolls. */}
      <Row className="xl:grid-cols-12">
        <Card
          title="Server load"
          icon={<Cpu />}
          className="xl:col-span-8"
          actions={
            <div className="flex rounded-full bg-surface-muted p-0.5 text-xs font-medium ring-1 ring-inset ring-line">
              {["1 hour", "24 hours", "7 days"].map((r) => (
                <span key={r} className={`whitespace-nowrap rounded-full px-3 py-1 ${r === "24 hours" ? "bg-surface text-ink shadow-card ring-1 ring-line" : "text-ink-muted"}`}>
                  {r}
                </span>
              ))}
            </div>
          }
        >
          <div className="grid grid-cols-3 gap-y-4 sm:grid-cols-5">
            {[
              ["CPU", "18%"],
              ["Memory", "35%"],
              ["Disk", "36%"],
              ["Network in", "1.2 MB/s"],
              ["Network out", "340 KB/s"],
            ].map(([k, v]) => (
              <div key={k}>
                <div className="text-xs text-ink-faint">{k}</div>
                <div className="mt-0.5 text-lg font-semibold tabular-nums">{v}</div>
              </div>
            ))}
          </div>
          <div className="mt-5">
            <AreaChart
              values={load}
              height={250}
              labels={["Yesterday 16:00", "20:00", "00:00", "04:00", "08:00", "12:00", "Now"]}
              marker={{ index: 8, text: "62% at 03:10" }}
            />
          </div>
          <div className="mt-5">
            <Insight action={<Button size="sm" icon={<Activity size={14} />}>Open monitoring</Button>}>
              CPU peaked at 62% at 03:10, while the nightly backup was running. It is back to normal.
            </Insight>
          </div>
        </Card>

        <Card title="Needs attention" icon={<BellRing />} follow className="xl:col-span-4" actions={<Badge tone="red">4</Badge>}>
          <ul className="-mx-2 space-y-1">
            {attention.map((a) => (
              <li key={a.title}>
                <button className="flex w-full gap-3 rounded-xl px-2 py-3 text-left hover:bg-surface-muted">
                  <span className={`w-[3px] shrink-0 self-stretch rounded-full ${bar[a.tone]}`} />
                  <span className="min-w-0 flex-1">
                    <span className="block text-sm font-medium text-ink">{a.title}</span>
                    <span className="mt-1 block text-xs text-ink-muted">{a.detail}</span>
                    <span className="mt-1.5 block text-2xs text-ink-faint">{a.when}</span>
                  </span>
                  <ChevronRight size={16} className="mt-0.5 shrink-0 text-ink-faint" />
                </button>
              </li>
            ))}
          </ul>
        </Card>
      </Row>

      {/* Protection sets the height; services and activity fit it and scroll. */}
      <Row className="xl:grid-cols-3">
        <Card title="Services" icon={<Server />} follow actions={<Badge tone="green" dot>7 of 7 running</Badge>}>
          <ul className="divide-y divide-line">
            {services.map((s) => (
              <li key={s.unit} className="flex items-center gap-3 py-3">
                <span className="h-2 w-2 shrink-0 rounded-full bg-green ring-4 ring-green-soft" />
                <div className="min-w-0 flex-1">
                  <div className="truncate text-sm font-medium">{s.unit}</div>
                  <div className="truncate text-xs text-ink-muted">
                    {s.desc}, up {s.up}
                  </div>
                </div>
                <button className="rounded-full p-1.5 text-ink-faint hover:bg-surface-muted hover:text-ink" aria-label={`Restart ${s.unit}`}>
                  <RotateCw size={15} />
                </button>
              </li>
            ))}
          </ul>
        </Card>

        <Card title="Protection" icon={<ShieldCheck />}>
          <Dial value={86} label="Security score" />
          <div className="mt-5 grid grid-cols-2 gap-x-4 gap-y-4">
            {[
              ["bg-brand", "Firewall", "On, 4 ports open"],
              ["bg-green", "Blocked today", "14 addresses"],
              ["bg-violet", "Malware scan", "Clean, 2 h ago"],
              ["bg-amber", "SSH login", "Passwords allowed"],
            ].map(([c, k, v]) => (
              <div key={k} className="flex gap-2">
                <span className={`mt-1.5 h-2 w-2 shrink-0 rounded-full ${c}`} />
                <div className="min-w-0">
                  <div className="text-sm font-medium">{k}</div>
                  <div className="truncate text-xs text-ink-muted">{v}</div>
                </div>
              </div>
            ))}
          </div>
          <div className="mt-5">
            <Insight>Turn off SSH passwords to reach 94.</Insight>
          </div>
        </Card>

        <Card title="Recent activity" icon={<History />} follow>
          <ul className="space-y-5">
            {activity.map((a) => (
              <li key={a.text}>
                <div className="flex items-center justify-between gap-2">
                  <Badge tone={a.tone}>{a.tag}</Badge>
                  <span className="text-2xs text-ink-faint">{a.when}</span>
                </div>
                <div className="mt-2 text-sm font-medium">{a.text}</div>
                <div className="truncate text-xs text-ink-muted">{a.who}</div>
              </li>
            ))}
          </ul>
        </Card>
      </Row>

      {/* The table sets the height; the backup list fits it and scrolls. */}
      <Row className="xl:grid-cols-12">
        <Card title="Busiest websites" icon={<Globe />} className="xl:col-span-8" actions={<Button variant="ghost" size="sm">See all 8</Button>}>
          <div className="overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>Website</Th>
                  <Th>Type</Th>
                  <Th>Status</Th>
                  <Th right>Visitors today</Th>
                  <Th>Last 7 days</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {sites.slice(0, 5).map((s) => (
                  <tr key={s.domain}>
                    <Td className="font-medium">{s.domain}</Td>
                    <Td>
                      <span className="text-ink-muted">{s.type}</span>
                    </Td>
                    <Td>
                      <Badge tone={s.statusTone} dot>
                        {s.status}
                      </Badge>
                    </Td>
                    <Td right className="tabular-nums">
                      {s.visitors}
                    </Td>
                    <Td>
                      <Spark values={s.trend} color={s.statusTone === "red" ? "amber" : "brand"} />
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
        <Card title="Backups" icon={<ArchiveRestore />} follow className="xl:col-span-4" actions={<Badge tone="green">On schedule</Badge>}>
          <div className="rounded-xl bg-surface-muted p-4 ring-1 ring-inset ring-line">
            <div className="text-xs text-ink-muted">Next backup</div>
            <div className="mt-1 text-md font-semibold">Tonight at 03:00</div>
            <div className="text-xs text-ink-muted">Nightly plan to Backblaze B2, keeps 7 days</div>
          </div>
          <ul className="mt-2 divide-y divide-line">
            {[
              ["Today 03:24", "2.1 GB", "Done"],
              ["Yesterday 03:22", "2.1 GB", "Done"],
              ["Mon 03:31", "2.0 GB", "Done"],
              ["Sun 03:19", "1.9 GB", "Done"],
              ["Sat 03:20", "1.9 GB", "Done"],
              ["Fri 03:26", "1.9 GB", "Done"],
            ].map(([when, size, st]) => (
              <li key={when} className="flex items-center justify-between py-3 text-sm">
                <span>{when}</span>
                <span className="text-ink-muted tabular-nums">{size}</span>
                <Badge tone="green">{st}</Badge>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
