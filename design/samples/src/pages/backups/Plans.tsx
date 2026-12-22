import { CalendarClock, History, MoreHorizontal, Play, Plus, Timer } from "lucide-react";
import { Badge, Button, Card, Row, Td, Th, Toggle, Tone } from "../../ui";
import { BackupsTop } from "./common";

const plans = [
  {
    name: "Nightly backup",
    what: "Every website and the panel's settings",
    when: "Every day at 03:00",
    keeps: "7 daily, 4 weekly, 6 monthly",
    where: "Backblaze B2",
    on: true,
  },
  {
    name: "Weekly offsite",
    what: "shop.example, api.example",
    when: "Sundays at 04:00",
    keeps: "8 weekly",
    where: "Backup server (SFTP)",
    on: false,
  },
];

const runs: { when: string; plan: string; what: string; result: string; tone: Tone; added: string; size: string }[] = [
  {
    when: "Today 03:24",
    plan: "Nightly backup",
    what: "8 websites",
    result: "Done",
    tone: "green",
    added: "184 MB",
    size: "2.1 GB",
  },
  {
    when: "Yesterday 03:22",
    plan: "Nightly backup",
    what: "8 websites",
    result: "Done",
    tone: "green",
    added: "96 MB",
    size: "2.1 GB",
  },
  {
    when: "Mon 03:31",
    plan: "Nightly backup",
    what: "8 websites",
    result: "Partly done",
    tone: "amber",
    added: "142 MB",
    size: "2.0 GB",
  },
  {
    when: "Sun 04:06",
    plan: "Weekly offsite",
    what: "2 websites",
    result: "Done",
    tone: "green",
    added: "61 MB",
    size: "1.2 GB",
  },
  {
    when: "Sun 03:19",
    plan: "Nightly backup",
    what: "8 websites",
    result: "Done",
    tone: "green",
    added: "88 MB",
    size: "1.9 GB",
  },
];

export default function BackupPlans() {
  return (
    <>
      <BackupsTop current="Plans" actions={<Button icon={<Plus size={16} />}>New plan</Button>} />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Plans" icon={<CalendarClock />}>
          <ul className="space-y-3">
            {plans.map((p) => (
              <li key={p.name} className="rounded-xl border-card border-edge p-5">
                <div className="flex items-center justify-between gap-4">
                  <div className="flex items-center gap-3">
                    <span className="text-md font-medium">{p.name}</span>
                    {!p.on && <Badge>Paused</Badge>}
                  </div>
                  <div className="flex items-center gap-3">
                    <Toggle on={p.on} label={`${p.name} on`} />
                    <button
                      className="rounded-full p-1 text-ink-faint hover:bg-surface-muted hover:text-ink"
                      aria-label={`More for ${p.name}`}
                    >
                      <MoreHorizontal size={18} />
                    </button>
                  </div>
                </div>
                <dl className="mt-4 grid grid-cols-2 gap-x-6 gap-y-3 lg:grid-cols-4">
                  {[
                    ["What", p.what],
                    ["When", p.when],
                    ["Keeps", p.keeps],
                    ["Where", p.where],
                  ].map(([k, v]) => (
                    <div key={k}>
                      <dt className="text-xs text-ink-faint">{k}</dt>
                      <dd className="mt-0.5 text-sm">{v}</dd>
                    </div>
                  ))}
                </dl>
              </li>
            ))}
          </ul>
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash="brand"
          title="Next backup"
          icon={<Timer />}
          bodyClass="flex flex-col"
        >
          <div className="text-xl font-medium">Tonight at 03:00</div>
          <p className="mt-1 text-sm text-ink-muted">Nightly backup, 8 websites to Backblaze B2</p>
          <dl className="mt-5 grid grid-cols-2 gap-3">
            <div className="rounded-xl bg-surface px-4 py-3 ring-1 ring-inset ring-line">
              <dt className="text-xs text-ink-faint">Last one</dt>
              <dd className="mt-0.5 text-md font-medium">2.1 GB</dd>
            </div>
            <div className="rounded-xl bg-surface px-4 py-3 ring-1 ring-inset ring-line">
              <dt className="text-xs text-ink-faint">New data</dt>
              <dd className="mt-0.5 text-md font-medium">184 MB</dd>
            </div>
            <div className="rounded-xl bg-surface px-4 py-3 ring-1 ring-inset ring-line">
              <dt className="text-xs text-ink-faint">Took</dt>
              <dd className="mt-0.5 text-md font-medium">6 min</dd>
            </div>
            <div className="rounded-xl bg-surface px-4 py-3 ring-1 ring-inset ring-line">
              <dt className="text-xs text-ink-faint">Kept now</dt>
              <dd className="mt-0.5 text-md font-medium">46 snapshots</dd>
            </div>
          </dl>
          <div className="mt-auto pt-5">
            <Button icon={<Play size={16} />}>Back up now</Button>
          </div>
        </Card>
      </Row>
      <Row>
        <Card title="Recent backups" icon={<History />}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>When</Th>
                  <Th>Plan</Th>
                  <Th>What</Th>
                  <Th>Result</Th>
                  <Th right>New data</Th>
                  <Th right>Size</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {runs.map((r) => (
                  <tr key={r.when}>
                    <Td>{r.when}</Td>
                    <Td className="text-ink-muted">{r.plan}</Td>
                    <Td className="text-ink-muted">{r.what}</Td>
                    <Td>
                      <Badge tone={r.tone}>{r.result}</Badge>
                    </Td>
                    <Td right className="tabular-nums text-ink-muted">
                      {r.added}
                    </Td>
                    <Td right className="tabular-nums">
                      {r.size}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>
    </>
  );
}
