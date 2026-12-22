import { ArchiveRestore, History } from "lucide-react";
import { Badge, Button, Card, Row, Select, Td, Th } from "../../ui";
import { SiteTop } from "./common";

const snapshots = [
  { taken: "Today 03:24", files: "48,210", size: "412 MB" },
  { taken: "Yesterday 16:10", files: "48,196", size: "410 MB", safety: true },
  { taken: "Yesterday 03:22", files: "48,196", size: "410 MB" },
  { taken: "Mon 03:31", files: "48,102", size: "409 MB" },
  { taken: "Sun 03:19", files: "48,077", size: "405 MB" },
  { taken: "Sat 03:20", files: "48,040", size: "404 MB" },
  { taken: "Fri 03:26", files: "47,981", size: "401 MB" },
];

export default function Backups() {
  return (
    <>
      <SiteTop current="Backups" />

      <Row>
        <Card
          title="Snapshots"
          icon={<History />}
          actions={<span className="text-sm text-ink-faint">On Backblaze B2</span>}
        >
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <Th>Taken</Th>
                  <Th>Files</Th>
                  <Th>Size</Th>
                  <Th right>Action</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {snapshots.map((s) => (
                  <tr key={s.taken}>
                    <Td className="py-3.5">
                      <span className="flex items-center gap-2.5">
                        {s.taken}
                        {s.safety && <Badge tone="brand">Safety backup</Badge>}
                      </span>
                    </Td>
                    <Td className="py-3.5 tabular-nums text-ink-muted">{s.files}</Td>
                    <Td className="py-3.5 tabular-nums text-ink-muted">{s.size}</Td>
                    <Td right className="py-3.5">
                      <button className="text-xs font-medium text-brand hover:underline">Restore</button>
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>

      <Row>
        <Card wash="brand" title="Back up this website" icon={<ArchiveRestore />}>
          <div className="flex flex-wrap items-end justify-between gap-6">
            <p className="max-w-md text-sm text-ink-muted">
              Each backup holds the website's files and its databases. Restoring always takes a safety backup first.
            </p>
            <div className="flex flex-wrap items-center gap-3">
              <Select label="Destination" value="Backblaze B2" />
              <Button>Back up now</Button>
            </div>
          </div>
        </Card>
      </Row>
    </>
  );
}
