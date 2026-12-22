import { ArchiveRestore, File, Folder, HardDrive, TrendingUp } from "lucide-react";
import { AreaChart } from "../../charts";
import { Badge, Button, Card, Row, Td, Th } from "../../ui";
import { SiteTop } from "./common";

/** What the 4.2 GB on this server is made of. Each database is its own part. */
const parts = [
  { label: "Files", value: "3.9 GB", share: 93, cls: "bg-brand" },
  { label: "seekahost_demo_wp", mono: true, value: "286 MB", share: 7, cls: "bg-violet" },
  { label: "Backups on this server", value: "0 B", share: 0, cls: "bg-ink-faint" },
];

function PathList({ items }: { items: [string, string][] }) {
  return (
    <ul className="divide-y divide-line">
      {items.map(([path, size]) => (
        <li key={path} className="flex items-center justify-between gap-4 py-3 text-sm">
          <span className="min-w-0 truncate font-mono text-[13px]" title={path}>
            {path}
          </span>
          <span className="shrink-0 tabular-nums text-ink-muted">{size}</span>
        </li>
      ))}
    </ul>
  );
}

export default function Usage() {
  return (
    <>
      <SiteTop current="Disk usage" />

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-5"
          title="Disk usage"
          icon={<HardDrive />}
          actions={
            <Button size="sm" variant="secondary">
              Measure now
            </Button>
          }
        >
          <div className="text-sm text-ink-muted">On this server</div>
          <div className="mt-1 text-2xl font-medium tabular-nums">4.2 GB</div>
          <div className="mt-1 text-sm text-ink-muted">48,210 files and 1 database</div>
          <div className="mt-5 flex h-2.5 gap-0.5 overflow-hidden rounded-full bg-surface-muted">
            {parts
              .filter((p) => p.share > 0)
              .map((p) => (
                <div key={p.label} className={p.cls} style={{ width: `${p.share}%` }} />
              ))}
          </div>
          <dl className="mt-3 divide-y divide-line">
            {parts.map((p) => (
              <div key={p.label} className="flex items-center gap-2.5 py-3 text-sm">
                <span className={`h-2.5 w-2.5 shrink-0 rounded-full ${p.cls}`} />
                <dt className={`min-w-0 truncate text-ink-muted ${p.mono ? "font-mono text-[13px]" : ""}`}>
                  {p.label}
                </dt>
                <dd className="ml-auto tabular-nums">{p.value}</dd>
              </div>
            ))}
          </dl>
          <p className="mt-3 text-sm text-ink-faint">Measured 2 hours ago</p>
        </Card>
        <Card className="xl:col-span-7" follow title="Over the last year" icon={<TrendingUp />}>
          <AreaChart
            values={[2.1, 2.3, 2.4, 2.6, 2.7, 2.9, 3.1, 3.3, 3.6, 3.8, 4.0, 4.2]}
            max={5}
            unit=" GB"
            height={276}
            labels={["Jan", "Mar", "May", "Jul", "Sep", "Nov", "Dec"]}
          />
        </Card>
      </Row>

      <Row className="xl:grid-cols-2">
        <Card title="Largest folders" icon={<Folder />}>
          <PathList
            items={[
              ["public/wp-content/uploads", "3.2 GB"],
              ["public/wp-content/plugins", "412 MB"],
              ["public/wp-content/themes", "96 MB"],
              ["public/wp-includes", "48 MB"],
              ["public/wp-content/cache", "31 MB"],
              ["public/wp-admin", "12 MB"],
            ]}
          />
        </Card>
        <Card follow title="Largest files" icon={<File />}>
          <PathList
            items={[
              ["public/wp-content/uploads/2026/11/launch-video.mp4", "318 MB"],
              ["public/wp-content/uploads/2026/09/store-tour.mp4", "204 MB"],
              ["public/wp-content/uploads/2026/10/catalogue-2027.pdf", "42 MB"],
              ["public/wp-content/uploads/2026/06/lookbook.pdf", "28 MB"],
              ["public/wp-content/uploads/2026/12/hero-winter.jpg", "9.6 MB"],
              ["public/wp-content/uploads/2026/12/hero-sale.jpg", "8.1 MB"],
            ]}
          />
        </Card>
      </Row>

      <Row>
        <Card wash="brand" title="Backups" icon={<ArchiveRestore />}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <Th>Destination</Th>
                  <Th>Kind</Th>
                  <Th>Snapshots</Th>
                  <Th right>Space they add</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                <tr>
                  <Td className="font-medium">Backblaze B2</Td>
                  <Td>
                    <Badge>S3</Badge>
                  </Td>
                  <Td className="tabular-nums text-ink-muted">14</Td>
                  <Td right className="tabular-nums">
                    1.1 GB
                  </Td>
                </tr>
                <tr>
                  <Td className="font-medium">Backup server</Td>
                  <Td>
                    <Badge>SFTP</Badge>
                  </Td>
                  <Td className="tabular-nums text-ink-muted">7</Td>
                  <Td right className="tabular-nums">
                    640 MB
                  </Td>
                </tr>
              </tbody>
            </table>
          </div>
          <p className="mt-3 text-sm text-ink-muted">
            Backups only store what changed, so this is the space this website's snapshots added. They do not use this
            server's disk.
          </p>
        </Card>
      </Row>
    </>
  );
}
