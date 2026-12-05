import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useContext, useState } from "react";
import { Database, Download, KeyRound, Plus, Table2, Trash2, Upload, UserRound, Users } from "lucide-react";
import { api, DBEngine, DBUser, errorMessage, Site } from "../../api";
import { Alert, Badge, Button, Card, EmptyState, Modal, Secrets, Segmented } from "../../components/ui";
import { formatBytes } from "../../format";
import { navigate } from "../../router";
import { useCanEdit } from "../../session";
import { Dialog, EngineContext, Shown, engineName } from "./databases/common";
import { PhpMyAdminCard, usePhpMyAdmin } from "./databases/PhpMyAdminCard";
import { CreateDatabase, DropDatabase, ImportDatabase } from "./databases/DatabaseDialogs";
import { UserEditor } from "./databases/UserEditor";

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
