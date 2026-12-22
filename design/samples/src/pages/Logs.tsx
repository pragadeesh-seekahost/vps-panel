import { CircleAlert, ListFilter, Play } from "lucide-react";
import {
  Badge,
  Button,
  Card,
  Meter,
  PageHeader,
  Row,
  SearchBox,
  SegmentBar,
  Select,
  Tone,
} from "../ui";

type Level = "error" | "warn" | "info";
const levelTone: Record<Level, Tone> = {
  error: "red",
  warn: "amber",
  info: "grey",
};
const levelName: Record<Level, string> = {
  error: "Error",
  warn: "Warning",
  info: "Info",
};

/** The newest lines first, as the system journal gives them for "info and above". */
const lines: { time: string; level: Level; source: string; text: string }[] = [
  {
    time: "14:32:08",
    level: "warn",
    source: "sshd",
    text: "Failed password for root from 45.155.205.233 port 51022 ssh2",
  },
  {
    time: "14:32:05",
    level: "info",
    source: "fail2ban",
    text: "[sshd] Ban 45.155.205.233",
  },
  {
    time: "14:31:47",
    level: "warn",
    source: "sshd",
    text: "Failed password for invalid user admin from 45.155.205.233 port 50814 ssh2",
  },
  {
    time: "14:28:19",
    level: "info",
    source: "nginx",
    text: "Reloaded nginx: configuration test passed",
  },
  {
    time: "14:26:02",
    level: "error",
    source: "php8.3-fpm",
    text: "[pool s_blog] server reached pm.max_children setting (5), consider raising it",
  },
  {
    time: "14:20:00",
    level: "info",
    source: "CRON",
    text: "(s_seekahost_demo) CMD (php /var/www/seekahost-demo/wp-cron.php)",
  },
  {
    time: "14:15:41",
    level: "info",
    source: "skpanel",
    text: "Certificate for shop.example: renewal attempt 3 scheduled for 18:15",
  },
  {
    time: "14:15:40",
    level: "error",
    source: "certbot",
    text: "Challenge failed for shop.example: connection refused on port 80",
  },
  {
    time: "14:02:33",
    level: "info",
    source: "mariadb",
    text: "Aborted connection 1841 to db 's_shop' user 's_shop' (Got timeout reading communication packets)",
  },
  {
    time: "13:58:12",
    level: "info",
    source: "systemd",
    text: "Started redis-server.service - Advanced key-value store.",
  },
  {
    time: "13:58:10",
    level: "warn",
    source: "systemd",
    text: "redis-server.service: Main process exited, code=killed, status=9/KILL",
  },
  {
    time: "13:45:00",
    level: "info",
    source: "skpanel",
    text: "Malware scan finished: 41,882 files, nothing found",
  },
  {
    time: "13:40:26",
    level: "info",
    source: "sshd",
    text: "Accepted publickey for deploy from 198.51.100.24 port 50122 ssh2: ED25519",
  },
  {
    time: "13:21:09",
    level: "info",
    source: "node",
    text: "[shop.example] Listening on 127.0.0.1:3001",
  },
];

const errors = lines.filter((l) => l.level === "error");
const warnings = lines.filter((l) => l.level === "warn").length;
const bySource = Object.entries(
  lines.reduce<Record<string, number>>(
    (m, l) => ({ ...m, [l.source]: (m[l.source] ?? 0) + 1 }),
    {},
  ),
).sort((a, b) => b[1] - a[1]);

export default function Logs() {
  return (
    <>
      <PageHeader
        title="Logs"
        actions={
          <Button variant="secondary" icon={<Play size={16} />}>
            Go live
          </Button>
        }
      />
      <SegmentBar
        label="Level"
        current="Info and above"
        items={[
          { label: "Errors" },
          { label: "Warnings and errors" },
          { label: "Info and above" },
          { label: "Everything" },
        ]}
        trailing={
          <SearchBox
            placeholder="Search, e.g. failed password"
            className="w-72"
          />
        }
      />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8">
          <div className="flex flex-wrap items-center justify-between gap-3 pb-4">
            <div className="flex flex-wrap gap-2">
              <Select label="Source" value="All system logs" />
              <Select label="Time" value="Last hour" />
            </div>
            <span className="text-sm text-ink-faint">
              Newest first, 14 lines
            </span>
          </div>
          <div className="-mx-6 overflow-x-auto border-t border-line">
            <table className="w-full">
              <tbody className="divide-y divide-line">
                {lines.map((l, i) => (
                  <tr key={i} className="align-top hover:bg-surface-muted">
                    <td className="whitespace-nowrap py-3 pl-6 pr-4 text-sm tabular-nums text-ink-faint">
                      {l.time}
                    </td>
                    <td className="whitespace-nowrap px-2 py-3">
                      <Badge tone={levelTone[l.level]}>
                        {levelName[l.level]}
                      </Badge>
                    </td>
                    <td className="whitespace-nowrap px-4 py-3 text-sm text-brand-strong">
                      {l.source}
                    </td>
                    <td className="w-full py-3 pl-2 pr-6 font-mono text-[13px] leading-[22px] text-ink [overflow-wrap:anywhere]">
                      {l.text}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
        <div className="flex flex-col gap-6 xl:col-span-4">
          <Card
            wash="warm"
            title="Errors in these lines"
            icon={<CircleAlert />}
            actions={<Badge tone="red">{errors.length}</Badge>}
          >
            <ul className="space-y-4">
              {errors.map((l) => (
                <li
                  key={l.time}
                  className="rounded-xl border-card border-edge bg-surface p-4"
                >
                  <div className="flex items-center justify-between gap-3 text-sm">
                    <span className="font-medium text-brand-strong">
                      {l.source}
                    </span>
                    <span className="tabular-nums text-ink-faint">
                      {l.time}
                    </span>
                  </div>
                  <p className="mt-1.5 text-sm text-ink">{l.text}</p>
                </li>
              ))}
            </ul>
            <p className="mt-4 text-sm text-ink-muted">
              Also {warnings} warnings: 2 failed SSH passwords and redis-server
              being stopped.
            </p>
          </Card>
          <Card
            className="xl:flex-1"
            follow
            title="Lines by source"
            icon={<ListFilter />}
          >
            <ul className="space-y-3.5">
              {bySource.map(([src, n]) => (
                <li key={src}>
                  <button className="w-full text-left">
                    <div className="flex items-center justify-between text-sm">
                      <span className="text-ink">{src}</span>
                      <span className="tabular-nums text-ink-muted">{n}</span>
                    </div>
                    <div className="mt-1.5">
                      <Meter value={(n / bySource[0][1]) * 100} />
                    </div>
                  </button>
                </li>
              ))}
            </ul>
          </Card>
        </div>
      </Row>
    </>
  );
}
