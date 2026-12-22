import { Clock, Plus, ScrollText } from "lucide-react";
import { Badge, Button, Card, Choice, Input, Row, Toggle } from "../../ui";
import { SiteTop } from "./common";

const jobs = [
  {
    name: "WordPress cron",
    command: "php wp-cron.php",
    when: "Every 15 minutes",
    next: "next in 6 min",
    on: true,
  },
  {
    name: "Weekly report",
    command: "php scripts/weekly-report.php",
    when: "Weekly (Mon 03:00)",
    next: "next in 6 days",
    on: true,
  },
];

const output = [
  "Orders this week: 412",
  "Revenue: £18,240",
  "Top product: Linen shirt (96 sold)",
  "Report sent to shop@seekahost-demo.example",
];

export default function Cron() {
  return (
    <>
      <SiteTop current="Cron jobs" />

      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="Cron jobs" icon={<Clock />} actions={<Button size="sm">New job</Button>}>
          <ul className="divide-y divide-line">
            {jobs.map((j) => (
              <li key={j.name} className="flex flex-wrap items-center justify-between gap-4 py-4">
                <div className="min-w-0">
                  <div className="text-sm font-medium">{j.name}</div>
                  <div className="mt-0.5 truncate font-mono text-[13px] text-ink-muted">{j.command}</div>
                  <div className="mt-1 text-sm text-ink-muted">
                    {j.when}, {j.next}
                  </div>
                </div>
                <div className="flex items-center gap-4">
                  <Toggle on={j.on} label="On" />
                  <Button size="sm" variant="secondary">
                    Run now
                  </Button>
                  <button className="text-xs font-medium text-brand hover:underline">Edit</button>
                </div>
              </li>
            ))}
          </ul>
        </Card>
        <Card
          className="xl:col-span-5"
          follow
          wash="brand"
          bodyClass="flex flex-col"
          title="Last run of Weekly report"
          icon={<ScrollText />}
          actions={<Badge tone="green">Finished</Badge>}
        >
          <div className="text-sm text-ink-muted">Monday 03:00, took 2.1 s</div>
          <pre className="mt-3 min-h-0 flex-1 overflow-auto rounded-xl bg-[#0f141c] p-4 font-mono text-[12px] leading-6 text-[#d6dde8]">
            {output.join("\n")}
          </pre>
        </Card>
      </Row>

      <Row>
        <Card title="New cron job" icon={<Plus />}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <Input label="Name (optional)" placeholder="Nightly cleanup" />
            <Input label="Command" value="php wp-cron.php" />
          </div>
          <div className="mt-5 grid grid-cols-1 gap-5 md:grid-cols-2">
            <div>
              <span className="mb-2 block text-sm text-ink-muted">When</span>
              <Choice
                label="When"
                value="Every 15 minutes"
                options={[
                  "Every 5 minutes",
                  "Every 15 minutes",
                  "Hourly",
                  "Daily at 03:00",
                  "Weekly (Mon 03:00)",
                  "Monthly (1st, 03:00)",
                ]}
              />
            </div>
            <div>
              <span className="mb-2 block text-sm text-ink-muted">Common commands</span>
              <Choice
                label="Common commands"
                value="WordPress cron"
                options={["WordPress cron", "Laravel scheduler", "PHP script"]}
              />
            </div>
          </div>
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button>Add cron job</Button>
            <span className="text-sm text-ink-muted">Runs as s_seekahost_demo from the public folder.</span>
          </div>
        </Card>
      </Row>
    </>
  );
}
