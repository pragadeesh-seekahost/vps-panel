import { ShieldAlert, SquareTerminal } from "lucide-react";
import { Badge, Button, Card, Field, PageHeader, Row } from "../ui";

/** A short root session, as the browser terminal would show it. */
const lines: { prompt?: boolean; text: string }[] = [
  { prompt: true, text: "uptime" },
  { text: " 14:02:31 up 41 days,  3:17,  2 users,  load average: 0.42, 0.51, 0.48" },
  { prompt: true, text: "df -h /boot" },
  { text: "Filesystem      Size  Used Avail Use% Mounted on" },
  { text: "/dev/vda16      881M  766M  115M  87% /boot" },
  { prompt: true, text: "apt autoremove --purge" },
  { text: "Reading package lists... Done" },
  { text: "The following packages will be REMOVED:" },
  { text: "  linux-image-6.8.0-45-generic* linux-modules-6.8.0-45-generic*" },
  { text: "After this operation, 152 MB disk space will be freed." },
  { text: "Do you want to continue? [Y/n] y" },
  { prompt: true, text: "df -h /boot" },
  { text: "Filesystem      Size  Used Avail Use% Mounted on" },
  { text: "/dev/vda16      881M  614M  267M  70% /boot" },
];

export default function Terminal() {
  return (
    <>
      <PageHeader title="Server terminal" />
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-9"
          follow
          bodyClass="flex flex-col"
          title="root@web-lon-1"
          icon={<SquareTerminal />}
          actions={
            <Badge tone="green" dot>
              Connected
            </Badge>
          }
        >
          <div className="h-[440px] overflow-auto rounded-xl xl:h-auto xl:min-h-0 xl:flex-1 bg-[#0f141c] p-5 font-mono text-[13px] leading-6 text-[#d6dde8]">
            {lines.map((l, i) => (
              <div key={i} className="whitespace-pre">
                {l.prompt && <span className="text-[#7cc4ff]">root@web-lon-1:~# </span>}
                {l.text}
              </div>
            ))}
            <div>
              <span className="text-[#7cc4ff]">root@web-lon-1:~# </span>
              <span className="inline-block h-4 w-2 translate-y-0.5 animate-pulse bg-[#d6dde8]" />
            </div>
          </div>
        </Card>
        <div className="flex flex-col gap-6 xl:col-span-3">
          <Card wash="warm" title="Root access" icon={<ShieldAlert />}>
            <p className="text-sm text-ink-muted">
              Full control of the whole server, the same as logging in with SSH as root.
            </p>
            <Button className="mt-4" variant="secondary">
              Close terminal
            </Button>
          </Card>
          <Card title="This session">
            <dl className="divide-y divide-line">
              <Field k="Opened" v="14:02" />
              <Field k="From" v="198.51.100.24" />
              <Field k="By" v="priya" />
            </dl>
            <p className="mt-3 text-xs text-ink-faint">Opening and closing it is written to the activity log.</p>
          </Card>
        </div>
      </Row>
    </>
  );
}
