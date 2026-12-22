import { BellRing, CheckCircle2, Hash, ListChecks, Mail, Plus, Send, Siren } from "lucide-react";
import { Badge, Button, Card, PageHeader, Row, Td, Th, Toggle } from "../ui";

const active = [
  {
    rule: "Disk almost full",
    subject: "Boot partition (/boot) is 87% full, above 85%",
    since: "Started 2 hours ago",
    tone: "amber" as const,
  },
  {
    rule: "Running out of inodes",
    subject: "Main disk (/) has used 91% of its inodes, above 90%",
    since: "Started 40 minutes ago",
    tone: "amber" as const,
  },
];

const resolved = [
  { rule: "Service stopped", subject: "redis-server", when: "Today 13:55", lasted: "3 min" },
  { rule: "High memory usage", subject: "Memory at 93%", when: "Mon 21:12", lasted: "8 min" },
  { rule: "High CPU usage", subject: "CPU at 96%", when: "Sun 03:04", lasted: "12 min" },
  { rule: "Disk almost full", subject: "Main disk (/) at 86%", when: "2 Dec", lasted: "1 day" },
];

const rules = [
  { name: "High CPU usage", threshold: "90", minutes: "10", severity: "Warning", on: true },
  { name: "High memory usage", threshold: "90", minutes: "5", severity: "Warning", on: true },
  { name: "Swap heavily used", threshold: "80", minutes: "10", severity: "Warning", on: true },
  { name: "Disk almost full", threshold: "85", minutes: "0", severity: "Warning", on: true },
  { name: "Disk full", threshold: "95", minutes: "0", severity: "Critical", on: true },
  { name: "Running out of inodes", threshold: "90", minutes: "0", severity: "Warning", on: true },
  { name: "Service stopped", threshold: "", minutes: "2", severity: "Critical", on: true },
];

const channels = [
  { icon: <Mail size={16} />, kind: "Email", name: "priya@seekahost.example", on: true },
  { icon: <Send size={16} />, kind: "Telegram", name: "SeekaDock alerts", on: true },
  { icon: <Hash size={16} />, kind: "Slack", name: "#servers", on: false },
];

/** A small bordered number box with its unit, as in the rule editor. */
function Num({ value, unit }: { value: string; unit: string }) {
  return (
    <span className="inline-flex h-8 items-center gap-1.5 rounded-control border-card border-edge px-2.5 text-sm tabular-nums">
      {value}
      <span className="text-ink-faint">{unit}</span>
    </span>
  );
}

export default function Alerts() {
  return (
    <>
      <PageHeader
        title="Alerts"
        subtitle="Checked every 30 seconds"
        actions={<Button icon={<Plus size={16} />}>Add channel</Button>}
      />
      <Card title="Active alerts" icon={<Siren />} actions={<Badge tone="amber">2</Badge>}>
        <ul className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {active.map((a) => (
            <li
              key={a.rule}
              className="flex gap-4 rounded-xl border-card border-amber/25 bg-gradient-to-br from-amber-soft/70 via-surface to-surface p-4"
            >
              <span className="w-[3px] shrink-0 rounded-full bg-amber" />
              <div className="min-w-0 flex-1">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="text-md font-medium">{a.rule}</span>
                  <Badge tone="amber">Warning</Badge>
                </div>
                <p className="mt-1 text-sm text-ink-muted">{a.subject}</p>
                <p className="mt-2 text-xs text-ink-faint">{a.since}</p>
              </div>
            </li>
          ))}
        </ul>
      </Card>
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Alert rules" icon={<ListChecks />}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>Rule</Th>
                  <Th>Alert when</Th>
                  <Th>Severity</Th>
                  <Th right>On</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {rules.map((r) => (
                  <tr key={r.name}>
                    <Td className="font-medium">{r.name}</Td>
                    <Td className="py-3">
                      <span className="inline-flex items-center gap-2 text-ink-muted">
                        {r.threshold ? (
                          <>
                            <span>Above</span>
                            <Num value={r.threshold} unit="%" />
                          </>
                        ) : (
                          <span>A service stops</span>
                        )}
                        {r.minutes !== "0" ? (
                          <>
                            <span>for</span>
                            <Num value={r.minutes} unit="min" />
                          </>
                        ) : (
                          <span>at once</span>
                        )}
                      </span>
                    </Td>
                    <Td>
                      <Badge tone={r.severity === "Critical" ? "red" : "amber"}>{r.severity}</Badge>
                    </Td>
                    <Td right>
                      <span className="inline-flex">
                        <Toggle on={r.on} label={r.name} />
                      </span>
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
        <div className="flex flex-col gap-6 xl:col-span-4">
          <Card title="Send alerts to" icon={<BellRing />}>
            <ul className="divide-y divide-line">
              {channels.map((c) => (
                <li key={c.kind} className="flex items-center gap-3 py-3.5 first:pt-0 last:pb-0">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand-soft text-brand-strong">
                    {c.icon}
                  </span>
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-sm font-medium">{c.name}</div>
                    <div className="text-xs text-ink-faint">{c.kind}</div>
                  </div>
                  <button className="text-xs font-medium text-brand hover:underline">Send test</button>
                  <Toggle on={c.on} label={`${c.kind} on`} />
                </li>
              ))}
            </ul>
          </Card>
          <Card className="xl:flex-1" follow title="Recently resolved" icon={<CheckCircle2 />}>
            <ul className="divide-y divide-line">
              {resolved.map((r) => (
                <li key={r.rule + r.when} className="flex items-start justify-between gap-4 py-3 first:pt-0">
                  <div className="min-w-0">
                    <div className="text-sm font-medium">{r.rule}</div>
                    <div className="text-sm text-ink-muted">{r.subject}</div>
                  </div>
                  <div className="shrink-0 text-right">
                    <div className="text-sm text-ink-muted">{r.when}</div>
                    <div className="text-xs text-ink-faint">lasted {r.lasted}</div>
                  </div>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </Row>
    </>
  );
}
