import { MonitorSmartphone, ShieldAlert, TerminalSquare } from "lucide-react";
import { Button, Card, Choice, Field, Row, Td, Th } from "../../ui";
import { SecurityTop } from "./common";

const keys = [
  { name: "priya@laptop", type: "ED25519", print: "SHA256:q3Vd…Jm8E" },
  { name: "deploy@ci", type: "ED25519", print: "SHA256:7Lwz…bR2k" },
];

const sessions = [
  { user: "root", from: "198.51.100.24", since: "Today 13:40", tty: "pts/0" },
  { user: "deploy", from: "198.51.100.24", since: "Today 11:02", tty: "pts/1" },
  { user: "s_shop", from: "203.0.113.45", since: "Today 09:15", tty: "SFTP" },
];

export default function SSH() {
  return (
    <>
      <SecurityTop current="SSH" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="SSH settings" icon={<TerminalSquare />} bodyClass="flex flex-col">
          <dl className="divide-y divide-line">
            <Field
              k="Root can log in with"
              v={
                <Choice
                  label="Root can log in with"
                  options={["Keys only", "Password or key", "Not allowed"]}
                  value="Keys only"
                />
              }
            />
            <Field
              k="Other accounts"
              v={
                <Choice
                  label="Password login for other accounts"
                  options={["Keys only", "Password or key"]}
                  value="Password or key"
                />
              }
            />
            <Field k="Port" v="22" action="Change" />
            <Field k="Keys for root" v="2 keys" action="Manage" />
          </dl>
          <div className="mt-auto pt-5">
            <Button variant="secondary">Save SSH settings</Button>
          </div>
        </Card>
        <Card
          className="xl:col-span-5"
          wash="warm"
          title="Passwords still work"
          icon={<ShieldAlert />}
          bodyClass="flex flex-col"
        >
          <p className="text-sm text-ink-muted">
            Every account except root can still log in with a password. Root logs in with these keys, so you will not be
            locked out.
          </p>
          <ul className="mt-4 space-y-2">
            {keys.map((k) => (
              <li
                key={k.name}
                className="flex items-center gap-3 rounded-xl border-card border-edge bg-surface px-3.5 py-2.5"
              >
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium">{k.name}</div>
                  <div className="truncate font-mono text-xs text-ink-faint">
                    {k.type} {k.print}
                  </div>
                </div>
              </li>
            ))}
          </ul>
          <div className="mt-auto flex items-center gap-4 pt-5">
            <Button>Switch to keys only</Button>
          </div>
        </Card>
      </Row>
      <Row>
        <Card
          title="Who is connected"
          icon={<MonitorSmartphone />}
          actions={<span className="text-sm text-ink-faint">{sessions.length} sessions</span>}
        >
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line">
                <tr>
                  <Th>Account</Th>
                  <Th>From</Th>
                  <Th>Using</Th>
                  <Th right>Since</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {sessions.map((s) => (
                  <tr key={s.user + s.since}>
                    <Td className="font-medium">{s.user}</Td>
                    <Td className="tabular-nums text-ink-muted">{s.from}</Td>
                    <Td className="text-ink-muted">{s.tty === "SFTP" ? "SFTP" : `Terminal ${s.tty}`}</Td>
                    <Td right className="text-ink-muted">
                      {s.since}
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
