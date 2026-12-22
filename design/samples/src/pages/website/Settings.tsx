import { Copy, FileCheck2, History, SlidersHorizontal, Trash2, Variable } from "lucide-react";
import { Badge, Button, Card, Choice, Input, Row, Select, Td, Th, Toggle } from "../../ui";
import { SiteTop } from "./common";

const changes = [
  { title: "Update redirects on seekahost-demo.example (3)", when: "Today 11:20" },
  { title: "Update WordPress on seekahost-demo.example", when: "3 Dec 2026" },
  { title: "Create the staging copy staging.seekahost-demo.example", when: "28 Nov 2026" },
  { title: "Update seekahost-demo.example", when: "14 Nov 2026" },
  { title: "Create seekahost-demo.example", when: "8 Oct 2026" },
];

export default function Settings() {
  return (
    <>
      <SiteTop current="Settings" />

      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="Settings" icon={<SlidersHorizontal />}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
            <div>
              <span className="mb-1.5 block text-sm text-ink-muted">www address</span>
              <Select value="seekahost-demo.example (www. redirects here)" className="w-full justify-between" />
            </div>
            <Input label="Web folder" placeholder="Leave empty for most sites" />
          </div>
          <span className="mb-2 mt-5 block text-sm text-ink-muted">PHP version</span>
          <Choice label="PHP version" options={["8.1", "8.2", "8.3", "8.4"]} value="8.3" />
          <Input
            className="mt-5"
            label="Extra domains"
            placeholder="Other names that show this same site, one per line"
          />
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button>Save settings</Button>
            <span className="text-sm text-ink-muted">Changes are checked before they go live.</span>
          </div>
        </Card>
        <Card className="xl:col-span-5" follow bodyClass="flex flex-col" title="PHP settings" icon={<Variable />}>
          <div className="grid grid-cols-2 gap-4">
            <Input label="Memory limit" value="256" suffix="MB" />
            <Input label="Max upload size" value="64" suffix="MB" />
            <Input label="Max execution time" value="60" suffix="s" />
            <Input label="Max input vars" value="3000" />
          </div>
          <label className="mt-5 flex items-center gap-3 text-sm">
            <Toggle on={false} />
            Show PHP errors on the page (only while debugging)
          </label>
          <div className="mt-auto pt-6">
            <Button variant="secondary">Save PHP settings</Button>
          </div>
        </Card>
      </Row>

      <Row className="xl:grid-cols-2">
        <Card
          title="Configuration"
          icon={<FileCheck2 />}
          bodyClass="flex flex-col justify-center"
          actions={<Badge tone="green">In order</Badge>}
        >
          <div className="flex flex-wrap items-center justify-between gap-4">
            <p className="text-sm text-ink-muted">Everything matches the panel's settings.</p>
            <Button variant="secondary">Repair</Button>
          </div>
        </Card>
        <Card wash="brand" title="Staging copy" icon={<Copy />}>
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="min-w-0">
              <div className="truncate font-medium">staging.seekahost-demo.example</div>
              <p className="text-sm text-ink-muted">Open the copy to push its changes here.</p>
            </div>
            <Button>Open staging copy</Button>
          </div>
        </Card>
      </Row>

      <Row>
        <Card title="Recent changes" icon={<History />}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <Th>Change</Th>
                  <Th>When</Th>
                  <Th right>Result</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {changes.map((c) => (
                  <tr key={c.title}>
                    <Td className="py-3.5">{c.title}</Td>
                    <Td className="py-3.5 text-ink-muted">{c.when}</Td>
                    <Td right className="py-3.5">
                      <Badge tone="green">Done</Badge>
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>

      <Row>
        <Card title="Delete site" icon={<Trash2 />}>
          <div className="flex flex-wrap items-center justify-between gap-4">
            <p className="text-sm text-ink-muted">
              Removes the site's web server settings, PHP process, certificate, system user and every file in its
              folder. This cannot be undone.
            </p>
            <Button variant="danger">Delete site</Button>
          </div>
        </Card>
      </Row>
    </>
  );
}
