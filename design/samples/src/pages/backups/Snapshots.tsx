import { ArchiveRestore, Database, FileStack, FolderTree, Layers } from "lucide-react";
import { Badge, Button, Card, Row, Select, Td, Th } from "../../ui";
import { BackupsTop } from "./common";

const snapshots = [
  { when: "Today 03:24", what: "seekahost-demo.example", files: "18,402", size: "412 MB", picked: true },
  { when: "Today 03:24", what: "shop.example", files: "6,214", size: "380 MB" },
  { when: "Today 03:24", what: "blog.example", files: "9,880", size: "260 MB" },
  { when: "Today 03:24", what: "Panel settings", files: "12", size: "2 MB" },
  { when: "Yesterday 03:22", what: "seekahost-demo.example", files: "18,377", size: "410 MB" },
  { when: "Yesterday 03:22", what: "shop.example", files: "6,201", size: "378 MB" },
  { when: "Mon 11:42", what: "shop.example", files: "6,190", size: "376 MB", tag: "Safety backup" },
  { when: "2 Dec", what: "old-blog.example", files: "4,102", size: "120 MB", tag: "Website deleted" },
];

const options = [
  { icon: Layers, title: "Everything", text: "Website files and databases, as they were." },
  { icon: FolderTree, title: "Website files only", text: "Databases stay as they are." },
  { icon: Database, title: "Databases only", text: "Files stay as they are." },
  { icon: FileStack, title: "Chosen files and folders", text: "Everything else stays." },
];

export default function Snapshots() {
  return (
    <>
      <BackupsTop current="Snapshots" trailing={<Select label="Destination" value="Backblaze B2" />} />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Snapshots" icon={<ArchiveRestore />} actions={<span className="text-sm text-ink-faint">Newest first</span>}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>Taken</Th>
                  <Th>What</Th>
                  <Th right>Files</Th>
                  <Th right>Size</Th>
                  <Th right>
                    <span className="sr-only">Restore</span>
                  </Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {snapshots.map((s) => (
                  <tr key={s.when + s.what} className={s.picked ? "bg-brand-tint" : ""}>
                    <Td>{s.when}</Td>
                    <Td>
                      <span className="inline-flex items-center gap-2">
                        {s.what}
                        {s.tag && <Badge tone={s.tag === "Safety backup" ? "violet" : "grey"}>{s.tag}</Badge>}
                      </span>
                    </Td>
                    <Td right className="tabular-nums text-ink-muted">
                      {s.files}
                    </Td>
                    <Td right className="tabular-nums text-ink-muted">
                      {s.size}
                    </Td>
                    <Td right>
                      <button className="text-xs font-medium text-brand hover:underline">Restore</button>
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
        <Card className="xl:col-span-4" follow wash="brand" title="Restore" icon={<ArchiveRestore />} bodyClass="flex flex-col">
          <div className="text-md font-medium">seekahost-demo.example</div>
          <p className="text-sm text-ink-muted">From today at 03:24</p>
          <ul className="mt-5 space-y-2.5" role="radiogroup" aria-label="What to restore">
            {options.map(({ icon: Icon, title, text }, i) => (
              <li
                key={title}
                role="radio"
                aria-checked={i === 0}
                className={`flex items-center gap-3 rounded-xl px-3.5 py-3 ${i === 0 ? "bg-surface ring-2 ring-brand" : "bg-surface ring-1 ring-inset ring-line"}`}
              >
                <Icon size={18} className={i === 0 ? "text-brand" : "text-ink-faint"} />
                <div className="min-w-0">
                  <div className="text-sm font-medium">{title}</div>
                  <div className="text-xs text-ink-muted">{text}</div>
                </div>
              </li>
            ))}
          </ul>
          <label className="mt-5 flex items-start gap-2.5 text-sm text-ink-muted">
            <span className="mt-0.5 h-4 w-4 shrink-0 rounded border-card border-line-strong bg-surface" />
            Newer files and changes made since then will be replaced.
          </label>
          <div className="mt-auto pt-5">
            <Button>Restore</Button>
          </div>
        </Card>
      </Row>
    </>
  );
}
