import { ChevronRight, Download, LifeBuoy } from "lucide-react";
import { Button, Card, PageHeader, Row, SearchBox } from "../ui";

/** The panel's guide categories, each with its first guides (web/src/help/articles). */
const groups: { name: string; count: number; titles: string[] }[] = [
  {
    name: "Websites",
    count: 19,
    titles: ["Run a Node.js or Python app", "Start, stop or restart an app", "Set environment variables for an app"],
  },
  {
    name: "WordPress",
    count: 8,
    titles: ["Install WordPress", "Sign in to wp-admin with one click", "Update WordPress, plugins and themes"],
  },
  { name: "Files", count: 6, titles: ["The file manager", "Upload files", "Zip and unzip files"] },
  {
    name: "Databases",
    count: 7,
    titles: ["Create a database", "Use a PostgreSQL database", "Import a database (.sql file)"],
  },
  {
    name: "Cron jobs",
    count: 3,
    titles: ["Run a task on a schedule (cron jobs)", "Cron schedule expressions explained", "See what a cron job did"],
  },
  {
    name: "SSH & SFTP",
    count: 4,
    titles: [
      "Connect with SFTP (FileZilla or WinSCP)",
      "SSH keys: create one and add it",
      "Login access: no access, SFTP only or SSH shell",
    ],
  },
  {
    name: "Backups",
    count: 7,
    titles: ["How backups work", "Add a backup destination", "Restore a website from a backup"],
  },
  {
    name: "Security",
    count: 7,
    titles: ["The security score", "The firewall", "Blocking password guessers (Fail2ban)"],
  },
  { name: "Monitoring & alerts", count: 6, titles: ["Monitoring charts", "Read the logs", "Alert rules"] },
  {
    name: "Users & account",
    count: 6,
    titles: ["Add a user (for example a developer)", "Change your password", "Recovery codes"],
  },
  {
    name: "Troubleshooting",
    count: 10,
    titles: [
      "My website does not open",
      "Getting an HTTPS certificate fails",
      "502 Bad Gateway or 504 Gateway Timeout",
    ],
  },
  {
    name: "Panel",
    count: 4,
    titles: ["Panel updates", "The server terminal (root)", "Commands for root (SSH or VNC console)"],
  },
];

const start = [
  "What this panel does",
  "Find your way around",
  "Claim the server and sign in for the first time",
  "Two-step login (authenticator codes)",
  "Why the panel asks for your password again",
  "Roles: owner, admin, site manager and viewer",
];

function Guide({ title }: { title: string }) {
  return (
    <li>
      <a
        href="#help"
        title={title}
        className="group flex items-center justify-between gap-3 py-2.5 text-sm hover:text-brand"
      >
        <span className="min-w-0 truncate">{title}</span>
        <ChevronRight size={16} className="shrink-0 text-ink-faint group-hover:text-brand" />
      </a>
    </li>
  );
}

export default function Help() {
  return (
    <>
      <PageHeader title="Help" />
      <SearchBox placeholder="Filter the guides, for example “HTTPS” or “backup”" className="max-w-2xl" />
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Getting started"
          actions={<span className="text-sm text-ink-faint">6 guides</span>}
        >
          <ul className="grid grid-cols-1 gap-x-10 divide-line md:grid-cols-2 [&>li]:border-b [&>li]:border-line">
            {start.map((t) => (
              <Guide key={t} title={t} />
            ))}
          </ul>
        </Card>
        <Card
          className="xl:col-span-4"
          follow
          wash="brand"
          title="Need help?"
          icon={<LifeBuoy />}
          bodyClass="flex flex-col"
        >
          <p className="text-sm text-ink-muted">
            Send SeekaHost support a file that shows what is going on. Passwords, keys and tokens are removed.
          </p>
          <div className="mt-auto pt-5">
            <Button icon={<Download size={16} />}>Download support file</Button>
          </div>
        </Card>
      </Row>
      <div className="mt-6 grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3">
        {groups.map((g) => (
          <Card key={g.name} title={g.name} actions={<span className="text-sm text-ink-faint">{g.count}</span>}>
            <ul className="-my-2.5 divide-y divide-line">
              {g.titles.map((t) => (
                <Guide key={t} title={t} />
              ))}
            </ul>
          </Card>
        ))}
      </div>
    </>
  );
}
