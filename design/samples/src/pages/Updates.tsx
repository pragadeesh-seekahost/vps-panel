import { Download, History, RefreshCw, Settings2, Sparkles } from "lucide-react";
import { Badge, Button, Card, Field, Input, PageHeader, Row, Td, Th, Toggle, Tone } from "../ui";

const history: { version: string; from: string; state: string; tone: Tone; when: string; note: string }[] = [
  { version: "1.0.0", from: "1.0.0-beta.3", state: "Updated", tone: "green", when: "3 Dec, 03:02", note: "Installed in the night window" },
  { version: "1.0.0-beta.3", from: "1.0.0-beta.2", state: "Rolled back", tone: "amber", when: "28 Nov, 03:01", note: "Did not start in time, the old version was put back" },
  { version: "1.0.0-beta.3", from: "1.0.0-beta.2", state: "Updated", tone: "green", when: "28 Nov, 09:40", note: "Installed by priya@seekahost.example" },
  { version: "1.0.0-beta.2", from: "1.0.0-beta.1", state: "Updated", tone: "green", when: "19 Nov, 03:04", note: "Installed in the night window" },
];

export default function Updates() {
  return (
    <>
      <PageHeader
        title="Updates"
        actions={
          <Button variant="secondary" icon={<RefreshCw size={16} />}>
            Check now
          </Button>
        }
      />
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-12">
        <Card className="xl:col-span-7" title="Panel version" icon={<Sparkles />} actions={<span className="text-sm text-ink-faint">Checked 12 min ago</span>}>
          <div className="grid grid-cols-3 gap-4">
            <div className="rounded-xl bg-surface-muted p-4">
              <div className="text-sm text-ink-muted">Running</div>
              <div className="mt-2 text-xl font-medium tabular-nums">1.0.0</div>
            </div>
            <div className="rounded-xl bg-surface-muted p-4">
              <div className="text-sm text-ink-muted">Latest on Stable</div>
              <div className="mt-2 text-xl font-medium tabular-nums">1.0.1</div>
            </div>
            <div className="rounded-xl bg-surface-muted p-4">
              <div className="text-sm text-ink-muted">State</div>
              <div className="mt-3">
                <Badge tone="brand">Ready to install</Badge>
              </div>
            </div>
          </div>
          <div className="mt-5 flex flex-wrap items-center justify-between gap-4 rounded-xl bg-gradient-to-r from-brand-tint to-brand-soft/60 px-5 py-4">
            <div className="min-w-0 flex-1 basis-64">
              <div className="text-md font-medium">Version 1.0.1 is ready</div>
              <p className="mt-0.5 text-sm text-ink-muted">The panel restarts for a few seconds. If anything goes wrong it puts 1.0.0 back by itself.</p>
            </div>
            <Button icon={<Download size={16} />}>Install now</Button>
          </div>
        </Card>
        <Card className="xl:col-span-5" follow title="Update settings" icon={<Settings2 />}>
          <dl className="divide-y divide-line">
            <Field
              k="Channel"
              v={
                <span className="inline-flex gap-1.5">
                  <span className="rounded-full bg-brand px-3 py-1 text-xs font-medium text-white">Stable</span>
                  <span className="rounded-full border-card border-edge px-3 py-1 text-xs text-ink-muted">Beta</span>
                </span>
              }
            />
            <div className="flex items-center justify-between gap-4 py-3">
              <dt className="text-sm text-ink-muted">Install updates by themselves</dt>
              <Toggle on label="Install updates by themselves" />
            </div>
          </dl>
          <div className="mt-2 grid grid-cols-2 gap-4">
            <Input label="Window starts" value="03:00" />
            <Input label="Window ends" value="05:00" />
          </div>
          <div className="mt-5 flex items-center justify-between gap-4">
            <p className="text-xs text-ink-faint">Required security fixes install at once.</p>
            <Button variant="secondary">Save</Button>
          </div>
        </Card>
      </div>
      <Row>
        <Card title="History" icon={<History />}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>Version</Th>
                  <Th>From</Th>
                  <Th>Result</Th>
                  <Th>When</Th>
                  <Th className="w-full">Note</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {history.map((h) => (
                  <tr key={h.version + h.when}>
                    <Td className="font-medium tabular-nums">{h.version}</Td>
                    <Td className="tabular-nums text-ink-muted">{h.from}</Td>
                    <Td>
                      <Badge tone={h.tone}>{h.state}</Badge>
                    </Td>
                    <Td className="text-ink-muted">{h.when}</Td>
                    <Td className="text-ink-muted">{h.note}</Td>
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
