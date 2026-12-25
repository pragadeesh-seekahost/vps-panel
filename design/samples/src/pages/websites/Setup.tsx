import { Check, CheckCircle2, Circle, Loader2, Lock } from "lucide-react";
import { ReactNode } from "react";
import { Badge, Button, Card, PageHeader, Row, Toggle } from "../../ui";

/* The Websites page before the web server is installed: Ubuntu 24.04, where PHP 8.3 ships with the system. */

const phpVersions = [
  { v: "8.1", on: false },
  { v: "8.2", on: false },
  { v: "8.3", on: true, native: true },
  { v: "8.4", on: false },
  { v: "8.5", on: false },
];

function Mark({ text, tone }: { text: string; tone: string }) {
  return (
    <span className={`flex h-10 w-10 shrink-0 items-center justify-center rounded-xl text-sm font-medium ${tone}`}>
      {text}
    </span>
  );
}

const marks = {
  nginx: <Mark text="Nx" tone="bg-green-soft text-green" />,
  php: <Mark text="P" tone="bg-violet-soft text-violet" />,
  mariadb: <Mark text="Ma" tone="bg-amber-soft text-amber" />,
  postgres: <Mark text="Pg" tone="bg-brand-soft text-brand-strong" />,
};

/** One thing to install: its mark, name and what it is for, with its switch on the right. */
function Part({
  mark,
  name,
  about,
  control,
  children,
}: {
  mark: ReactNode;
  name: string;
  about: string;
  control: ReactNode;
  children?: ReactNode;
}) {
  return (
    <li className="flex gap-4 py-5 first:pt-1 last:pb-1">
      {mark}
      <div className="min-w-0 flex-1">
        <div className="flex items-start justify-between gap-4">
          <div>
            <div className="text-sm font-medium text-ink">{name}</div>
            <p className="mt-0.5 text-sm text-ink-muted">{about}</p>
          </div>
          <div className="pt-0.5">{control}</div>
        </div>
        {children}
      </div>
    </li>
  );
}

/** PHP versions as pills: more than one can be chosen, and each website picks its own later. */
function VersionPills() {
  return (
    <div className="mt-3.5 flex flex-wrap gap-2" role="group" aria-label="PHP versions">
      {phpVersions.map((p) => (
        <button
          key={p.v}
          aria-pressed={p.on}
          className={`inline-flex h-9 items-center gap-1.5 rounded-full border px-3.5 text-sm transition-colors ${
            p.on
              ? "border-brand bg-brand-tint font-medium text-brand-strong"
              : "border-line-strong bg-surface text-ink hover:bg-surface-muted"
          }`}
        >
          {p.on && <Check size={14} strokeWidth={2.5} aria-hidden />}
          PHP {p.v}
          {p.native && <span className="text-xs font-normal text-ink-muted">recommended</span>}
        </button>
      ))}
    </div>
  );
}

function Always() {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-ink-muted">
      <Lock size={13} aria-hidden /> Always included
    </span>
  );
}

const hosts = ["WordPress", "PHP sites and Laravel", "Node.js apps", "Python apps", "Static sites"];

function ChoiceList() {
  return (
    <ul className="divide-y divide-line">
      <Part mark={marks.nginx} name="Nginx" about="The web server that answers your visitors." control={<Always />} />
      <Part
        mark={marks.php}
        name="PHP"
        about="Runs WordPress, Laravel and other PHP sites. Choose one or more versions."
        control={<Toggle on label="Install PHP" />}
      >
        <VersionPills />
      </Part>
      <Part
        mark={marks.mariadb}
        name="MariaDB"
        about="The database most websites need, WordPress included."
        control={<Toggle on label="Install MariaDB" />}
      />
      <Part
        mark={marks.postgres}
        name="PostgreSQL"
        about="For apps built on PostgreSQL. You can add it later."
        control={<Toggle on={false} label="Install PostgreSQL" />}
      />
    </ul>
  );
}

/* ---------- Option A: what to install on the left, the plan on the right ---------- */

export default function SetupA() {
  return (
    <>
      <PageHeader title="Websites" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Choose what to install">
          <ChoiceList />
        </Card>
        <Card className="xl:col-span-4" follow wash="brand" bodyClass="flex flex-col" title="Your web server">
          <Plan />
        </Card>
      </Row>
    </>
  );
}

function Plan() {
  return (
    <>
      <ul className="space-y-2.5">
        {["Nginx", "PHP 8.3", "MariaDB"].map((n) => (
          <li key={n} className="flex items-center gap-2.5 text-sm text-ink">
            <CheckCircle2 size={17} className="text-brand" aria-hidden /> {n}
          </li>
        ))}
      </ul>
      <div className="mt-6 border-t border-line pt-5">
        <div className="text-sm font-medium text-ink">Ready to host</div>
        <div className="mt-3 flex flex-wrap gap-1.5">
          {hosts.map((h) => (
            <Badge key={h}>{h}</Badge>
          ))}
        </div>
      </div>
      <div className="mt-auto pt-8">
        <Button className="w-full">Install web server</Button>
        <p className="mt-3 text-center text-xs text-ink-muted">Takes a few minutes. You can add more later.</p>
      </div>
    </>
  );
}

/* ---------- Option B: start from what you want to host ---------- */

const presets = [
  {
    name: "WordPress and PHP sites",
    about: "Nginx, PHP 8.3 and MariaDB",
    on: true,
    tag: "Recommended",
  },
  { name: "Apps only", about: "Nginx, for Node.js, Python and static sites", on: false },
  { name: "Everything", about: "Nginx, PHP 8.3, MariaDB and PostgreSQL", on: false },
];

export function SetupB() {
  return (
    <>
      <PageHeader title="Websites" />
      <Card title="Set up the web server">
        <p className="-mt-1 mb-5 text-sm text-ink-muted">What will this server host? You can add more at any time.</p>
        <div className="grid gap-3 lg:grid-cols-3" role="radiogroup" aria-label="What to install">
          {presets.map((p) => (
            <button
              key={p.name}
              role="radio"
              aria-checked={p.on}
              className={`relative flex flex-col items-start rounded-2xl border p-5 text-left transition-colors ${
                p.on ? "border-brand bg-brand-tint ring-1 ring-brand" : "border-edge bg-surface hover:bg-surface-muted"
              }`}
            >
              <span
                className={`absolute right-4 top-4 flex h-5 w-5 items-center justify-center rounded-full border ${
                  p.on ? "border-brand bg-brand text-white" : "border-line-strong"
                }`}
                aria-hidden
              >
                {p.on && <Check size={12} strokeWidth={3} />}
              </span>
              <div className="pr-8 text-sm font-medium text-ink">{p.name}</div>
              <p className="mt-1 text-sm text-ink-muted">{p.about}</p>
              {p.tag && (
                <div className="mt-3">
                  <Badge tone="brand">{p.tag}</Badge>
                </div>
              )}
            </button>
          ))}
        </div>

        <details className="group mt-5 rounded-2xl border border-edge">
          <summary className="flex cursor-pointer list-none items-center justify-between px-5 py-3.5 text-sm font-medium text-ink">
            Change versions and databases
            <span className="text-xs font-normal text-ink-muted group-open:hidden">PHP 8.3, MariaDB</span>
          </summary>
          <div className="border-t border-line px-5 pb-4 pt-2">
            <ChoiceList />
          </div>
        </details>

        <div className="mt-6 flex flex-wrap items-center gap-4">
          <Button>Install web server</Button>
          <span className="text-sm text-ink-muted">Takes a few minutes.</span>
        </div>
      </Card>
    </>
  );
}

/* ---------- While it installs (both options) ---------- */

const steps = [
  { name: "Install Nginx", state: "done" },
  { name: "Install PHP 8.3", state: "active" },
  { name: "Install MariaDB", state: "waiting" },
];

export function SetupInstalling() {
  return (
    <>
      <PageHeader title="Websites" />
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Installing the web server"
          actions={<Badge tone="brand">Step 2 of 3</Badge>}
        >
          <div className="h-1.5 overflow-hidden rounded-full bg-track">
            <div className="h-full w-1/2 rounded-full bg-brand transition-all" />
          </div>
          <ol className="mt-5 space-y-3">
            {steps.map((s) => (
              <li key={s.name} className="flex items-center gap-3 text-sm">
                {s.state === "done" && <CheckCircle2 size={18} className="text-green" aria-label="done" />}
                {s.state === "active" && (
                  <Loader2 size={18} className="animate-spin text-brand" aria-label="in progress" />
                )}
                {s.state === "waiting" && <Circle size={18} className="text-ink-faint" aria-label="waiting" />}
                <span className={s.state === "waiting" ? "text-ink-muted" : "text-ink"}>{s.name}</span>
              </li>
            ))}
          </ol>
          <details className="mt-5">
            <summary className="cursor-pointer text-sm text-brand">Show details</summary>
            <pre className="mt-3 max-h-48 overflow-auto rounded-xl bg-surface-muted p-4 font-mono text-[12.5px] leading-6 text-ink-muted ring-1 ring-inset ring-line">
              {
                "Downloading and installing packages; this can take a few minutes.\nGet:1 http://archive.ubuntu.com/ubuntu noble/main amd64 php8.3-fpm\nGet:2 http://archive.ubuntu.com/ubuntu noble/main amd64 php8.3-mysql\nSetting up php8.3-fpm (8.3.6-0ubuntu0.24.04.5) ..."
              }
            </pre>
          </details>
        </Card>
        <Card className="xl:col-span-4" follow title="While you wait">
          <p className="text-sm text-ink-muted">
            You can leave this page. The install carries on, and this page shows the result when you come back.
          </p>
          <p className="mt-4 text-sm text-ink-muted">
            Next, you will add your first website and get its free HTTPS certificate.
          </p>
        </Card>
      </Row>
    </>
  );
}
