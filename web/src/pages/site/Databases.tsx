import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { createContext, FormEvent, useContext, useRef, useState } from "react";
import {
  Database,
  Download,
  ExternalLink,
  KeyRound,
  Plus,
  Table2,
  Trash2,
  Upload,
  UserRound,
  Users,
} from "lucide-react";
import { api, DBEngine, DBInfo, DBUser, errorMessage, Job, Site } from "../../api";
import JobProgress from "../../components/JobProgress";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  EmptyState,
  Field,
  Modal,
  Secrets,
  Segmented,
} from "../../components/ui";
import { formatBytes } from "../../format";
import { navigate } from "../../router";
import { useCanEdit, useIsAdmin } from "../../session";

type Shown = { title: string; items: { label: string; value: string; secret?: boolean }[] };

/** The database server the tab shows: MariaDB or PostgreSQL. */
const EngineContext = createContext<DBEngine>("");
const engineName = (e: DBEngine) => (e === "postgres" ? "PostgreSQL" : "MariaDB");

/**
 * usePhpMyAdmin opens phpMyAdmin in a new tab, signed in with a temporary
 * login for this site. The tab is opened at once (browsers block tabs opened
 * after a network request) and sent to phpMyAdmin when the login is ready.
 */
function usePhpMyAdmin(site: Site) {
  const [error, setError] = useState<string>();
  const [opening, setOpening] = useState(false);
  const open = async (db?: string) => {
    setError(undefined);
    setOpening(true);
    const tab = window.open("", "_blank");
    try {
      const r = await api.openPhpMyAdmin(site.id, db);
      if (tab) {
        tab.opener = null;
        tab.location.href = r.url;
      } else {
        window.location.href = r.url;
      }
    } catch (e) {
      tab?.close();
      setError(errorMessage(e));
    } finally {
      setOpening(false);
    }
  };
  return { open, error, opening };
}

/** PhpMyAdminCard offers phpMyAdmin, or setting it up when it is missing. */
function PhpMyAdminCard({ pma }: { pma: ReturnType<typeof usePhpMyAdmin> }) {
  const qc = useQueryClient();
  const isAdmin = useIsAdmin();
  const q = useQuery({ queryKey: ["phpmyadmin"], queryFn: api.phpMyAdmin });
  const [job, setJob] = useState<string>();
  const [setupError, setSetupError] = useState<string>();
  const install = useMutation({
    mutationFn: api.phpMyAdminInstall,
    onSuccess: (r) => setJob(r.job.id),
    onError: (e) => setSetupError(errorMessage(e)),
  });
  const finished = (j: Job) => {
    void qc.invalidateQueries({ queryKey: ["phpmyadmin"] });
    if (j.state === "succeeded") setJob(undefined);
  };
  const st = q.data;

  let body;
  if (q.isError) {
    body = <Alert>{errorMessage(q.error)}</Alert>;
  } else if (!st) {
    body = <p className="text-sm text-ink-muted">Loading…</p>;
  } else if (job) {
    body = <JobProgress jobId={job} onFinished={finished} compact />;
  } else if (st.ready) {
    body = (
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-xl text-sm text-ink">Browse tables, run SQL and edit rows in your browser.</p>
        <Button disabled={pma.opening} onClick={() => void pma.open()}>
          <ExternalLink size={16} aria-hidden /> {pma.opening ? "Opening…" : "Open phpMyAdmin"}
        </Button>
      </div>
    );
  } else if (st.busy) {
    body = <p className="text-sm text-ink-muted">phpMyAdmin is being set up. This takes about a minute.</p>;
  } else if (isAdmin) {
    body = (
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-xl text-sm text-ink-muted">
          {st.installed
            ? `phpMyAdmin needs a repair: ${st.problem}.`
            : `phpMyAdmin ${st.latest} is not set up yet. The panel downloads the official release, checks its fingerprint and runs it in its own locked-down PHP pool. Your websites are not touched.`}
        </p>
        <Button
          variant="secondary"
          disabled={install.isPending}
          onClick={() => {
            setSetupError(undefined);
            install.mutate();
          }}
        >
          {st.installed ? "Repair phpMyAdmin" : "Set up phpMyAdmin"}
        </Button>
      </div>
    );
  } else {
    body = (
      <p className="text-sm text-ink-muted">
        phpMyAdmin is not set up on this server yet. Ask the server's owner or an admin to set it up.
      </p>
    );
  }

  return (
    <Card
      title="phpMyAdmin"
      info="A full database manager, one click away. You are signed in automatically with a temporary login that can reach only this site's databases; it is removed when you sign out."
    >
      <div className="space-y-3">
        {setupError && <Alert>{setupError}</Alert>}
        {pma.error && <Alert>{pma.error}</Alert>}
        {body}
      </div>
    </Card>
  );
}

/** PrefixedInput shows the fixed "<slug>_" part in front of the typed name. */
function PrefixedInput({
  label,
  prefix,
  value,
  onChange,
  hint,
  autoFocus,
}: {
  label: string;
  prefix: string;
  value: string;
  onChange: (v: string) => void;
  hint?: string;
  autoFocus?: boolean;
}) {
  return (
    <div className="space-y-1.5">
      <label className="block text-sm font-medium text-ink">
        {label}
        <div className="mt-1.5 flex h-11 overflow-hidden rounded-control border border-line bg-surface-sunken focus-within:border-accent focus-within:ring-2 focus-within:ring-accent/30">
          <span className="flex items-center border-r border-line bg-surface-raised px-3 font-mono text-sm text-ink-muted">
            {prefix}
          </span>
          <input
            className="min-w-0 flex-1 bg-transparent px-3 font-mono text-sm text-ink placeholder:text-ink-faint focus:outline-none"
            value={value}
            autoFocus={autoFocus}
            placeholder="wordpress"
            maxLength={32}
            onChange={(e) => onChange(e.target.value.toLowerCase().replace(/[^a-z0-9_]/g, ""))}
          />
        </div>
      </label>
      {hint && <p className="text-xs text-ink-faint">{hint}</p>}
    </div>
  );
}

function CreateDatabase({
  site,
  onCreated,
  onClose,
}: {
  site: Site;
  onCreated: (s: Shown) => void;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const [name, setName] = useState("");
  const [withUser, setWithUser] = useState(true);
  const create = useMutation({
    mutationFn: () => api.createDatabase(site.id, name, withUser ? name : "", engine),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["databases", site.id] });
      if (r.user && r.password) {
        onCreated({
          title: `Database ${r.name} is ready`,
          items: [
            { label: "Database", value: r.name },
            { label: "User", value: r.user },
            { label: "Password", value: r.password, secret: true },
            { label: "Host", value: "localhost" },
          ],
        });
      }
      onClose();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <Modal
      title="New database"
      description="Each name starts with the site's ID so databases of different sites never clash."
      onClose={onClose}
    >
      <form onSubmit={submit} className="space-y-5">
        <PrefixedInput
          label="Database name"
          prefix={`${site.slug}_`}
          value={name}
          onChange={setName}
          autoFocus
          hint="Lowercase letters, digits and _."
        />
        <Checkbox
          label={`Also create a user ${site.slug}_${name || "…"} with a strong password`}
          checked={withUser}
          onChange={setWithUser}
        />
        {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!name || create.isPending}>
            Create database
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function ImportDatabase({ site, db, onClose }: { site: Site; db: string; onClose: () => void }) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File>();
  const [progress, setProgress] = useState(0);
  const run = useMutation({
    mutationFn: (f: File) => api.importDatabase(site.id, db, f, setProgress, engine),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["databases", site.id] }),
  });
  const pct = Math.round(progress * 100);
  return (
    <Modal
      title={`Import into ${db}`}
      description="Upload a .sql or .sql.gz file. Its statements run with access to this database only."
      onClose={() => !run.isPending && onClose()}
    >
      <div className="space-y-4">
        <input
          ref={input}
          type="file"
          accept=".sql,.gz,application/sql,application/gzip"
          className="hidden"
          onChange={(e) => {
            setFile(e.target.files?.[0]);
            run.reset();
            setProgress(0);
          }}
        />
        <button
          type="button"
          disabled={run.isPending}
          onClick={() => input.current?.click()}
          className="flex w-full flex-col items-center gap-2 rounded-control border border-dashed border-line-strong bg-surface-sunken px-4 py-8 text-sm text-ink-muted hover:border-accent hover:text-ink disabled:opacity-50"
        >
          <Upload size={20} aria-hidden />
          {file ? (
            <span>
              <span className="font-medium text-ink">{file.name}</span> · {formatBytes(file.size)}
            </span>
          ) : (
            "Choose a file"
          )}
        </button>
        {run.isPending && (
          <div>
            <div className="mb-1 flex justify-between text-xs text-ink-muted">
              <span>{pct < 100 ? "Uploading…" : "Importing… this can take a while for big files"}</span>
              <span className="tabular-nums">{pct}%</span>
            </div>
            <div
              className="h-1.5 overflow-hidden rounded-pill bg-surface-raised"
              role="progressbar"
              aria-valuenow={pct}
              aria-valuemin={0}
              aria-valuemax={100}
            >
              <div className="h-full rounded-pill bg-accent transition-[width]" style={{ width: `${pct}%` }} />
            </div>
          </div>
        )}
        {run.isError && <Alert>{errorMessage(run.error)}</Alert>}
        {run.isSuccess && (
          <Alert tone="success">
            Imported {formatBytes(run.data.bytes)} of SQL into {db}.
          </Alert>
        )}
        <Alert tone="warning">Tables in the file replace tables with the same name in {db}.</Alert>
        <div className="flex justify-end gap-2">
          <Button variant="ghost" disabled={run.isPending} onClick={onClose}>
            {run.isSuccess ? "Close" : "Cancel"}
          </Button>
          {!run.isSuccess && (
            <Button disabled={!file || run.isPending} onClick={() => file && run.mutate(file)}>
              <Upload size={16} aria-hidden /> Import
            </Button>
          )}
        </div>
      </div>
    </Modal>
  );
}

function DropDatabase({ site, db, onClose }: { site: Site; db: string; onClose: () => void }) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const [confirm, setConfirm] = useState("");
  const drop = useMutation({
    mutationFn: () => api.dropDatabase(site.id, db, engine),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["databases", site.id] });
      onClose();
    },
  });
  return (
    <Modal
      title={`Delete ${db}?`}
      description="All tables and data in this database are deleted permanently. Export it first if you may need it."
      onClose={onClose}
    >
      <div className="space-y-4">
        <Field
          label={`Type ${db} to confirm`}
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          autoFocus
          autoComplete="off"
        />
        {drop.isError && <Alert>{errorMessage(drop.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="danger" disabled={confirm !== db || drop.isPending} onClick={() => drop.mutate()}>
            Delete database
          </Button>
        </div>
      </div>
    </Modal>
  );
}

function UserEditor({
  site,
  dbs,
  user,
  onSaved,
  onClose,
}: {
  site: Site;
  dbs: DBInfo[];
  user?: DBUser;
  onSaved: (s?: Shown) => void;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const [name, setName] = useState("");
  const [access, setAccess] = useState<string[]>(user?.dbs ?? (dbs.length === 1 ? [dbs[0]!.name] : []));
  const save = useMutation({
    mutationFn: () =>
      user
        ? api.updateDatabaseUser(site.id, user.name, { dbs: access }, engine)
        : api.createDatabaseUser(site.id, name, access, engine),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["databases", site.id] });
      onSaved(
        r.password
          ? {
              title: `User ${r.name} created`,
              items: [
                { label: "User", value: r.name },
                { label: "Password", value: r.password, secret: true },
                { label: "Host", value: "localhost" },
              ],
            }
          : undefined,
      );
      onClose();
    },
  });
  const toggle = (db: string, on: boolean) => setAccess(on ? [...access, db] : access.filter((x) => x !== db));
  return (
    <Modal
      title={user ? `Access for ${user.name}` : "New database user"}
      description="A user can read and change only the databases ticked here."
      onClose={onClose}
    >
      <div className="space-y-5">
        {!user && (
          <PrefixedInput
            label="User name"
            prefix={`${site.slug}_`}
            value={name}
            onChange={setName}
            autoFocus
            hint="A strong password is generated for you."
          />
        )}
        <fieldset className="space-y-2">
          <legend className="mb-2 text-sm font-medium">Databases</legend>
          {dbs.length === 0 && <p className="text-sm text-ink-muted">Create a database first.</p>}
          {dbs.map((d) => (
            <Checkbox
              key={d.name}
              label={d.name}
              checked={access.includes(d.name)}
              onChange={(on) => toggle(d.name, on)}
            />
          ))}
        </fieldset>
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={(!user && !name) || save.isPending} onClick={() => save.mutate()}>
            {user ? "Save access" : "Create user"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

type Dialog =
  | { kind: "create" }
  | { kind: "import"; db: string }
  | { kind: "drop"; db: string }
  | { kind: "user"; user?: DBUser }
  | { kind: "reset"; user: DBUser }
  | { kind: "dropUser"; user: DBUser };

/**
 * Databases is the site's Databases tab: MariaDB, and PostgreSQL once it is
 * installed on the server (a switch picks which one the tab shows).
 */
export default function Databases({ site }: { site: Site }) {
  const stack = useQuery({ queryKey: ["stack"], queryFn: api.stack });
  const [engine, setEngine] = useState<DBEngine>("");
  const hasPostgres = !!stack.data?.stack.postgres?.installed;
  return (
    <div className="space-y-6">
      {hasPostgres && (
        <Segmented<DBEngine>
          label="Database server"
          value={engine}
          onChange={setEngine}
          options={[
            { value: "", label: "MariaDB" },
            { value: "postgres", label: "PostgreSQL" },
          ]}
        />
      )}
      <EngineContext.Provider value={hasPostgres ? engine : ""}>
        <EngineDatabases key={hasPostgres ? engine : ""} site={site} />
      </EngineContext.Provider>
    </div>
  );
}

function EngineDatabases({ site }: { site: Site }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const engine = useContext(EngineContext);
  const name = engineName(engine);
  const q = useQuery({ queryKey: ["databases", site.id, engine], queryFn: () => api.databases(site.id, engine) });
  const pmaStatus = useQuery({ queryKey: ["phpmyadmin"], queryFn: api.phpMyAdmin, enabled: canEdit && engine === "" });
  const pma = usePhpMyAdmin(site);
  const [dialog, setDialog] = useState<Dialog>();
  const [shown, setShown] = useState<Shown>();
  const close = () => setDialog(undefined);

  const reset = useMutation({
    mutationFn: (u: DBUser) => api.updateDatabaseUser(site.id, u.name, { dbs: u.dbs, generate_password: true }, engine),
    onSuccess: (r) => {
      setShown({
        title: `New password for ${r.name}`,
        items: [
          { label: "User", value: r.name },
          { label: "Password", value: r.password, secret: true },
        ],
      });
      close();
    },
  });
  const dropUser = useMutation({
    mutationFn: (u: DBUser) => api.dropDatabaseUser(site.id, u.name, engine),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["databases", site.id] });
      close();
    },
  });

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!q.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  const data = q.data;

  if (!data.installed) {
    return (
      <Card>
        <EmptyState icon={<Database size={22} aria-hidden />} title={`${name} is not installed`}>
          <p>Install it on the Websites page to give your sites databases.</p>
          <div className="mt-4">
            <Button onClick={() => navigate("/sites")}>Go to Websites</Button>
          </div>
        </EmptyState>
      </Card>
    );
  }
  if (!data.running) {
    return <Alert>{name} is installed but not running. Start it under Services on the Overview page.</Alert>;
  }

  return (
    <div className="space-y-6">
      {shown && <Secrets title={shown.title} items={shown.items} onDismiss={() => setShown(undefined)} />}

      <Card
        title="Databases"
        description={
          engine === "postgres"
            ? `PostgreSQL ${data.version ?? ""} · connect from the site with host 127.0.0.1, port 5432`
            : `MariaDB ${data.version ?? ""} · connect from the site with host localhost`
        }
        actions={
          canEdit && (
            <Button onClick={() => setDialog({ kind: "create" })}>
              <Plus size={16} aria-hidden /> New database
            </Button>
          )
        }
      >
        {data.dbs.length === 0 ? (
          <EmptyState icon={<Database size={22} aria-hidden />} title="No databases yet">
            WordPress and most apps need one. Create it here, then use its name, user and password in the app's setup.
          </EmptyState>
        ) : (
          <ul className="divide-y divide-line">
            {data.dbs.map((d) => {
              const users = data.users.filter((u) => u.dbs.includes(d.name));
              return (
                <li key={d.name} className="flex flex-wrap items-center justify-between gap-3 py-3.5">
                  <div className="flex min-w-0 items-center gap-3">
                    <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-control bg-surface-raised text-ink-muted">
                      <Database size={17} aria-hidden />
                    </span>
                    <div className="min-w-0">
                      <div className="truncate font-mono text-sm font-medium">{d.name}</div>
                      <div className="text-xs text-ink-muted">
                        {formatBytes(d.bytes)} · {d.tables} table{d.tables === 1 ? "" : "s"}
                        {users.length > 0
                          ? ` · used by ${users.map((u) => u.name).join(", ")}`
                          : " · no user has access"}
                      </div>
                    </div>
                  </div>
                  <div className="flex flex-wrap gap-2">
                    <a
                      href={api.databaseExportURL(site.id, d.name, engine)}
                      className="inline-flex h-8 items-center gap-2 rounded-control border border-line bg-surface-raised px-3 text-xs font-medium text-ink hover:border-line-strong"
                    >
                      <Download size={14} aria-hidden /> Export
                    </a>
                    {canEdit && (
                      <>
                        {pmaStatus.data?.ready && (
                          <Button
                            size="sm"
                            variant="secondary"
                            disabled={pma.opening}
                            onClick={() => void pma.open(d.name)}
                          >
                            <Table2 size={14} aria-hidden /> Browse
                          </Button>
                        )}
                        <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "import", db: d.name })}>
                          <Upload size={14} aria-hidden /> Import
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          aria-label={`Delete ${d.name}`}
                          onClick={() => setDialog({ kind: "drop", db: d.name })}
                        >
                          <Trash2 size={14} aria-hidden />
                        </Button>
                      </>
                    )}
                  </div>
                </li>
              );
            })}
          </ul>
        )}
      </Card>

      {canEdit && engine === "" && <PhpMyAdminCard pma={pma} />}

      <Card
        title="Database users"
        info={`Apps sign in to ${name} with one of these users.`}
        actions={
          canEdit && (
            <Button variant="secondary" onClick={() => setDialog({ kind: "user" })}>
              <Plus size={16} aria-hidden /> New user
            </Button>
          )
        }
      >
        {data.users.length === 0 ? (
          <EmptyState icon={<Users size={22} aria-hidden />} title="No users yet" />
        ) : (
          <ul className="divide-y divide-line">
            {data.users.map((u) => (
              <li key={u.name} className="flex flex-wrap items-center justify-between gap-3 py-3.5">
                <div className="flex min-w-0 items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-control bg-surface-raised text-ink-muted">
                    <UserRound size={17} aria-hidden />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate font-mono text-sm font-medium">{u.name}</div>
                    <div className="mt-1 flex flex-wrap gap-1">
                      {u.dbs.length === 0 ? (
                        <span className="text-xs text-ink-muted">No database access</span>
                      ) : (
                        u.dbs.map((d) => <Badge key={d}>{d}</Badge>)
                      )}
                    </div>
                  </div>
                </div>
                <div className={`flex flex-wrap gap-2 ${canEdit ? "" : "hidden"}`}>
                  <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "user", user: u })}>
                    Access
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "reset", user: u })}>
                    <KeyRound size={14} aria-hidden /> New password
                  </Button>
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={`Delete ${u.name}`}
                    onClick={() => setDialog({ kind: "dropUser", user: u })}
                  >
                    <Trash2 size={14} aria-hidden />
                  </Button>
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>

      {dialog?.kind === "create" && <CreateDatabase site={site} onCreated={setShown} onClose={close} />}
      {dialog?.kind === "import" && <ImportDatabase site={site} db={dialog.db} onClose={close} />}
      {dialog?.kind === "drop" && <DropDatabase site={site} db={dialog.db} onClose={close} />}
      {dialog?.kind === "user" && (
        <UserEditor site={site} dbs={data.dbs} user={dialog.user} onSaved={(s) => s && setShown(s)} onClose={close} />
      )}
      {dialog?.kind === "reset" && (
        <Modal
          title={`New password for ${dialog.user.name}?`}
          description="Apps using the old password stop connecting until you update their settings (for WordPress: wp-config.php)."
          onClose={close}
        >
          {reset.isError && <Alert>{errorMessage(reset.error)}</Alert>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              Cancel
            </Button>
            <Button disabled={reset.isPending} onClick={() => reset.mutate(dialog.user)}>
              Generate new password
            </Button>
          </div>
        </Modal>
      )}
      {dialog?.kind === "dropUser" && (
        <Modal
          title={`Delete user ${dialog.user.name}?`}
          description="Apps that sign in with this user stop working. The databases themselves are kept."
          onClose={close}
        >
          {dropUser.isError && <Alert>{errorMessage(dropUser.error)}</Alert>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={dropUser.isPending} onClick={() => dropUser.mutate(dialog.user)}>
              Delete user
            </Button>
          </div>
        </Modal>
      )}
    </div>
  );
}
