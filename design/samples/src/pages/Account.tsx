import { KeyRound, LockKeyhole, MonitorSmartphone } from "lucide-react";
import { Badge, Button, Card, Input, PageHeader, Row } from "../ui";

const devices = [
  {
    browser: "Chrome on macOS",
    ip: "198.51.100.24",
    since: "Today 13:58",
    active: "now",
    current: true,
  },
  {
    browser: "Safari on iPhone",
    ip: "198.51.100.88",
    since: "Today 08:15",
    active: "2 h ago",
  },
  {
    browser: "Firefox on Windows",
    ip: "203.0.113.12",
    since: "Yesterday 18:30",
    active: "5 h ago",
  },
];

export default function Account() {
  return (
    <>
      <PageHeader title="Account security" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="Signed-in devices" icon={<MonitorSmartphone />}>
          <ul className="divide-y divide-line">
            {devices.map((d) => (
              <li
                key={d.browser}
                className="flex flex-wrap items-center justify-between gap-3 py-3.5 first:pt-0 last:pb-0"
              >
                <div>
                  <div className="flex items-center gap-2 text-sm font-medium">
                    {d.browser}
                    {d.current && <Badge tone="brand">This device</Badge>}
                  </div>
                  <div className="mt-0.5 text-xs text-ink-faint">
                    {d.ip}, signed in {d.since}, active {d.active}
                  </div>
                </div>
                {!d.current && (
                  <Button size="sm" variant="secondary">
                    Sign out
                  </Button>
                )}
              </li>
            ))}
          </ul>
          <p className="mt-4 border-t border-line pt-4 text-xs text-ink-faint">
            Sessions end after 30 minutes of inactivity or 12 hours.
          </p>
        </Card>
        <Card
          className="xl:col-span-5"
          follow
          wash="warm"
          title="Two-step login"
          icon={<KeyRound />}
          bodyClass="flex flex-col"
        >
          <p className="text-sm text-ink-muted">
            Your account needs a code from your authenticator app at every sign-in.
          </p>
          <div className="mt-5 flex items-baseline gap-2">
            <span className="text-3xl font-medium tabular-nums">3</span>
            <span className="text-sm text-ink-muted">of 10 recovery codes left</span>
          </div>
          <div className="mt-3 grid grid-cols-10 gap-1.5" aria-hidden>
            {Array.from({ length: 10 }, (_, i) => (
              <span key={i} className={`h-2 rounded-full ${i < 3 ? "bg-amber" : "bg-track"}`} />
            ))}
          </div>
          <p className="mt-5 text-sm">You're running low on recovery codes. Create new ones.</p>
          <div className="mt-auto pt-5">
            <Button>Create new recovery codes</Button>
          </div>
        </Card>
      </Row>
      <Row>
        <Card title="Password" icon={<LockKeyhole />} bodyClass="flex flex-col">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
            <Input label="Current password" />
            <Input label="New password" placeholder="At least 12 characters" />
            <Input label="Confirm new password" />
          </div>
          <div className="mt-auto flex flex-wrap items-center gap-4 pt-5">
            <Button variant="secondary">Change password</Button>
            <span className="text-sm text-ink-muted">Changing your password signs out every other device.</span>
          </div>
        </Card>
      </Row>
    </>
  );
}
