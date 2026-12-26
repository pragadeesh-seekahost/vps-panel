import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ReactNode, useState } from "react";
import { Check, Layers, Loader2, Lock } from "lucide-react";
import { api, errorMessage, Job, StackStatus } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, OptionBoxes, Row, Toggle } from "../../components/ui";
import { phpEnded } from "./php";

type Choice = { php: string[]; mariadb: boolean; postgres: boolean };
type Preset = "php" | "apps" | "all";

const same = (a: Choice, b: Choice) =>
  a.mariadb === b.mariadb && a.postgres === b.postgres && a.php.join() === b.php.join();

/** The web server's first install: start from what the server will host, and fine-tune if wanted. */
export function StackSetup({ stack, busy }: { stack: StackStatus; busy: boolean }) {
  const native = stack.php.find((p) => p.native)?.version;
  const recommended = stack.php.find((p) => p.recommended && p.available)?.version ?? native;
  const firstPHP = recommended ? [recommended] : [];
  const presets: Record<Preset, Choice> = {
    php: { php: firstPHP, mariadb: true, postgres: false },
    apps: { php: [], mariadb: false, postgres: false },
    all: { php: firstPHP, mariadb: true, postgres: true },
  };
  const [choice, setChoice] = useState<Choice>(presets.php);
  const [jobId, setJobId] = useState<string>();
  const install = useMutation({
    mutationFn: () => api.installStack({ nginx: true, ...choice }),
    onSuccess: (r) => setJobId(r.job.id),
  });

  if (jobId || busy) return <Installing jobId={jobId} onBack={() => setJobId(undefined)} />;

  const preset = (Object.keys(presets) as Preset[]).find((k) => same(presets[k], choice)) ?? "own";
  const list = (names: string[]) =>
    names.length > 1 ? `${names.slice(0, -1).join(", ")} and ${names[names.length - 1]}` : names[0];
  const parts = (c: Choice) => [
    "Nginx",
    ...c.php.map((v) => `PHP ${v}`),
    ...(c.mariadb ? ["MariaDB"] : []),
    ...(c.postgres ? ["PostgreSQL"] : []),
  ];
  const togglePHP = (v: string) =>
    setChoice({
      ...choice,
      php: choice.php.includes(v) ? choice.php.filter((x) => x !== v) : [...choice.php, v].sort(),
    });

  return (
    <Card title="Set up the web server">
      <p className="-mt-1 mb-5 text-sm text-ink-muted">What will this server host? You can add more at any time.</p>
      <OptionBoxes<Preset | "own">
        label="What to install"
        className="lg:grid-cols-3"
        value={preset}
        onChange={(k) => k !== "own" && setChoice(presets[k])}
        options={[
          {
            value: "php",
            label: "WordPress and PHP sites",
            about: list(parts(presets.php)),
            badge: <Badge tone="brand">Recommended</Badge>,
          },
          { value: "apps", label: "Apps only", about: "Nginx, for Node.js, Python and static sites" },
          { value: "all", label: "Everything", about: list(parts(presets.all)) },
        ]}
      />

      <details className="group mt-5 rounded-xl border-card border-line">
        <summary className="flex cursor-pointer list-none items-center justify-between gap-4 rounded-xl px-5 py-3.5 text-sm font-medium text-ink">
          Change versions and databases
          <span className="text-right text-xs font-normal text-ink-muted group-open:hidden">
            {list(parts(choice).slice(1)) ?? "Nginx only"}
          </span>
        </summary>
        <ul className="divide-y divide-line border-t border-line px-5">
          <Part name="Nginx" about="The web server that answers your visitors." control={<Always />} />
          <Part name="PHP" about="Runs WordPress, Laravel and other PHP sites. Choose none, one or more versions.">
            <div className="mt-3 flex flex-wrap gap-2" role="group" aria-label="PHP versions">
              {stack.php
                .filter((p) => p.available)
                .map((p) => (
                  <VersionPill
                    key={p.version}
                    on={choice.php.includes(p.version)}
                    note={phpEnded(p) ? "no security fixes" : p.version === recommended ? "recommended" : undefined}
                    onClick={() => togglePHP(p.version)}
                  >
                    PHP {p.version}
                  </VersionPill>
                ))}
            </div>
            <PHPNotYet stack={stack} className="mt-3" />
            {choice.php.some((v) => v !== native) && (
              <p className="mt-3 text-xs text-ink-muted">
                Versions not shipped with {stack.system} come from the widely used{" "}
                <span className="font-mono">{stack.extra_php}</span> package archive.
              </p>
            )}
          </Part>
          <Part
            name="MariaDB"
            about="The database most websites need, WordPress included."
            control={
              <Toggle
                label="Install MariaDB"
                checked={choice.mariadb}
                onChange={(on) => setChoice({ ...choice, mariadb: on })}
              />
            }
          />
          <Part
            name="PostgreSQL"
            about="For apps built on PostgreSQL. You can add it later."
            control={
              <Toggle
                label="Install PostgreSQL"
                checked={choice.postgres}
                onChange={(on) => setChoice({ ...choice, postgres: on })}
              />
            }
          />
        </ul>
      </details>

      {install.isError && (
        <div className="mt-5">
          <Alert>{errorMessage(install.error)}</Alert>
        </div>
      )}
      <div className="mt-6 flex flex-wrap items-center gap-4">
        <Button disabled={install.isPending} onClick={() => install.mutate()}>
          Install web server
        </Button>
        <span className="text-sm text-ink-muted">Takes a few minutes.</span>
      </div>
    </Card>
  );
}

/** One part of the web server: its name and what it is for, with its control on the right. */
function Part({
  name,
  about,
  control,
  children,
}: {
  name: string;
  about: string;
  control?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <li className="py-4">
      <div className="flex items-start justify-between gap-4">
        <div>
          <div className="text-sm font-medium text-ink">{name}</div>
          <p className="mt-0.5 text-sm text-ink-muted">{about}</p>
        </div>
        {control && <div className="shrink-0 pt-0.5">{control}</div>}
      </div>
      {children}
    </li>
  );
}

function Always() {
  return (
    <span className="inline-flex items-center gap-1.5 text-xs text-ink-muted">
      <Lock size={13} aria-hidden /> Always included
    </span>
  );
}

function VersionPill({
  on,
  note,
  onClick,
  children,
}: {
  on: boolean;
  note?: string;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={`inline-flex h-9 items-center gap-1.5 rounded-full border px-3.5 text-sm transition-colors ${
        on
          ? "border-brand bg-brand-tint font-medium text-brand-strong"
          : "border-line-strong bg-surface text-ink hover:bg-surface-muted"
      }`}
    >
      {on && <Check size={14} strokeWidth={2.5} aria-hidden />}
      {children}
      {note && <span className="text-xs font-normal text-ink-muted">{note}</span>}
    </button>
  );
}

/**
 * The install in progress. Opened from another browser or after a reload there is no job to follow:
 * the page polls the stack and moves on by itself when the install ends.
 */
function Installing({ jobId, onBack }: { jobId?: string; onBack: () => void }) {
  const qc = useQueryClient();
  const [ended, setEnded] = useState<Job>();
  const job = useQuery({ queryKey: ["job", jobId], queryFn: () => api.job(jobId!), enabled: !!jobId }).data?.job;
  const done = job ? job.step + (job.state === "succeeded" ? 1 : 0) : 0;
  return (
    <Row className="xl:grid-cols-12">
      <Card
        className="xl:col-span-8"
        title="Installing the web server"
        actions={
          job?.state === "running" ? (
            <Badge tone="brand">
              Step {job.step + 1} of {job.steps.length}
            </Badge>
          ) : (
            ended && ended.state !== "succeeded" && <Badge tone="red">Stopped</Badge>
          )
        }
      >
        {jobId ? (
          <>
            <div
              className="mb-5 h-1.5 overflow-hidden rounded-full bg-track"
              role="progressbar"
              aria-label="Install progress"
              aria-valuemin={0}
              aria-valuemax={job?.steps.length ?? 1}
              aria-valuenow={done}
            >
              <div
                className={`h-full rounded-full transition-[width] duration-500 ${ended && ended.state !== "succeeded" ? "bg-red" : "bg-brand"}`}
                style={{ width: `${job ? (100 * done) / job.steps.length : 0}%` }}
              />
            </div>
            <JobProgress
              jobId={jobId}
              onFinished={(j) => {
                setEnded(j);
                void qc.invalidateQueries({ queryKey: ["stack"] });
              }}
            />
            {ended && ended.state !== "succeeded" && (
              <div className="mt-5">
                <Button variant="secondary" onClick={onBack}>
                  Back to the choices
                </Button>
              </div>
            )}
          </>
        ) : (
          <p className="flex items-center gap-3 text-sm text-ink">
            <Loader2 size={18} className="animate-spin text-brand" aria-hidden />
            An install is already running. This page moves on when it finishes.
          </p>
        )}
      </Card>
      <Card className="xl:col-span-4" follow title="While you wait">
        <p className="text-sm text-ink-muted">
          You can leave this page. The install carries on, and this page shows the result when you come back.
        </p>
        <p className="mt-4 text-sm text-ink-muted">
          Next, you add your first website and get its free HTTPS certificate.
        </p>
      </Card>
    </Row>
  );
}

export function StackSummary({ stack, busy }: { stack: StackStatus; busy: boolean }) {
  const qc = useQueryClient();
  const [jobId, setJobId] = useState<string>();
  const install = useMutation({
    mutationFn: (b: { php: string[]; mariadb: boolean; postgres?: boolean }) =>
      api.installStack({ nginx: false, ...b }),
    onSuccess: (r) => setJobId(r.job.id),
  });
  const missing = stack.php.filter((p) => !p.installed && p.available);
  return (
    <Card title="Web stack" icon={<Layers />}>
      <div className="flex flex-wrap gap-2">
        <Badge tone="green">Nginx {shortVersion(stack.nginx.version)}</Badge>
        {stack.php
          .filter((p) => p.installed)
          .map((p) =>
            phpEnded(p) ? (
              <Badge key={p.version} tone="amber">
                PHP {p.version} (no security fixes)
              </Badge>
            ) : (
              <Badge key={p.version} tone="green">
                PHP {p.version}
              </Badge>
            ),
          )}
        {stack.mariadb.installed ? (
          <Badge tone="green">MariaDB {shortVersion(stack.mariadb.version)}</Badge>
        ) : (
          <Badge>MariaDB not installed</Badge>
        )}
        {stack.postgres.installed && <Badge tone="green">PostgreSQL {stack.postgres.version}</Badge>}
      </div>
      {jobId ? (
        <div className="mt-4">
          <JobProgress jobId={jobId} onFinished={() => void qc.invalidateQueries({ queryKey: ["stack"] })} />
        </div>
      ) : (
        <div className="mt-4 flex flex-wrap gap-2">
          {missing.map((p) => (
            <Button
              key={p.version}
              size="sm"
              variant="secondary"
              disabled={busy || install.isPending}
              onClick={() => install.mutate({ php: [p.version], mariadb: false })}
            >
              Add PHP {p.version}
            </Button>
          ))}
          {!stack.mariadb.installed && (
            <Button
              size="sm"
              variant="secondary"
              disabled={busy || install.isPending}
              onClick={() => install.mutate({ php: [], mariadb: true })}
            >
              Add MariaDB
            </Button>
          )}
          {!stack.postgres.installed && (
            <Button
              size="sm"
              variant="secondary"
              disabled={busy || install.isPending}
              onClick={() => install.mutate({ php: [], mariadb: false, postgres: true })}
            >
              Add PostgreSQL
            </Button>
          )}
        </div>
      )}
      <PHPNotYet stack={stack} className="mt-3" />
      {busy && !jobId && <p className="mt-3 text-xs text-ink-muted">An installation is running…</p>}
      {install.isError && (
        <div className="mt-3">
          <Alert>{errorMessage(install.error)}</Alert>
        </div>
      )}
    </Card>
  );
}

// PHP versions the extra package archive has not published for this Ubuntu release yet.
function PHPNotYet({ stack, className }: { stack: StackStatus; className?: string }) {
  const later = stack.php.filter((p) => !p.available).map((p) => p.version);
  if (later.length === 0) return null;
  const list = later.length === 1 ? later[0] : `${later.slice(0, -1).join(", ")} and ${later[later.length - 1]}`;
  return (
    <p className={`text-xs text-ink-muted ${className ?? ""}`}>
      PHP {list} {later.length === 1 ? "is" : "are"} not published for {stack.system} yet by{" "}
      <span className="font-mono">{stack.extra_php}</span>. {later.length === 1 ? "It appears" : "They appear"} here
      once {later.length === 1 ? "it is" : "they are"}.
    </p>
  );
}

function shortVersion(v?: string): string {
  if (!v) return "";
  const m = v.match(/^(?:\d+:)?(\d+\.\d+(?:\.\d+)?)/);
  return m?.[1] ?? v;
}
