import { Ban, Eye, Settings2 } from "lucide-react";
import { Badge, Button, Card, Input, Row, Toggle } from "../../ui";
import { SecurityTop } from "./common";

const jails = [
  { name: "SSH logins", watches: "Wrong passwords or keys over SSH and SFTP", now: 3, total: 412 },
  { name: "Panel sign-ins", watches: "Failed sign-ins to this panel", now: 0, total: 6 },
  {
    name: "WordPress logins",
    watches: "Failed wp-login.php logins and XML-RPC abuse on every site",
    now: 1,
    total: 58,
  },
  { name: "Repeat offenders", watches: "Addresses banned again and again get a week-long ban", now: 1, total: 9 },
];

const banned = [
  { ip: "45.155.205.233", jail: "SSH logins", left: "52 min left" },
  { ip: "203.0.113.77", jail: "SSH logins", left: "38 min left" },
  { ip: "192.0.2.140", jail: "SSH logins", left: "11 min left" },
  { ip: "198.18.0.66", jail: "WordPress logins", left: "47 min left" },
  { ip: "100.64.12.9", jail: "Repeat offenders", left: "6 days left" },
];

export default function Fail2ban() {
  return (
    <>
      <SecurityTop
        current="Fail2ban"
        status={
          <Badge tone="green" dot>
            Running
          </Badge>
        }
      />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="Watching" icon={<Eye />}>
          <ul className="divide-y divide-line">
            {jails.map((j) => (
              <li key={j.name} className="flex items-center gap-4 py-4 first:pt-0 last:pb-0">
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium">{j.name}</div>
                  <div className="mt-0.5 text-sm text-ink-muted">{j.watches}</div>
                </div>
                <div className="w-20 shrink-0 text-right">
                  <div className={`text-md font-medium tabular-nums ${j.now ? "text-red" : "text-ink"}`}>{j.now}</div>
                  <div className="text-xs text-ink-faint">banned now</div>
                </div>
                <div className="w-20 shrink-0 text-right">
                  <div className="text-md font-medium tabular-nums">{j.total}</div>
                  <div className="text-xs text-ink-faint">in total</div>
                </div>
                <Toggle on label={`Watch ${j.name}`} />
              </li>
            ))}
          </ul>
        </Card>
        <Card
          className="xl:col-span-5"
          follow
          wash="warm"
          title="Banned now"
          icon={<Ban />}
          actions={<Badge tone="red">{banned.length}</Badge>}
        >
          <ul className="space-y-3">
            {banned.map((b) => (
              <li
                key={b.ip}
                className="flex items-center gap-3 rounded-xl border-card border-edge bg-surface px-4 py-3"
              >
                <div className="min-w-0 flex-1">
                  <div className="text-sm font-medium tabular-nums">{b.ip}</div>
                  <div className="text-xs text-ink-faint">
                    {b.jail}, {b.left}
                  </div>
                </div>
                <Button size="sm" variant="secondary">
                  Unban
                </Button>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
      <Row>
        <Card title="Settings" icon={<Settings2 />}>
          <div className="grid grid-cols-1 gap-5 md:grid-cols-2 xl:grid-cols-4">
            <Input label="Failed attempts before a ban" value="5" />
            <Input label="Counting window" value="10" suffix="minutes" />
            <Input label="Ban time" value="1" suffix="hour" />
            <Input label="Never ban" value="198.51.100.24" />
          </div>
          <div className="mt-5">
            <Button variant="secondary">Save</Button>
          </div>
        </Card>
      </Row>
    </>
  );
}
