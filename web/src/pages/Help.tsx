import { ReactNode, useMemo, useState } from "react";
import { ChevronDown, Search } from "lucide-react";
import { Card } from "../components/ui";
import { navigate } from "../router";
import { useIsAdmin } from "../session";

type Guide = { id: string; title: string; admin?: boolean; keywords: string; body: ReactNode };

function Steps({ children }: { children: ReactNode }) {
  return <ol className="list-decimal space-y-2 pl-5 marker:text-ink-faint">{children}</ol>;
}

function Tip({ children }: { children: ReactNode }) {
  return <p className="rounded-control border border-accent/30 bg-accent/10 px-3.5 py-2.5 text-[rgb(178_218_252)]">{children}</p>;
}

function Go({ to, children }: { to: string; children: ReactNode }) {
  return (
    <button type="button" className="font-medium text-accent hover:underline" onClick={() => navigate(to)}>
      {children}
    </button>
  );
}

function Code({ children }: { children: ReactNode }) {
  return <code className="rounded bg-surface-sunken px-1.5 py-0.5 font-mono text-[0.85em] text-ink">{children}</code>;
}

const guides: Guide[] = [
  {
    id: "website",
    title: "Add a website and point your domain to it",
    keywords: "site domain dns a record add create new website",
    body: (
      <>
        <Steps>
          <li>
            Open <Go to="/sites">Websites</Go> and choose <b>Add site</b>. Type your domain (for example <Code>example.com</Code>) and pick the PHP
            version.
          </li>
          <li>
            At the company where you bought the domain, open its DNS settings and create an <b>A record</b> for the domain (and for <Code>www</Code>)
            pointing to this server's IP address. If the server has an IPv6 address, add an <b>AAAA record</b> too.
          </li>
          <li>Wait until the domain opens the "Your site is ready" page. DNS changes usually take a few minutes, sometimes up to a few hours.</li>
        </Steps>
        <Tip>Each website gets its own system user and its own PHP, so a problem in one site cannot reach the others.</Tip>
      </>
    ),
  },
  {
    id: "https",
    title: "Turn on HTTPS (the padlock)",
    keywords: "ssl https certificate lets encrypt padlock secure upload own certificate",
    body: (
      <>
        <Steps>
          <li>Make sure the domain already opens your site (see the guide above).</li>
          <li>
            Open the website and, in the <b>HTTPS</b> card, choose <b>Get free certificate</b>. It is ready in about a minute and renews by itself.
          </li>
          <li>
            Turn on <b>Always use HTTPS</b> so visitors are moved to the secure address.
          </li>
        </Steps>
        <p>
          Bought a certificate elsewhere? Choose <b>Upload your own</b> and paste the certificate, private key and chain. You renew those yourself; the
          panel warns you before they expire.
        </p>
      </>
    ),
  },
  {
    id: "wordpress",
    title: "Install WordPress",
    keywords: "wordpress wp install blog plugins themes update login",
    body: (
      <>
        <Steps>
          <li>
            Open the website, go to the <b>WordPress</b> tab and choose <b>Install WordPress</b>.
          </li>
          <li>Enter the site title, an admin username (not "admin") and your email. The panel creates the database and installs everything.</li>
          <li>
            Save the admin password it shows. Later, <b>Open wp-admin</b> signs you in with one click.
          </li>
        </Steps>
        <p>The same tab updates WordPress, plugins and themes, checks the core files for changes, and can turn on maintenance mode.</p>
      </>
    ),
  },
  {
    id: "files",
    title: "Upload and edit files",
    keywords: "files upload ftp sftp file manager edit zip extract",
    body: (
      <>
        <p>
          The <b>Files</b> tab of a website is a file manager: upload files (or a .zip and extract it), create folders, rename, and edit text files in
          your browser. Your website's files live in the <Code>public</Code> folder.
        </p>
        <p>
          For many files, use an SFTP program such as FileZilla or WinSCP: add your SSH key on the <b>SSH &amp; SFTP</b> tab, then connect to the
          server with the site's system user. SFTP users only see their own website.
        </p>
      </>
    ),
  },
  {
    id: "databases",
    title: "Databases and phpMyAdmin",
    keywords: "database mysql mariadb phpmyadmin import export sql user password",
    body: (
      <>
        <Steps>
          <li>
            On a website's <b>Databases</b> tab, choose <b>New database</b>. The panel can create a user for it at the same time and shows the password
            once. Your app connects to host <Code>localhost</Code>.
          </li>
          <li>
            <b>Import</b> loads a .sql or .sql.gz file; <b>Export</b> downloads a copy.
          </li>
          <li>
            <b>Open phpMyAdmin</b> (or <b>Browse</b> next to a database) opens phpMyAdmin already signed in, with a temporary login that can only see
            this website's databases. An owner or admin sets phpMyAdmin up once with <b>Set up phpMyAdmin</b>.
          </li>
        </Steps>
      </>
    ),
  },
  {
    id: "php",
    title: "Change PHP version and limits",
    keywords: "php version memory upload size limit max execution time errors",
    body: (
      <p>
        On a website's <b>Overview</b>, change the PHP version, or the limits in <b>PHP limits</b>: memory per page, the largest upload, how long a
        page may run, and whether errors are shown. Showing errors is useful while fixing a problem; turn it off afterwards, because visitors see
        them too.
      </p>
    ),
  },
  {
    id: "cron",
    title: "Scheduled tasks (cron jobs)",
    keywords: "cron schedule task job every minute hourly daily",
    body: (
      <p>
        On a website's <b>Cron jobs</b> tab, choose <b>New job</b>, add a command and how often it runs (for example every 5 minutes). It runs as the website's user, never
        as root. <b>Run now</b> tries it straight away and shows its output.
      </p>
    ),
  },
  {
    id: "backups",
    title: "Backups and restoring a website",
    admin: true,
    keywords: "backup restore schedule s3 sftp snapshot undo",
    body: (
      <>
        <Steps>
          <li>
            In <Go to="/backups">Backups</Go>, add a destination: this server (quick, but lost if the server is lost), S3-compatible storage, or
            another server over SFTP. <b>Save the backup password it shows</b>: without it, backups cannot be opened.
          </li>
          <li>Create a plan: which websites, what time each day, and how many backups to keep.</li>
          <li>
            To restore, open the website's <b>Backups</b> tab, pick a backup and choose the whole site, some files, or databases. The panel takes a
            safety backup first, so a restore can always be undone.
          </li>
        </Steps>
      </>
    ),
  },
  {
    id: "security",
    title: "Keep the server secure",
    admin: true,
    keywords: "security firewall fail2ban malware scan ssh score updates",
    body: (
      <>
        <p>
          <Go to="/security">Security</Go> gives the server a score and one-click fixes. Aim for 90 or more:
        </p>
        <ul className="list-disc space-y-1.5 pl-5 marker:text-ink-faint">
          <li>
            <b>Firewall</b>: only the ports you need are open. Changes undo themselves after 60 seconds unless you confirm them, so you cannot lock
            yourself out by mistake.
          </li>
          <li>
            <b>Blocked attackers</b> (Fail2ban): addresses that keep guessing passwords are blocked for a while.
          </li>
          <li>
            <b>Malware scans</b> run every night; suspicious files can be quarantined and restored.
          </li>
          <li>
            <b>Updates</b>: turn on automatic security updates.
          </li>
        </ul>
      </>
    ),
  },
  {
    id: "users",
    title: "Give someone access to one website",
    admin: true,
    keywords: "users roles access developer site manager viewer team",
    body: (
      <p>
        In <Go to="/users">Users</Go>, choose <b>Add user</b>, enter their email, pick <b>Site manager</b> (can change chosen websites) or{" "}
        <b>Viewer</b> (can only look), and tick the websites. They get a temporary password and choose their own when they first sign in. Admins can
        manage the whole server.
      </p>
    ),
  },
  {
    id: "account",
    title: "Your password, two-step login and why the panel asks for your password",
    keywords: "password two step 2fa totp authenticator recovery codes confirm sessions",
    body: (
      <>
        <p>
          In <Go to="/settings/security">Account security</Go> you can change your password, see where you are signed in, and create new recovery
          codes. Keep the recovery codes somewhere safe: they let you sign in if you lose your phone.
        </p>
        <p>
          For risky actions (deleting a website, changing the firewall, managing users, restoring a backup) the panel asks for your password again if
          you have not entered it in the last 10 minutes. This protects your server if someone else gets hold of your open browser.
        </p>
      </>
    ),
  },
  {
    id: "locked-out",
    title: "Locked out? Recover access as root",
    admin: true,
    keywords: "forgot password locked out lost phone recovery ssh root reset firewall",
    body: (
      <>
        <p>Sign in to the server over SSH (or the VNC console of your VPS) as root, then:</p>
        <ul className="list-disc space-y-1.5 pl-5 marker:text-ink-faint">
          <li>
            Forgot the owner password: <Code>skpanel admin reset-password</Code>
          </li>
          <li>
            Lost your phone and recovery codes: <Code>skpanel admin disable-2fa</Code>, then set up two-step login again
          </li>
          <li>
            Check what is wrong with the panel: <Code>skpanel doctor</Code>
          </li>
        </ul>
      </>
    ),
  },
  {
    id: "support",
    title: "Get help from SeekaHost support",
    keywords: "support help ticket problem broken error diagnostics support file bundle",
    body: (
      <p>
        On the <Go to="/">Overview</Go> page, choose <b>Download support file</b> (or run <Code>skpanel support-bundle</Code> as root) and attach it to
        your support ticket. It shows support what is going on: health checks, service states and recent logs. Passwords, keys and tokens are removed,
        and your website files, databases and backups are never included.
      </p>
    ),
  },
];

export default function Help() {
  const isAdmin = useIsAdmin();
  const [query, setQuery] = useState("");
  const [open, setOpen] = useState<string | undefined>("website");
  const visible = useMemo(() => {
    const q = query.trim().toLowerCase();
    return guides.filter((g) => (isAdmin || !g.admin) && (!q || (g.title + " " + g.keywords).toLowerCase().includes(q)));
  }, [query, isAdmin]);

  return (
    <div className="space-y-5">
      <div className="relative">
        <Search size={16} className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-ink-faint" aria-hidden />
        <input
          type="search"
          aria-label="Search the guides"
          placeholder="Search the guides, for example “HTTPS” or “backup”"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="block h-11 w-full rounded-control border border-line bg-surface-sunken pl-10 pr-3.5 text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
        />
      </div>
      <Card>
        {visible.length === 0 ? (
          <p className="text-sm text-ink-muted">No guide matches “{query}”. Try another word, or download a support file on the Overview page.</p>
        ) : (
          <ul className="divide-y divide-line">
            {visible.map((g) => {
              const expanded = open === g.id || query.trim() !== "";
              return (
                <li key={g.id}>
                  <button
                    type="button"
                    aria-expanded={expanded}
                    aria-controls={`guide-${g.id}`}
                    onClick={() => setOpen(open === g.id ? undefined : g.id)}
                    className="flex w-full items-center justify-between gap-4 py-4 text-left text-sm font-medium text-ink hover:text-accent"
                  >
                    {g.title}
                    <ChevronDown size={16} className={`shrink-0 text-ink-faint transition-transform ${expanded ? "rotate-180" : ""}`} aria-hidden />
                  </button>
                  {expanded && (
                    <div id={`guide-${g.id}`} className="space-y-3 pb-5 text-sm leading-relaxed text-ink-muted">
                      {g.body}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        )}
      </Card>
    </div>
  );
}
