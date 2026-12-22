import { CircleAlert, CircleCheck, ListChecks, RefreshCw, TriangleAlert, Wrench } from "lucide-react";
import { Dial } from "../../charts";
import { Button, Card, Row } from "../../ui";
import { SecurityTop } from "./common";

type Status = "pass" | "warn" | "fail";

/** The panel's thirteen checks, in its own order, with the details it writes. */
const checks: { title: string; status: Status; detail: string; fix?: string }[] = [
  { title: "Firewall is on", status: "pass", detail: "Only allowed ports are open." },
  {
    title: "Password guessing is blocked (Fail2ban)",
    status: "pass",
    detail: "Watching SSH, panel and WordPress logins.",
  },
  { title: "Root cannot log in with a password", status: "pass", detail: "Root logs in with its 2 SSH keys only." },
  {
    title: "SSH uses keys, not passwords",
    status: "warn",
    detail: "SSH accepts passwords for every account.",
    fix: "Keys only",
  },
  {
    title: "Security updates install automatically",
    status: "pass",
    detail: "Ubuntu installs security fixes every day on its own.",
  },
  {
    title: "No security updates waiting",
    status: "fail",
    detail: "3 security updates are waiting (7 updates in total).",
    fix: "Install updates",
  },
  { title: "No restart pending", status: "pass", detail: "The server runs its latest installed kernel and libraries." },
  { title: "Databases are not open to the internet", status: "pass", detail: "MariaDB listens on this server only." },
  { title: "No unexpected open ports", status: "pass", detail: "Every listening service is behind the firewall." },
  { title: "Website certificates are valid", status: "fail", detail: "Needs attention: blog.example, shop.example." },
  { title: "Websites run supported PHP versions", status: "pass", detail: "Every website gets PHP security fixes." },
  { title: "No website files writable by everyone", status: "pass", detail: "File permissions are safe." },
  { title: "Websites are scanned for malware", status: "pass", detail: "Last scan today at 03:12, nothing found." },
];

const icon = {
  pass: <CircleCheck size={18} className="text-green" />,
  warn: <TriangleAlert size={18} className="text-amber" />,
  fail: <CircleAlert size={18} className="text-red" />,
};

export default function SecurityScore() {
  const count = (st: Status) => checks.filter((c) => c.status === st).length;
  const toFix = [...checks.filter((c) => c.status === "fail"), ...checks.filter((c) => c.status === "warn")];
  return (
    <>
      <SecurityTop
        current="Score"
        actions={
          <Button variant="secondary" icon={<RefreshCw size={16} />}>
            Check again
          </Button>
        }
      />
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-4"
          title="Security score"
          icon={<ListChecks />}
          actions={<span className="text-sm text-ink-faint">5 min ago</span>}
        >
          <div className="pt-2">
            <Dial value={88} label="Good" />
          </div>
          <div className="mt-6 grid grid-cols-3 gap-3 text-center">
            <div className="rounded-xl bg-green-soft px-2 py-3">
              <div className="text-xl font-medium text-green">{count("pass")}</div>
              <div className="text-xs text-green">Passing</div>
            </div>
            <div className="rounded-xl bg-amber-soft px-2 py-3">
              <div className="text-xl font-medium text-amber">{count("warn")}</div>
              <div className="text-xs text-amber">To improve</div>
            </div>
            <div className="rounded-xl bg-red-soft px-2 py-3">
              <div className="text-xl font-medium text-red">{count("fail")}</div>
              <div className="text-xs text-red">To fix</div>
            </div>
          </div>
          <p className="mt-4 text-center text-sm text-ink-muted">Install the 3 security updates to reach 93.</p>
        </Card>
        <Card
          className="xl:col-span-8"
          follow
          wash="warm"
          title="Fix these first"
          icon={<Wrench />}
          bodyClass="flex flex-col"
        >
          <ul className="flex flex-1 flex-col justify-between gap-3">
            {toFix.map((c) => (
              <li
                key={c.title}
                className="flex flex-wrap items-center gap-4 rounded-xl border-card border-edge bg-surface px-4 py-3"
              >
                <span className="shrink-0">{icon[c.status]}</span>
                <div className="min-w-0 flex-1 basis-60">
                  <div className="text-sm font-medium">{c.title}</div>
                  <div className="mt-0.5 text-sm text-ink-muted">{c.detail}</div>
                </div>
                {c.fix ? (
                  <Button size="sm">{c.fix}</Button>
                ) : (
                  <Button size="sm" variant="secondary">
                    See websites
                  </Button>
                )}
              </li>
            ))}
          </ul>
        </Card>
      </Row>
      <Row>
        <Card
          title="Every check"
          icon={<ListChecks />}
          actions={<span className="text-sm text-ink-faint">{checks.length} checks</span>}
        >
          <ul className="grid grid-cols-1 gap-x-10 lg:grid-cols-2">
            {checks.map((c) => (
              <li key={c.title} className="flex gap-3 border-b border-line py-3.5">
                <span className="mt-0.5 shrink-0">{icon[c.status]}</span>
                <div className="min-w-0">
                  <div className="text-sm font-medium">{c.title}</div>
                  <div className="mt-0.5 text-sm text-ink-muted">{c.detail}</div>
                </div>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
