import { ArrowUpCircle, Boxes, Palette, Puzzle, ShieldCheck, Trash2 } from "lucide-react";
import { Badge, Button, Card, Row, Td, Th, Toggle } from "../../ui";
import { SiteTop } from "./common";

type Plugin = { name: string; version: string; active?: boolean; update?: string; auto?: boolean };

/** The demo site's 14 plugins: 12 active, 2 with an update. */
const plugins: Plugin[] = [
  { name: "WooCommerce", version: "9.4.2", active: true, update: "9.5.1" },
  { name: "Elementor", version: "3.25.4", active: true, update: "3.26.0" },
  { name: "Yoast SEO", version: "24.1", active: true, auto: true },
  { name: "Redis Object Cache", version: "2.5.4", active: true, auto: true },
  { name: "Wordfence Security", version: "8.0.1", active: true, auto: true },
  { name: "Contact Form 7", version: "6.0.1", active: true, auto: true },
  { name: "Akismet Anti-spam", version: "5.3.5", active: true, auto: true },
  { name: "Site Kit by Google", version: "1.142.0", active: true },
  { name: "Smush", version: "3.17.0", active: true, auto: true },
  { name: "WPForms Lite", version: "1.9.2.2", active: true },
  { name: "Classic Editor", version: "1.6.7", active: true, auto: true },
  { name: "Duplicate Page", version: "4.5.4", active: true },
  { name: "Query Monitor", version: "3.17.0" },
  { name: "Hello Dolly", version: "1.7.2" },
];

const themes = [
  { name: "Astra", version: "4.8.6", active: true },
  { name: "Twenty Twenty-Five", version: "1.0" },
  { name: "Twenty Twenty-Four", version: "1.3" },
];

export default function WordPress() {
  const updates = plugins.filter((p) => p.update);
  return (
    <>
      <SiteTop current="WordPress" />

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="WordPress 6.9.1"
          icon={<Boxes />}
          actions={<Badge tone="green">Up to date</Badge>}
        >
          <ul className="divide-y divide-line">
            <li className="flex items-center justify-between gap-4 py-3.5 text-sm">
              <span>Maintenance mode (visitors see “briefly unavailable”)</span>
              <Toggle on={false} />
            </li>
            <li className="flex items-center justify-between gap-4 py-3.5 text-sm">
              <span>Update plugins automatically</span>
              <Toggle on />
            </li>
          </ul>
          <p className="mt-3 text-sm text-ink-muted">
            Security and minor WordPress releases install automatically. Theme and plugin file editing in wp-admin is
            switched off.
          </p>
          <div className="mt-5 flex flex-wrap gap-3">
            <Button>Open wp-admin</Button>
            <Button variant="secondary">New admin password</Button>
          </div>
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash="warm"
          bodyClass="flex flex-col"
          title={`${updates.length} plugin updates`}
          icon={<ArrowUpCircle />}
        >
          <ul className="divide-y divide-line">
            {updates.map((p) => (
              <li key={p.name} className="flex items-center justify-between gap-4 py-3 text-sm">
                <span className="min-w-0">
                  <span className="block font-medium">{p.name}</span>
                  <span className="block tabular-nums text-ink-muted">
                    {p.version} to {p.update}
                  </span>
                </span>
                <button className="shrink-0 text-xs font-medium text-brand hover:underline">Update</button>
              </li>
            ))}
          </ul>
          <div className="mt-auto pt-4">
            <Button>Update all plugins ({updates.length})</Button>
          </div>
        </Card>
      </Row>

      <Row>
        <Card title="Plugins" icon={<Puzzle />} actions={<span className="text-sm text-ink-faint">14 installed</span>}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <Th>Plugin</Th>
                  <Th>Status</Th>
                  <Th>Version</Th>
                  <Th>Updates</Th>
                  <Th right>Action</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {plugins.map((p) => (
                  <tr key={p.name}>
                    <Td className="font-medium">{p.name}</Td>
                    <Td>{p.active ? <Badge tone="green">Active</Badge> : <Badge>Inactive</Badge>}</Td>
                    <Td className="tabular-nums text-ink-muted">{p.version}</Td>
                    <Td className="text-ink-muted">
                      {p.update ? <Badge tone="amber">Update to {p.update}</Badge> : p.auto ? "Automatic" : "By hand"}
                    </Td>
                    <Td right>
                      {p.update && <button className="text-xs font-medium text-brand hover:underline">Update</button>}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>

      <Row className="xl:grid-cols-3">
        <Card title="Themes" icon={<Palette />} actions={<span className="text-sm text-ink-faint">3 installed</span>}>
          <ul className="divide-y divide-line">
            {themes.map((t) => (
              <li key={t.name} className="flex items-center justify-between gap-4 py-3.5 text-sm">
                <span className="flex items-center gap-2.5">
                  <span className="font-medium">{t.name}</span>
                  {t.active && <Badge tone="green">Active</Badge>}
                </span>
                <span className="tabular-nums text-ink-muted">{t.version}</span>
              </li>
            ))}
          </ul>
        </Card>
        <Card follow bodyClass="flex flex-col" title="Security check" icon={<ShieldCheck />}>
          <dl className="divide-y divide-line">
            <div className="flex items-center justify-between py-3.5 text-sm">
              <dt>WordPress core</dt>
              <dd>
                <Badge tone="green">All files match</Badge>
              </dd>
            </div>
            <div className="flex items-center justify-between py-3.5 text-sm">
              <dt>Plugins</dt>
              <dd>
                <Badge tone="green">All files match</Badge>
              </dd>
            </div>
          </dl>
          <div className="mt-auto pt-4">
            <Button variant="secondary">Check files</Button>
          </div>
        </Card>
        <Card follow bodyClass="flex flex-col" title="Remove WordPress" icon={<Trash2 />}>
          <p className="text-sm text-ink-muted">
            Deletes WordPress files, uploads, its database and its scheduled task. The site itself stays.
          </p>
          <div className="mt-auto pt-4">
            <Button variant="danger">Remove WordPress</Button>
          </div>
        </Card>
      </Row>
    </>
  );
}
