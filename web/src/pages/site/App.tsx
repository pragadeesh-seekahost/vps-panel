import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ReactNode, useEffect, useMemo, useRef, useState } from "react";
import { Download, Play, Plus, RefreshCw, RotateCcw, Square, Trash2 } from "lucide-react";
import { api, AppSettings, AppStatus, errorMessage, Job, Site, StaticDir } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, Field, InfoTip, Select, Tile } from "../../components/ui";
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
  if (st.active === "active") return <Badge tone="good">Running</Badge>;
  if (!st.enabled) return <Badge>Stopped</Badge>;
  if (crashed(st)) return <Badge tone="bad">Crashed</Badge>;
  return <Badge tone="accent">Starting</Badge>;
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
  return (
    <Card
      title="App"
      info={`${runtimeName(site)} app in the app folder, reached through ${site.display_domain}`}
      actions={stateBadge(status)}
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Tile>
          <div className="text-xs text-ink-muted">Running since</div>
          <div className="mt-1 text-sm font-medium">{running && status.since ? timeAgo(status.since) : "–"}</div>
        </Tile>
        <Tile>
          <div className="text-xs text-ink-muted">Memory in use</div>
          <div className="mt-1 text-sm font-medium">
            {running && status.memory_bytes > 0 ? formatBytes(status.memory_bytes) : "–"}
          </div>
        </Tile>
        <Tile>
          <div className="text-xs text-ink-muted">Restarts after a crash</div>
          <div className="mt-1 text-sm font-medium">{status.restarts}</div>
        </Tile>
      </div>
      {status.exists && crashed(status) && (
        <div className="mt-4">
          <Alert>
            The app stopped with an error and keeps being restarted. Look at the log below to see why, then fix it. If
            it needs packages, install the dependencies.
          </Alert>
        </div>
      )}
      {canEdit && status.exists && (
        <div className="mt-4 flex flex-wrap gap-2">
          {on ? (
            <>
              <Button variant="secondary" disabled={control.isPending} onClick={() => control.mutate("restart")}>
                <RotateCcw size={16} aria-hidden /> Restart
              </Button>
              <Button variant="secondary" disabled={control.isPending} onClick={() => control.mutate("stop")}>
                <Square size={16} aria-hidden /> Stop
              </Button>
            </>
          ) : (
            <Button disabled={control.isPending} onClick={() => control.mutate("start")}>
              <Play size={16} aria-hidden /> Start
            </Button>
          )}
        </div>
      )}
      {control.isError && (
        <div className="mt-3">
          <Alert>{errorMessage(control.error)}</Alert>
        </div>
      )}
    </Card>
  );
}

type Row = { key: string; value: string };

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
  const [rows, setRows] = useState<Row[]>(initial);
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
  let versionHint: ReactNode = site.kind === "python" && "Packages go into the app's own virtual environment (.venv).";
  if (site.kind === "python" && version !== current) {
    versionHint = "Saving installs the app's packages again for this Python.";
  } else if (!offered.includes(version)) {
    versionHint = (
      <span className="text-warn-ink">
        {site.kind === "node"
          ? `Node.js ${version} no longer gets security fixes. Choose a newer version and save.`
          : "Choose a Python version and save. The app's packages are then installed again for it."}
      </span>
    );
  }
  const setRow = (i: number, r: Partial<Row>) => setRows(rows.map((x, j) => (j === i ? { ...x, ...r } : x)));
  const setStatic = (i: number, d: Partial<StaticDir>) =>
    setStatics(statics.map((x, j) => (j === i ? { ...x, ...d } : x)));

  return (
    <Card title="Settings" info="Saving restarts the app with the new settings.">
      <div className="space-y-5">
        <div className="grid grid-cols-1 gap-5 md:grid-cols-3">
          <Select
            label={site.kind === "node" ? "Node.js version" : "Python version"}
            value={version}
            onChange={setVersion}
            options={versionOptions}
            hint={versionHint}
          />
          <Select
            label="Memory limit"
            value={memory}
            onChange={setMemory}
            options={memoryOptions}
            hint="The app restarts if it uses more."
          />
          <Field label="Port" value={String(app.port)} readOnly hint="Set in PORT. Your app must listen on it." />
        </div>
        <Field
          label="Start command"
          value={command}
          onChange={(e) => setCommand(e.target.value)}
          className="font-mono"
          hint={
            site.kind === "node"
              ? "Runs in the app folder. For example: npm start, node server.js, node dist/main.js"
              : "Runs in the app folder. For example: python app.py, gunicorn -b 127.0.0.1:$PORT app:app, uvicorn main:app --port $PORT"
          }
        />
        <div className="space-y-3">
          <div>
            <div className="flex items-center gap-1 text-sm font-medium">
              Environment variables
              <InfoTip>
                Settings your app reads, such as database passwords or API keys. They are stored encrypted. PORT, HOST
                and HOME are set by the panel.
              </InfoTip>
            </div>
            <p className="mt-1 text-sm text-ink-muted">
              Only the app gets these, not commands in the terminal or cron jobs. For commands such as{" "}
              <code className="font-mono text-xs">
                {site.kind === "node" ? "npx prisma migrate" : "python manage.py migrate"}
              </code>
              , keep the settings in a <code className="font-mono text-xs">.env</code> file in the app folder.
            </p>
          </div>
          {rows.length === 0 && <p className="text-sm text-ink-muted">No variables yet.</p>}
          {rows.map((r, i) => (
            <div key={i} className="flex flex-wrap items-start gap-2">
              <input
                aria-label="Variable name"
                value={r.key}
                onChange={(e) => setRow(i, { key: e.target.value })}
                placeholder="NAME"
                className="h-11 w-full rounded-control border border-line bg-surface-sunken px-3.5 font-mono text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30 sm:w-56"
              />
              <input
                aria-label={`Value of ${r.key || "the variable"}`}
                value={r.value}
                onChange={(e) => setRow(i, { value: e.target.value })}
                placeholder="value"
                className="h-11 min-w-0 flex-1 rounded-control border border-line bg-surface-sunken px-3.5 font-mono text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
              />
              <Button
                variant="ghost"
                aria-label={`Remove ${r.key || "this variable"}`}
                className="h-11"
                onClick={() => setRows(rows.filter((_, j) => j !== i))}
              >
                <Trash2 size={16} aria-hidden />
              </Button>
            </div>
          ))}
          <Button size="sm" variant="secondary" onClick={() => setRows([...rows, { key: "", value: "" }])}>
            <Plus size={14} aria-hidden /> Add variable
          </Button>
        </div>
        <div className="space-y-3">
          <div className="flex items-center gap-1 text-sm font-medium">
            Static files
            <InfoTip>
              Web addresses whose files the web server sends itself, from a folder in the app, which is faster than
              asking the app. For example /static/ from staticfiles for Django (after collectstatic). Hidden files are
              never sent.
            </InfoTip>
          </div>
          {statics.length === 0 && <p className="text-sm text-ink-muted">The app answers every address.</p>}
          {statics.map((d, i) => (
            <div key={i} className="flex flex-wrap items-start gap-2">
              <input
                aria-label="Web address"
                value={d.path}
                onChange={(e) => setStatic(i, { path: e.target.value })}
                placeholder="/static/"
                className="h-11 w-full rounded-control border border-line bg-surface-sunken px-3.5 font-mono text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30 sm:w-56"
              />
              <input
                aria-label={`Folder for ${d.path || "this address"}`}
                value={d.folder}
                onChange={(e) => setStatic(i, { folder: e.target.value })}
                placeholder="staticfiles"
                className="h-11 min-w-0 flex-1 rounded-control border border-line bg-surface-sunken px-3.5 font-mono text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
              />
              <Button
                variant="ghost"
                aria-label={`Remove ${d.path || "this static folder"}`}
                className="h-11"
                onClick={() => setStatics(statics.filter((_, j) => j !== i))}
              >
                <Trash2 size={16} aria-hidden />
              </Button>
            </div>
          ))}
          {statics.length < 5 && (
            <Button size="sm" variant="secondary" onClick={() => setStatics([...statics, { path: "", folder: "" }])}>
              <Plus size={14} aria-hidden /> Add static folder
            </Button>
          )}
        </div>
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex justify-end">
          <Button disabled={!dirty || !command.trim() || save.isPending} onClick={() => save.mutate()}>
            {save.isPending ? "Saving…" : "Save and restart"}
          </Button>
        </div>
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
      ? "Runs npm install in the app folder (it follows your package-lock.json), then npm run build if package.json has a build script, then restarts the app."
      : "Runs pip install -r requirements.txt into the app's virtual environment, then restarts the app.";
  return (
    <Card title="Dependencies" description={what}>
      <div className="space-y-3">
        {run.isError && <Alert>{errorMessage(run.error)}</Alert>}
        {job ? (
          <JobProgress
            jobId={job}
            onFinished={(j: Job) => {
              void qc.invalidateQueries({ queryKey: ["app", site.id] });
              if (j.state === "succeeded") void qc.invalidateQueries({ queryKey: ["app-log", site.id] });
            }}
          />
        ) : null}
        <Button variant="secondary" disabled={run.isPending} onClick={() => run.mutate()}>
          <Download size={16} aria-hidden /> {job ? "Install again" : "Install dependencies"}
        </Button>
      </div>
    </Card>
  );
}

function LogCard({ site }: { site: Site }) {
  const q = useQuery({ queryKey: ["app-log", site.id], queryFn: () => api.appLog(site.id), refetchInterval: 5000 });
  const box = useRef<HTMLPreElement>(null);
  const stick = useRef(true);
  useEffect(() => {
    const el = box.current;
    if (el && stick.current) el.scrollTop = el.scrollHeight;
  }, [q.data]);
  return (
    <Card
      title="Log"
      info="What the app printed (console.log, print, errors), updated every few seconds"
      actions={
        <Button size="sm" variant="ghost" onClick={() => void q.refetch()} aria-label="Refresh the log">
          <RefreshCw size={14} aria-hidden />
        </Button>
      }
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
          className="h-80 overflow-auto whitespace-pre-wrap break-all rounded-control border border-line bg-surface-sunken p-4 font-mono text-xs leading-5 text-ink"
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
    <div className="space-y-5">
      <StatusCard site={site} status={status} />
      {canEdit && app && (
        <SettingsCard
          key={JSON.stringify(app)}
          site={site}
          app={app}
          nodeVersions={node_versions}
          pythonVersions={python_versions}
          onJob={onJob}
        />
      )}
      {canEdit && <DepsCard site={site} />}
      {canEdit && <LogCard site={site} />}
    </div>
  );
}
