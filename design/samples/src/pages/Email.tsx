import { Mail, Send } from "lucide-react";
import { Badge, Button, Card, Choice, Input, Insight, PageHeader, Row, SegmentBar, Td, Th } from "../ui";

const services = ["Gmail", "Microsoft 365", "Brevo", "Amazon SES", "Mailgun", "Other"];

const fixes = [
  ["WordPress", "Password resets and new-user emails"],
  ["Contact forms", "Visitors' messages reach your inbox"],
  ["Shops", "Order and payment emails to buyers"],
  ["Apps", "Node.js and Python apps send to localhost, port 25"],
];

/** Website email before it is set up: pick the service, sign in, choose the sending address. */
export default function EmailSetup() {
  return (
    <>
      <PageHeader title="Website email" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Connect an email service" icon={<Mail />}>
          <p className="text-sm text-ink-muted">Email service</p>
          <div className="mt-2">
            <Choice options={services} value="Brevo" label="Email service" />
          </div>
          <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-[1fr_120px_auto]">
            <Input label="Server" value="smtp-relay.brevo.com" />
            <Input label="Port" value="587" />
            <div>
              <span className="mb-1.5 block text-sm text-ink-muted">Security</span>
              <div className="flex h-10 items-center">
                <Choice options={["STARTTLS", "TLS"]} value="STARTTLS" label="Security" />
              </div>
            </div>
          </div>
          <div className="mt-4 grid grid-cols-1 gap-4 md:grid-cols-2">
            <Input label="Username" value="priya@seekahost.example" />
            <Input label="Password" value="••••••••••••••••" />
          </div>
          <Input className="mt-4" label="Send-from address" value="noreply@seekahost-demo.example" />
          <p className="mt-1.5 text-sm text-ink-muted">
            Emails that don't name a sender go out from this address, and failed-delivery notices come back to it.
          </p>
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button>Check and turn on</Button>
            <span className="text-sm text-ink-muted">
              The panel signs in to the service first. Nothing changes if that fails.
            </span>
          </div>
        </Card>
        <Card className="xl:col-span-4" follow wash="brand" title="What this fixes">
          <p className="text-sm text-ink-muted">
            Websites send emails on their own. Without an email service, those emails never arrive.
          </p>
          <ul className="mt-4 divide-y divide-line">
            {fixes.map(([k, v]) => (
              <li key={k} className="py-3">
                <div className="text-sm font-medium">{k}</div>
                <div className="mt-0.5 text-sm text-ink-muted">{v}</div>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}

const sites = [
  ["seekahost-demo.example", 96],
  ["shop.example", 31],
  ["new-shop.example", 1],
] as const;

type Status = "Sent" | "Waiting" | "Failed";
const tone = { Sent: "green", Waiting: "amber", Failed: "red" } as const;

const emails: { time: string; site: string; to: string; subject: string; status: Status; note?: string }[] = [
  {
    time: "14:21",
    site: "shop.example",
    to: "anna.k@mail.example",
    subject: "Your order #1042 is confirmed",
    status: "Sent",
  },
  {
    time: "14:18",
    site: "seekahost-demo.example",
    to: "tom@corp.example",
    subject: "[SeekaHost Demo] Password reset",
    status: "Waiting",
    note: "Their mail server is busy. Trying again at 14:33.",
  },
  { time: "14:02", site: "Panel", to: "priya@seekahost.example", subject: "Test email from SeekaDock", status: "Sent" },
  {
    time: "13:47",
    site: "seekahost-demo.example",
    to: "info@old-domain.example",
    subject: "New message from the contact form",
    status: "Failed",
    note: "This address does not exist.",
  },
  {
    time: "13:30",
    site: "shop.example",
    to: "m.osei@mail.example",
    subject: "Your order #1041 has shipped",
    status: "Sent",
  },
  {
    time: "13:12",
    site: "seekahost-demo.example",
    to: "priya@seekahost.example",
    subject: "New message from the contact form",
    status: "Sent",
  },
];

/** Website email once it is on: today's numbers, who sends, and every recent email with what happened to it. */
export function EmailOn() {
  return (
    <>
      <PageHeader
        title="Website email"
        actions={
          <>
            <Button variant="secondary">Change settings</Button>
            <Button icon={<Send size={16} />}>Send test email</Button>
          </>
        }
      />
      <Insight>The test email to priya@seekahost.example was delivered at 14:02.</Insight>
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Last 24 hours"
          icon={<Mail />}
          actions={
            <Badge tone="green" dot>
              On
            </Badge>
          }
        >
          <dl className="grid grid-cols-1 gap-6 sm:grid-cols-3">
            {[
              ["Sent", "128", ""],
              ["Waiting to retry", "2", "text-amber"],
              ["Failed", "1", "text-red"],
            ].map(([k, v, c]) => (
              <div key={k}>
                <dt className="text-sm text-ink-muted">{k}</dt>
                <dd className={`mt-1 text-xl font-medium tabular-nums ${c}`}>{v}</dd>
              </div>
            ))}
          </dl>
          <p className="mt-6 text-sm text-ink-muted">
            Sending through <span className="font-medium text-ink">smtp-relay.brevo.com</span> from{" "}
            <span className="font-medium text-ink">noreply@seekahost-demo.example</span>.
          </p>
        </Card>
        <Card className="xl:col-span-4" title="By website">
          <ul className="divide-y divide-line">
            {sites.map(([s, n]) => (
              <li key={s} className="flex items-center justify-between gap-4 py-3 text-sm">
                <span className="truncate">{s}</span>
                <span className="font-medium tabular-nums">{n}</span>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
      <Row>
        <Card
          title="Recent emails"
          actions={
            <Button size="sm" variant="secondary">
              Retry waiting emails now
            </Button>
          }
        >
          <SegmentBar
            label="Filter"
            current="All"
            items={[
              { label: "All", count: 131 },
              { label: "Sent", count: 128 },
              { label: "Waiting", count: 2, tone: "amber" },
              { label: "Failed", count: 1, tone: "red" },
            ]}
          />
          <div className="-mx-3.5 mt-5 overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr>
                  <Th>Time</Th>
                  <Th>Website</Th>
                  <Th>To</Th>
                  <Th>Subject</Th>
                  <Th>Status</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {emails.map((e) => (
                  <tr key={e.time + e.to} className="align-top">
                    <Td className="tabular-nums text-ink-muted">{e.time}</Td>
                    <Td>{e.site}</Td>
                    <Td>{e.to}</Td>
                    <Td className="max-w-[280px] truncate">{e.subject}</Td>
                    <Td>
                      <Badge tone={tone[e.status]}>{e.status}</Badge>
                      {e.note && <div className="mt-1.5 whitespace-normal text-xs text-ink-muted">{e.note}</div>}
                    </Td>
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
