import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Layers, Server } from "lucide-react";
import { api, errorMessage, StackStatus } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, Checkbox, Tile } from "../../components/ui";

export function StackSetup({ stack, busy }: { stack: StackStatus; busy: boolean }) {
  const qc = useQueryClient();
  const native = stack.php.find((p) => p.native)?.version ?? "8.3";
  const [php, setPHP] = useState<string[]>([native]);
  const [mariadb, setMariaDB] = useState(true);
  const [postgres, setPostgres] = useState(false);
  const [jobId, setJobId] = useState<string>();
  const install = useMutation({
    mutationFn: () => api.installStack({ nginx: true, mariadb, postgres, php }),
    onSuccess: (r) => setJobId(r.job.id),
  });
  const toggle = (v: string, on: boolean) => setPHP(on ? [...php, v].sort() : php.filter((x) => x !== v));

  return (
    <Card title="Set up the web server" icon={<Server />}>
      <p className="mb-5 text-sm text-ink-muted">
        Your server needs a web server before it can host websites. This installs everything in one go and takes a few
        minutes.
      </p>
      {jobId ? (
        <JobProgress jobId={jobId} onFinished={() => void qc.invalidateQueries({ queryKey: ["stack"] })} />
      ) : busy ? (
        <Alert tone="info">An installation is already running. This page updates when it finishes.</Alert>
      ) : (
        <div className="space-y-5">
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
            <Tile>
              <div className="text-sm font-medium">Nginx</div>
              <p className="mt-1 text-sm text-ink-muted">The web server that answers visitors. Always installed.</p>
            </Tile>
            <Tile>
              <div className="text-sm font-medium">PHP</div>
              <p className="mt-1 text-sm text-ink-muted">Runs WordPress and other PHP sites.</p>
              <div className="mt-3 space-y-2">
                {stack.php
                  .filter((p) => p.available)
                  .map((p) => (
                    <Checkbox
                      key={p.version}
                      label={`PHP ${p.version}${p.native ? " (recommended)" : ""}`}
                      checked={php.includes(p.version)}
                      onChange={(on) => toggle(p.version, on)}
                    />
                  ))}
              </div>
              <PHPNotYet stack={stack} className="mt-3" />
            </Tile>
            <Tile>
              <div className="text-sm font-medium">MariaDB</div>
              <p className="mt-1 text-sm text-ink-muted">The database most sites need, WordPress included.</p>
              <div className="mt-3">
                <Checkbox label="Install MariaDB" checked={mariadb} onChange={setMariaDB} />
              </div>
            </Tile>
            <Tile>
              <div className="text-sm font-medium">PostgreSQL</div>
              <p className="mt-1 text-sm text-ink-muted">For apps built on PostgreSQL. You can add it later too.</p>
              <div className="mt-3">
                <Checkbox label="Install PostgreSQL" checked={postgres} onChange={setPostgres} />
              </div>
            </Tile>
          </div>
          {php.some((v) => !stack.php.find((p) => p.version === v)?.native) && (
            <p className="text-xs text-ink-muted">
              Versions not shipped with {stack.system} come from the widely used{" "}
              <span className="font-mono">{stack.extra_php}</span> package archive.
            </p>
          )}
          {install.isError && <Alert>{errorMessage(install.error)}</Alert>}
          <Button disabled={install.isPending} onClick={() => install.mutate()}>
            Install web server
          </Button>
        </div>
      )}
    </Card>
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
          .map((p) => (
            <Badge key={p.version} tone="green">
              PHP {p.version}
            </Badge>
          ))}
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
