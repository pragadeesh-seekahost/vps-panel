import { Clock3, Download, History, RefreshCw, RotateCcw, Settings2, Sparkles, Zap } from "lucide-react";
import { Badge, Button, Card, Field, Input, PageHeader, Row, Td, Th, Toggle, Tone } from "../ui";

const history: { version: string; from: string; state: string; tone: Tone; when: string }[] = [
  { version: "1.0.0", from: "1.0.0-beta.3", state: "Updated", tone: "green", when: "3 Dec, 03:02" },
  { version: "1.0.0-beta.3", from: "1.0.0-beta.2", state: "Rolled back", tone: "amber", when: "28 Nov, 03:01" },
  { version: "1.0.0-beta.3", from: "1.0.0-beta.2", state: "Updated", tone: "green", when: "28 Nov, 09:40" },
  { version: "1.0.0-beta.2", from: "1.0.0-beta.1", state: "Updated", tone: "green", when: "19 Nov, 03:04" },
];

const readyNotes = [
  { icon: Zap, text: "A few seconds of restart. Websites keep running." },
  { icon: RotateCcw, text: "Goes back to 1.0.0 by itself if anything fails." },
  { icon: Clock3, text: "Left alone, it installs tonight at 03:00." },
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
        <Card className="xl:col-span-7" title="Panel version" icon={<Sparkles />}>
          <dl className="divide-y divide-line">
            <Field k="Running" v="1.0.0" />
            <Field k="Latest on Stable" v="1.0.1" />
            <Field k="Last checked" v="12 minutes ago" />
            <Field
              k="Channel"
              v={
                <span className="inline-flex gap-1.5">
                  <span className="rounded-full bg-brand px-3 py-0.5 text-xs font-medium text-white">Stable</span>
                  <span className="rounded-full border-card border-edge px-3 py-0.5 text-xs text-ink-muted">Beta</span>
                </span>
              }
            />
          </dl>
        </Card>
        <Card className="xl:col-span-5" follow wash="brand" title="Version 1.0.1 is ready" icon={<Download />}>
          <div className="flex h-full flex-col">
            <ul className="space-y-4">
              {readyNotes.map(({ icon: Icon, text }) => (
                <li key={text} className="flex items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-surface text-brand-strong ring-1 ring-inset ring-brand/20">
                    <Icon size={16} />
                  </span>
                  <span className="text-sm text-ink">{text}</span>
                </li>
              ))}
            </ul>
            <div className="mt-auto pt-6">
              <Button icon={<Download size={16} />}>Install now</Button>
            </div>
          </div>
        </Card>
      </div>
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-4" title="Install updates" icon={<Settings2 />}>
          <div className="flex items-center justify-between gap-4 pb-4">
            <span className="text-sm text-ink-muted">By themselves</span>
            <Toggle on label="Install updates by themselves" />
          </div>
          <div className="grid grid-cols-2 gap-4">
            <Input label="From" value="03:00" />
            <Input label="Until" value="05:00" />
          </div>
          <p className="mt-4 text-xs text-ink-faint">Required security fixes install at once.</p>
          <Button variant="secondary" className="mt-4">
            Save
          </Button>
        </Card>
        <Card className="xl:col-span-8" follow title="History" icon={<History />}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>Version</Th>
                  <Th>From</Th>
                  <Th>Result</Th>
                  <Th className="w-full">When</Th>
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
