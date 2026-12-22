import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useContext, useState } from "react";
import { Database, Users } from "lucide-react";
import { api, DBEngine, DBUser, errorMessage, Site } from "../../api";
import { Alert, Badge, Button, Card, Choice, LinkButton, Modal, Row, Secrets, ShownSecrets } from "../../components/ui";
import { formatBytes } from "../../format";
import { navigate } from "../../router";
import { useCanEdit } from "../../session";
import { Dialog, EngineContext, engineName } from "./databases/common";
import { PhpMyAdminCard, usePhpMyAdmin } from "./databases/PhpMyAdminCard";
import { CreateDatabase, DropDatabase, ImportDatabase } from "./databases/DatabaseDialogs";
import { UserEditor } from "./databases/UserEditor";

export default function Databases({ site }: { site: Site }) {
  const stack = useQuery({ queryKey: ["stack"], queryFn: api.stack });
  const [engine, setEngine] = useState<DBEngine>("");
  const hasPostgres = !!stack.data?.stack.postgres.installed;
  return (
    <>
      {hasPostgres && (
        <div className="mb-6">
          <Choice<DBEngine>
            label="Database server"
            value={engine}
            onChange={setEngine}
            options={[
              { value: "", label: "MariaDB" },
              { value: "postgres", label: "PostgreSQL" },
            ]}
          />
        </div>
      )}
      <EngineContext.Provider value={hasPostgres ? engine : ""}>
        <EngineDatabases key={hasPostgres ? engine : ""} site={site} />
      </EngineContext.Provider>
    </>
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
  const [shown, setShown] = useState<ShownSecrets>();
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
      <Row>
        <Card title={`${name} is not installed`} icon={<Database />} wash="brand">
          <p className="text-sm text-ink-muted">Install it on the Websites page to give your sites databases.</p>
          <Button className="mt-5" onClick={() => navigate("/sites")}>
            Go to Websites
          </Button>
        </Card>
      </Row>
    );
  }
  if (!data.running) {
    return <Alert>{name} is installed but not running. Start it under Services on the Overview page.</Alert>;
  }
  const showPma = canEdit && engine === "";
  const actions = "flex flex-wrap items-center gap-4";

  return (
    <>
      {shown && (
        <Row>
          <Secrets title={shown.title} items={shown.items} onDismiss={() => setShown(undefined)} />
        </Row>
      )}

      <Row className="xl:grid-cols-12">
        <Card
          className={showPma ? "xl:col-span-8" : "xl:col-span-12"}
          title="Databases"
          icon={<Database />}
          actions={canEdit && <Button onClick={() => setDialog({ kind: "create" })}>New database</Button>}
        >
          <p className="text-sm text-ink-muted">
            {engine === "postgres"
              ? `PostgreSQL ${data.version ?? ""}, connect from the site with host 127.0.0.1, port 5432`
              : `MariaDB ${data.version ?? ""}, connect from the site with host localhost`}
          </p>
          {data.dbs.length === 0 ? (
            <p className="mt-4 text-sm text-ink-muted">
              No databases yet. WordPress and most apps need one: create it here, then use its name, user and password
              in the app&apos;s setup.
            </p>
          ) : (
            <ul className="mt-2 divide-y divide-line">
              {data.dbs.map((d) => {
                const users = data.users.filter((u) => u.dbs.includes(d.name));
                return (
                  <li key={d.name} className="flex flex-wrap items-center justify-between gap-4 py-4">
                    <div className="min-w-0">
                      <div className="font-mono text-sm [overflow-wrap:anywhere]">{d.name}</div>
                      <div className="mt-1 text-sm text-ink-muted">
                        {formatBytes(d.bytes)}, {d.tables} table{d.tables === 1 ? "" : "s"},{" "}
                        {users.length > 0 ? `used by ${users.map((u) => u.name).join(", ")}` : "no user has access"}
                      </div>
                    </div>
                    <div className={actions}>
                      {canEdit && pmaStatus.data?.ready && (
                        <LinkButton disabled={pma.opening} onClick={() => void pma.open(d.name)}>
                          Browse
                        </LinkButton>
                      )}
                      <a
                        href={api.databaseExportURL(site.id, d.name, engine)}
                        className="text-xs font-medium text-brand-strong hover:underline"
                      >
                        Export
                      </a>
                      {canEdit && (
                        <>
                          <LinkButton onClick={() => setDialog({ kind: "import", db: d.name })}>Import</LinkButton>
                          <LinkButton
                            tone="red"
                            aria-label={`Delete ${d.name}`}
                            onClick={() => setDialog({ kind: "drop", db: d.name })}
                          >
                            Delete
                          </LinkButton>
                        </>
                      )}
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </Card>
        {showPma && <PhpMyAdminCard pma={pma} />}
      </Row>

      <Row>
        <Card
          title="Database users"
          icon={<Users />}
          actions={
            canEdit && (
              <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "user" })}>
                New user
              </Button>
            )
          }
        >
          {data.users.length === 0 ? (
            <p className="text-sm text-ink-muted">No users yet. Apps sign in to {name} with one of these users.</p>
          ) : (
            <ul className="-my-4 divide-y divide-line">
              {data.users.map((u) => (
                <li key={u.name} className="flex flex-wrap items-center justify-between gap-4 py-4">
                  <div className="flex min-w-0 flex-wrap items-center gap-3">
                    <span className="font-mono text-sm [overflow-wrap:anywhere]">{u.name}</span>
                    {u.dbs.length === 0 ? (
                      <span className="text-sm text-ink-faint">No database access</span>
                    ) : (
                      u.dbs.map((d) => <Badge key={d}>{d}</Badge>)
                    )}
                  </div>
                  {canEdit && (
                    <div className={actions}>
                      <LinkButton onClick={() => setDialog({ kind: "user", user: u })}>Access</LinkButton>
                      <LinkButton onClick={() => setDialog({ kind: "reset", user: u })}>New password</LinkButton>
                      <LinkButton
                        tone="red"
                        aria-label={`Delete ${u.name}`}
                        onClick={() => setDialog({ kind: "dropUser", user: u })}
                      >
                        Delete
                      </LinkButton>
                    </div>
                  )}
                </li>
              ))}
            </ul>
          )}
        </Card>
      </Row>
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
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={close}>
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
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={dropUser.isPending} onClick={() => dropUser.mutate(dialog.user)}>
              Delete user
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}
