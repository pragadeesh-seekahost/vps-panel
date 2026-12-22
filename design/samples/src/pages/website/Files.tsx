import { FolderOpen, Upload } from "lucide-react";
import { Button, Card, Meter, Row, Td, Th } from "../../ui";
import { SiteTop } from "./common";

type Entry = { name: string; folder?: boolean; size?: string; modified: string; mode: string; selected?: boolean };

/** The site's public folder: what visitors see. */
const entries: Entry[] = [
  { name: "wp-admin", folder: true, modified: "3 Dec 2026", mode: "755" },
  { name: "wp-content", folder: true, modified: "Today 11:20", mode: "755" },
  { name: "wp-includes", folder: true, modified: "3 Dec 2026", mode: "755" },
  { name: ".htaccess", size: "1.2 KB", modified: "8 Oct 2026", mode: "644" },
  { name: "index.php", size: "405 B", modified: "8 Oct 2026", mode: "644" },
  { name: "license.txt", size: "19.9 KB", modified: "3 Dec 2026", mode: "644", selected: true },
  { name: "readme.html", size: "7.4 KB", modified: "3 Dec 2026", mode: "644", selected: true },
  { name: "robots.txt", size: "312 B", modified: "14 Nov 2026", mode: "644" },
  { name: "wp-config.php", size: "3.6 KB", modified: "8 Oct 2026", mode: "600" },
  { name: "wp-cron.php", size: "5.6 KB", modified: "3 Dec 2026", mode: "644" },
  { name: "wp-login.php", size: "51.4 KB", modified: "3 Dec 2026", mode: "644" },
];

const uploads = [
  { name: "brand-assets.zip", state: "64%", progress: 64 },
  { name: "google5f1c2a9e.html", state: "Done", progress: 100 },
  { name: "favicon.ico", state: "Done", progress: 100 },
];

function Check({ on }: { on?: boolean }) {
  return (
    <span
      role="checkbox"
      aria-checked={!!on}
      className={`block h-4 w-4 rounded border-card ${on ? "border-brand bg-brand" : "border-edge bg-surface"}`}
    />
  );
}

export default function Files() {
  return (
    <>
      <SiteTop current="Files" />

      <Row>
        <Card
          title="public"
          icon={<FolderOpen />}
          actions={
            <>
              <Button size="sm">Upload</Button>
              <Button size="sm" variant="secondary">
                Folder
              </Button>
              <Button size="sm" variant="secondary">
                File
              </Button>
            </>
          }
        >
          <div className="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl bg-brand-tint px-4 py-2.5 text-sm">
            <span className="font-medium">2 selected</span>
            {["Download zip", "Move", "Copy", "Compress"].map((a) => (
              <button key={a} className="text-ink-muted hover:text-ink">
                {a}
              </button>
            ))}
            <button className="text-red">Delete</button>
            <button className="ml-auto text-ink-faint hover:text-ink">Clear selection</button>
          </div>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <Th className="w-8">
                    <Check />
                  </Th>
                  <Th>Name</Th>
                  <Th right>Size</Th>
                  <Th>Modified</Th>
                  <Th>Permissions</Th>
                  <Th right>
                    <span className="sr-only">Actions</span>
                  </Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {entries.map((e) => (
                  <tr key={e.name} className={e.selected ? "bg-brand-tint/60" : ""}>
                    <Td className="w-8 py-3">
                      <Check on={e.selected} />
                    </Td>
                    <Td className={`py-3 ${e.folder ? "font-medium text-brand" : ""}`}>
                      {e.name}
                      {e.folder && "/"}
                    </Td>
                    <Td right className="py-3 tabular-nums text-ink-muted">
                      {e.size ?? "–"}
                    </Td>
                    <Td className="py-3 text-ink-muted">{e.modified}</Td>
                    <Td className="py-3 font-mono text-[13px] text-ink-muted">{e.mode}</Td>
                    <Td right className="py-3">
                      <button className="text-xs font-medium text-brand hover:underline">
                        {e.folder ? "Open" : "Edit"}
                      </button>
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>
      <Row>
        <Card
          wash="brand"
          title="Uploading"
          icon={<Upload />}
          actions={<span className="text-sm text-ink-faint">To public</span>}
        >
          <ul className="grid grid-cols-1 gap-x-8 gap-y-4 md:grid-cols-3">
            {uploads.map((u) => (
              <li key={u.name}>
                <div className="flex items-center justify-between gap-3 text-sm">
                  <span className="min-w-0 truncate">{u.name}</span>
                  <span className={`shrink-0 tabular-nums ${u.progress === 100 ? "text-green" : "text-ink-muted"}`}>
                    {u.state}
                  </span>
                </div>
                <div className="mt-2">
                  <Meter value={u.progress} tone={u.progress === 100 ? "green" : "brand"} />
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
