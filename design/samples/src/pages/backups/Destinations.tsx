import { Cloud, HardDrive, KeyRound, Plus, Server } from "lucide-react";
import { Badge, Button, Card, Row } from "../../ui";
import { BackupsTop } from "./common";

const destinations = [
  { icon: Cloud, name: "Backblaze B2", kind: "S3-compatible", where: "s3.eu-central-003.backblazeb2.com / seekadock-web-lon-1", plans: 1, checked: "1 hour ago" },
  { icon: Server, name: "Backup server", kind: "SFTP server", where: "backup@203.0.113.20:server1", plans: 1, checked: "Sunday 04:06" },
  { icon: HardDrive, name: "This server", kind: "This server", where: "/var/backups/skpanel", plans: 0, checked: "Mon 11:42" },
];

const kinds = [
  { icon: Cloud, title: "Offsite storage", text: "Amazon S3, Backblaze B2, Wasabi, Cloudflare R2, MinIO" },
  { icon: Server, title: "Backup server", text: "Any server you can reach over SFTP" },
  { icon: HardDrive, title: "This server", text: "A folder or a mounted disk" },
];

export default function Destinations() {
  return (
    <>
      <BackupsTop current="Destinations" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Destinations" icon={<HardDrive />} actions={<span className="text-sm text-ink-faint">Encrypted before they leave</span>}>
          <ul className="space-y-3">
            {destinations.map((d) => (
              <li key={d.name} className="flex flex-wrap items-center gap-4 rounded-xl border-card border-edge p-5">
                <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-brand-soft text-brand-strong">
                  <d.icon size={20} />
                </span>
                <div className="min-w-0 flex-1 basis-56">
                  <div className="flex items-center gap-2">
                    <span className="text-md font-medium">{d.name}</span>
                    <Badge tone="green" dot>
                      Reachable
                    </Badge>
                  </div>
                  <div className="mt-0.5 truncate font-mono text-[13px] text-ink-muted">{d.where}</div>
                  <div className="mt-1 text-xs text-ink-faint">
                    {d.kind}, checked {d.checked}
                  </div>
                </div>
                <div className="w-16 text-right">
                  <div className="text-md font-medium tabular-nums">{d.plans}</div>
                  <div className="text-xs text-ink-faint">{d.plans === 1 ? "plan" : "plans"}</div>
                </div>
                <Button size="sm" variant="secondary">
                  Browse
                </Button>
              </li>
            ))}
          </ul>
        </Card>
        <Card className="xl:col-span-4" follow wash="brand" title="Add a destination" icon={<Plus />} bodyClass="flex flex-col">
          <ul className="space-y-3">
            {kinds.map(({ icon: Icon, title, text }) => (
              <li key={title}>
                <button className="flex w-full items-center gap-3.5 rounded-xl bg-surface p-4 text-left ring-1 ring-inset ring-line hover:ring-brand">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl bg-brand-soft text-brand-strong">
                    <Icon size={17} />
                  </span>
                  <div className="min-w-0">
                    <div className="text-sm font-medium">{title}</div>
                    <div className="text-xs text-ink-muted">{text}</div>
                  </div>
                </button>
              </li>
            ))}
          </ul>
          <div className="mt-auto pt-5">
            <div className="flex items-center gap-3 rounded-xl border-card border-amber/30 bg-surface p-4">
              <KeyRound size={18} className="shrink-0 text-amber" />
              <div className="min-w-0 flex-1">
                <div className="text-sm font-medium">Repository password</div>
                <div className="text-xs text-ink-muted">Only it opens the backups. Keep a copy.</div>
              </div>
              <Button size="sm" variant="secondary">
                Show
              </Button>
            </div>
          </div>
        </Card>
      </Row>
    </>
  );
}
