import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ReactNode, useEffect, useMemo, useRef, useState } from "react";
import { Cpu, Package, ScrollText, SlidersHorizontal } from "lucide-react";
import { api, AppSettings, AppStatus, errorMessage, Job, Site, StaticDir } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, Field, LinkButton, PlainInput, Row, Select } from "../../components/ui";
import { formatBytes, timeAgo } from "../../format";
import { useCanEdit } from "../../session";

const memoryOptions = [256, 512, 768, 1024, 1536, 2048, 4096].map((m) => ({
  value: String(m),
  label: m >= 1024 ? `${m / 1024} GB` : `${m} MB`,
}));

function runtimeName(site: Site, version?: string): string {
  return site.kind === "node" ? `Node.js ${version ?? site.app?.version ?? ""}` : "Python 3";
}

function crashed(st: AppStatus): boolean {
  return (
    st.enabled &&
    st.active !== "active" &&
    (st.active === "failed" || st.active === "inactive" || st.sub === "auto-restart")
  );
}

function stateBadge(st: AppStatus) {
  if (!st.exists) return <Badge>Not set up</Badge>;
  if (st.active === "active")
    return (
      <Badge tone="green" dot>
        Running
      </Badge>
    );
  if (!st.enabled) return <Badge dot>Stopped</Badge>;
  if (crashed(st))
    return (
      <Badge tone="red" dot>
        Crashed
      </Badge>
    );
  return (
    <Badge tone="brand" dot>
      Starting
    </Badge>
  );
}

function StatusCard({ site, status }: { site: Site; status: AppStatus }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const control = useMutation({
    mutationFn: (a: "start" | "stop" | "restart") => api.appControl(site.id, a),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["app", site.id] }),
  });
  const running = status.active === "active";
  const on = running || status.enabled;
  const facts: [string, string][] = [
    ["Running since", running && status.since ? timeAgo(status.since) : "–"],
    ["Memory in use", running && status.memory_bytes > 0 ? formatBytes(status.memory_bytes) : "–"],
    ["Restarts after a crash", String(status.restarts)],
  ];
  return (
    <Card
      className={canEdit ? "xl:col-span-8" : "xl:col-span-12"}
      title={`${runtimeName(site)} app`}
      icon={<Cpu />}
      actions={stateBadge(status)}
    >
      <dl className="grid grid-cols-1 gap-6 sm:grid-cols-3">
        {facts.map(([k, v]) => (
          <div key={k}>
            <dt className="text-sm text-ink-muted">{k}</dt>
            <dd className="mt-1 text-xl font-medium tabular-nums">{v}</dd>
          </div>
        ))}
      </dl>
      {status.exists && crashed(status) && (
        <div className="mt-5">
          <Alert>
            The app stopped with an error and keeps being restarted. The log shows why. If it needs packages, install
            the dependencies.
          </Alert>
        </div>
      )}
      {control.isError && (
        <div className="mt-5">
          <Alert>{errorMessage(control.error)}</Alert>
        </div>
      )}
      {canEdit && status.exists && (
        <div className="mt-6 flex flex-wrap gap-3">
          {on ? (
            <>
              <Button variant="secondary" disabled={control.isPending} onClick={() => control.mutate("restart")}>
                Restart
              </Button>
              <Button variant="secondary" disabled={control.isPending} onClick={() => control.mutate("stop")}>
                Stop
              </Button>
            </>
          ) : (
            <Button disabled={control.isPending} onClick={() => control.mutate("start")}>
              Start
            </Button>
          )}
        </div>
      )}
    </Card>
  );
}

type Pair = { key: string; value: string };

/** Rows of two inputs with a Remove link, for variables and static folders. */
function Pairs<T>({
  label,
  hint,
  items,
  empty,
  first,
  second,
  onChange,
  onRemove,
}: {
  label: string;
  hint?: ReactNode;
  items: T[];
  empty: string;
  first: (item: T, i: number) => ReactNode;
  second: (item: T, i: number) => ReactNode;
  onRemove: (i: number) => void;
}) {
  return (
    <fieldset className="mt-5">
      <legend className="mb-1.5 text-sm text-ink-muted">{label}</legend>
      {items.length === 0 ? (
        <p className="rounded-xl px-4 py-3 text-sm text-ink-muted ring-1 ring-inset ring-line">{empty}</p>
      ) : (
        <ul className="space-y-2">
          {items.map((item, i) => (
            <li key={i} className="flex flex-wrap items-center gap-2">
              {first(item, i)}
              {second(item, i)}
              <LinkButton tone="red" className="px-1" onClick={() => onRemove(i)}>
                Remove
              </LinkButton>
            </li>
          ))}
        </ul>
      )}
      {hint && <p className="mt-1.5 text-xs text-ink-faint">{hint}</p>}
    </fieldset>
  );
}

function SettingsCard({
  site,
  app,
  nodeVersions,
  pythonVersions,
  onJob,
}: {
  site: Site;
  app: AppSettings;
  nodeVersions: string[];
  pythonVersions: string[];
  onJob: (id: string) => void;
}) {
  const initial = useMemo(
    () =>
      Object.entries(app.env)
        .sort(([a], [b]) => a.localeCompare(b))
        .map(([key, value]) => ({ key, value })),
    [app.env],
  );
  const [version, setVersion] = useState(app.version ?? "");
  const [command, setCommand] = useState(app.command);
  const [memory, setMemory] = useState(String(app.memory_mb));
  const [rows, setRows] = useState<Pair[]>(initial);
  const [statics, setStatics] = useState<StaticDir[]>(app.static);
  const cleanStatics = statics
    .map((d) => ({ path: d.path.trim(), folder: d.folder.trim().replace(/^\/+|\/+$/g, "") }))
    .filter((d) => d.path || d.folder);
  const save = useMutation({
    mutationFn: () => {
      const env: Record<string, string> = {};
      for (const r of rows) if (r.key.trim()) env[r.key.trim()] = r.value;
      return api.updateApp(site.id, { version, command, memory_mb: Number(memory), env, static: cleanStatics });
    },
    onSuccess: (r) => onJob(r.job.id),
  });
  const dirty =
    version !== (app.version ?? "") ||
    command !== app.command ||
    memory !== String(app.memory_mb) ||
    JSON.stringify(rows) !== JSON.stringify(initial) ||
    JSON.stringify(cleanStatics) !== JSON.stringify(app.static);
  // An app made before its version was retired, or before Python could be chosen, keeps that
  // version until it is changed here; it is not offered to move back to.
  const current = app.version ?? "";
  const offered = site.kind === "node" ? nodeVersions : pythonVersions;
  const versionLabel = (v: string) => (site.kind === "node" ? `Node.js ${v} LTS` : `Python ${v}`);
  const versionOptions = offered.map((v) => ({ value: v, label: versionLabel(v) }));
  if (!offered.includes(current)) {
    versionOptions.unshift({
      value: current,
      label: site.kind === "node" ? `Node.js ${current} (no security fixes)` : "The server's Python 3",
    });
  }
  let versionHint: ReactNode = site.kind === "python" && "Packages go into the app's own .venv.";
  if (site.kind === "python" && version !== current) {
    versionHint = "Saving installs the app's packages again for this Python.";
  } else if (!offered.includes(version)) {
    versionHint = (
      <span className="text-amber">
        {site.kind === "node"
          ? `Node.js ${version} no longer gets security fixes. Choose a newer version and save.`
          : "Choose a Python version and save. The app's packages are then installed again for it."}
      </span>
    );
  }
  const setRow = (i: number, r: Partial<Pair>) => setRows(rows.map((x, j) => (j === i ? { ...x, ...r } : x)));
  const setStatic = (i: number, d: Partial<StaticDir>) =>
    setStatics(statics.map((x, j) => (j === i ? { ...x, ...d } : x)));

  return (
    <Card className="xl:col-span-7" title="Settings" icon={<SlidersHorizontal />}>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-3">
        <Select
          label={site.kind === "node" ? "Node.js version" : "Python version"}
          value={version}
          onChange={setVersion}
          options={versionOptions}
          hint={versionHint}
        />
        <Select label="Memory limit" value={memory} onChange={setMemory} options={memoryOptions} />
        <Field label="Port" value={String(app.port)} readOnly hint="In PORT. The app must listen on it." />
      </div>
      <Field
        className="mt-4"
        label="Start command"
        value={command}
        onChange={(e) => setCommand(e.target.value)}
        spellCheck={false}
        hint={
          site.kind === "node"
            ? "Runs in the app folder, for example npm start or node dist/main.js"
            : "Runs in the app folder, for example gunicorn -b 127.0.0.1:$PORT app:app"
        }
      />
      <Pairs
        label="Environment variables, stored encrypted and given only to the app"
        hint={
          <>
            Terminal commands and cron jobs do not get them: for{" "}
            <code className="font-mono">
              {site.kind === "node" ? "npx prisma migrate" : "python manage.py migrate"}
            </code>
            , keep the settings in a <code className="font-mono">.env</code> file in the app folder.
          </>
        }
        items={rows}
        empty="No variables yet. PORT, HOST and HOME are set by the panel."
        first={(r, i) => (
          <PlainInput
            mono
            aria-label="Variable name"
            value={r.key}
            onChange={(e) => setRow(i, { key: e.target.value })}
            placeholder="NAME"
            className="w-full sm:w-56"
          />
        )}
        second={(r, i) => (
          <PlainInput
            mono
            aria-label={`Value of ${r.key || "the variable"}`}
            value={r.value}
            onChange={(e) => setRow(i, { value: e.target.value })}
            placeholder="value"
            className="flex-1"
          />
        )}
        onRemove={(i) => setRows(rows.filter((_, j) => j !== i))}
      />
      <Pairs
        label="Static files the web server sends itself"
        items={statics}
        empty="None: the app answers every address."
        first={(d, i) => (
          <PlainInput
            mono
            aria-label="Web address"
            value={d.path}
            onChange={(e) => setStatic(i, { path: e.target.value })}
            placeholder="/static/"
            className="w-full sm:w-56"
          />
        )}
        second={(d, i) => (
          <PlainInput
            mono
            aria-label={`Folder for ${d.path || "this address"}`}
            value={d.folder}
            onChange={(e) => setStatic(i, { folder: e.target.value })}
            placeholder="staticfiles"
            className="flex-1"
          />
        )}
        onRemove={(i) => setStatics(statics.filter((_, j) => j !== i))}
      />
      {save.isError && (
        <div className="mt-5">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      <div className="mt-6 flex flex-wrap items-center gap-3">
        <Button disabled={!dirty || !command.trim() || save.isPending} onClick={() => save.mutate()}>
          {save.isPending ? "Saving…" : "Save and restart"}
        </Button>
        <Button variant="secondary" onClick={() => setRows([...rows, { key: "", value: "" }])}>
          Add variable
        </Button>
        {statics.length < 5 && (
          <Button variant="secondary" onClick={() => setStatics([...statics, { path: "", folder: "" }])}>
            Add static folder
          </Button>
        )}
      </div>
    </Card>
  );
}

function DepsCard({ site }: { site: Site }) {
  const qc = useQueryClient();
  const [job, setJob] = useState<string>();
  const run = useMutation({ mutationFn: () => api.appDeps(site.id), onSuccess: (r) => setJob(r.job.id) });
  const what =
    site.kind === "node"
      ? "Runs npm install (it follows package-lock.json), then npm run build if package.json has a build script, then restarts the app."
      : "Runs pip install -r requirements.txt into the app's virtual environment, then restarts the app.";
  return (
    <Card
      className="xl:col-span-4"
      follow
      wash="brand"
      bodyClass="flex flex-col"
      title="Dependencies"
      icon={<Package />}
    >
      <p className="text-sm text-ink-muted">{what}</p>
      {run.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(run.error)}</Alert>
        </div>
      )}
      {job && (
        <div className="mt-4">
          <JobProgress
            jobId={job}
            onFinished={(j: Job) => {
              void qc.invalidateQueries({ queryKey: ["app", site.id] });
              if (j.state === "succeeded") void qc.invalidateQueries({ queryKey: ["app-log", site.id] });
            }}
          />
        </div>
      )}
      <div className="mt-auto pt-4">
        <Button disabled={run.isPending} onClick={() => run.mutate()}>
          {job ? "Install again" : "Install dependencies"}
        </Button>
      </div>
    </Card>
  );
}

function LogCard({ site, wide }: { site: Site; wide: boolean }) {
  const q = useQuery({ queryKey: ["app-log", site.id], queryFn: () => api.appLog(site.id), refetchInterval: 5000 });
  const box = useRef<HTMLPreElement>(null);
  const stick = useRef(true);
  useEffect(() => {
    const el = box.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [q.data]);
  return (
    <Card
      className={wide ? "xl:col-span-12" : "xl:col-span-5"}
      follow={!wide}
      bodyClass="flex flex-col"
      title="Log"
      icon={<ScrollText />}
      actions={<span className="text-sm text-ink-faint">Updated every few seconds</span>}
    >
      {q.isError ? (
        <Alert>{errorMessage(q.error)}</Alert>
      ) : (
        <pre
          ref={box}
          onScroll={(e) => {
            const el = e.currentTarget;
            stick.current = el.scrollTop + el.clientHeight >= el.scrollHeight - 24;
          }}
          className="min-h-[280px] flex-1 overflow-auto whitespace-pre-wrap break-all rounded-xl bg-code p-5 font-mono text-[12.5px] leading-6 text-code-ink"
        >
          {q.data ? (q.data.lines.length ? q.data.lines.join("\n") : "Nothing yet.") : "Loading…"}
        </pre>
      )}
    </Card>
  );
}

export default function AppTab({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const canEdit = useCanEdit();
  const q = useQuery({ queryKey: ["app", site.id], queryFn: () => api.app(site.id), refetchInterval: 5000 });
  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!q.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  const { app, status, node_versions, python_versions } = q.data;
  return (
    <>
      <Row className="xl:grid-cols-12">
        <StatusCard site={site} status={status} />
        {canEdit && <DepsCard site={site} />}
      </Row>
      {canEdit && (
        <Row className="xl:grid-cols-12">
          {app && (
            <SettingsCard
              key={JSON.stringify(app)}
              site={site}
              app={app}
              nodeVersions={node_versions}
              pythonVersions={python_versions}
              onJob={onJob}
            />
          )}
          <LogCard site={site} wide={!app} />
        </Row>
      )}
    </>
  );
}
