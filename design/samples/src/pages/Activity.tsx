import { History, ShieldCheck } from "lucide-react";
import { Badge, Button, Card, Meter, PageHeader, Row, Td, Th } from "../ui";

/** Entries as the panel labels them (internal/audit/labels.go). */
const entries: { when: string; who: string; what: string; target?: string; from: string; failed?: boolean }[] = [
  {
    when: "Today 14:02",
    who: "priya@seekahost.example",
    what: "Opened a terminal",
    target: "Server",
    from: "198.51.100.24",
  },
  { when: "Today 13:58", who: "priya@seekahost.example", what: "Signed in", from: "198.51.100.24" },
  {
    when: "Today 12:31",
    who: "dev@agency.example",
    what: "Added a cron job",
    target: "shop.example",
    from: "203.0.113.45",
  },
  {
    when: "Today 11:47",
    who: "arun@seekahost.example",
    what: "Added a firewall rule",
    target: "Port 10050",
    from: "198.51.100.30",
  },
  { when: "Today 11:40", who: "arun@seekahost.example", what: "Confirmed a firewall change", from: "198.51.100.30" },
  { when: "Today 10:12", who: "arun@seekahost.example", what: "Signed in", from: "198.51.100.30" },
  { when: "Today 09:03", who: "unknown", what: "Signed in", from: "45.155.205.233", failed: true },
  { when: "Today 09:02", who: "unknown", what: "Signed in", from: "45.155.205.233", failed: true },
  { when: "Today 03:24", who: "System", what: "Backed up a site", target: "8 websites", from: "This server" },
  {
    when: "Yesterday 17:40",
    who: "dev@agency.example",
    what: "Requested a certificate",
    target: "api.example",
    from: "203.0.113.45",
  },
  {
    when: "Yesterday 16:05",
    who: "priya@seekahost.example",
    what: "Added a user",
    target: "maria@client.example",
    from: "198.51.100.24",
  },
  {
    when: "Yesterday 15:51",
    who: "priya@seekahost.example",
    what: "Changed an alert rule",
    target: "Disk almost full",
    from: "198.51.100.24",
  },
];

export default function Activity() {
  const people = Object.entries(
    entries.reduce<Record<string, number>>((n, e) => ({ ...n, [e.who]: (n[e.who] ?? 0) + 1 }), {}),
  ).sort((a, b) => b[1] - a[1]);
  const most = people[0][1];
  return (
    <>
      <PageHeader title="Activity log" />
      <Row>
        <Card
          title="Every sign-in and change"
          icon={<History />}
          actions={<span className="text-sm text-ink-faint">Newest first</span>}
        >
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>When</Th>
                  <Th>Who</Th>
                  <Th>What</Th>
                  <Th right>From</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {entries.map((e, i) => (
                  <tr key={i}>
                    <Td className="whitespace-nowrap">{e.when}</Td>
                    <Td className="text-ink-muted">{e.who}</Td>
                    <Td>
                      <span className="inline-flex flex-wrap items-center gap-2">
                        {e.what}
                        {e.target && <span className="text-ink-muted">{e.target}</span>}
                        {e.failed && <Badge tone="red">Failed</Badge>}
                      </span>
                    </Td>
                    <Td right className="whitespace-nowrap tabular-nums text-ink-muted">
                      {e.from}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <div className="mt-4">
            <Button variant="secondary" size="sm">
              Show older entries
            </Button>
          </div>
        </Card>
      </Row>
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-5"
          follow
          wash="brand"
          title="Nothing changed or deleted"
          icon={<ShieldCheck />}
          bodyClass="flex flex-col"
        >
          <div className="text-xl font-medium tabular-nums">1,284 entries</div>
          <p className="mt-1 text-sm text-ink-muted">
            Each entry is chained to the one before it, so edits or deletions are detected.
          </p>
          <div className="mt-auto flex items-center justify-between gap-3 pt-4">
            <Badge tone="green" dot>
              Chain intact
            </Badge>
            <span className="text-xs text-ink-faint">Checked 5 min ago</span>
          </div>
        </Card>
        <Card className="xl:col-span-7" title="Who did what">
          <ul className="grid grid-cols-1 gap-x-8 gap-y-4 md:grid-cols-2">
            {people.map(([who, n]) => (
              <li key={who}>
                <div className="mb-1.5 flex items-center justify-between gap-3 text-sm">
                  <span className="truncate">{who}</span>
                  <span className="tabular-nums text-ink-muted">{n}</span>
                </div>
                <Meter value={(n / most) * 100} tone={who === "unknown" ? "red" : "brand"} />
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
