import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Plus, Server } from "lucide-react";
import { api, errorMessage, StackStatus } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, Checkbox, InfoTip, Tile } from "../../components/ui";

/** StackSetup installs Nginx, PHP and MariaDB on a fresh server. */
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
    <Card
      title="Set up the web server"
      info="Your server needs a web server before it can host sites. This installs everything in one go and takes a few minutes."
    >
      {jobId ? (
        <JobProgress jobId={jobId} onFinished={() => void qc.invalidateQueries({ queryKey: ["stack"] })} />
      ) : busy ? (
        <Alert tone="info">An installation is already running. This page updates when it finishes.</Alert>
      ) : (
        <div className="space-y-5">
          <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
            <Tile>
              <div className="flex items-center gap-1 text-sm font-medium">
                Nginx <InfoTip>The web server that answers visitors. Always installed.</InfoTip>
              </div>
            </Tile>
            <Tile>
              <div className="flex items-center gap-1 text-sm font-medium">
                PHP <InfoTip>Runs WordPress and other PHP sites. Pick one or more versions.</InfoTip>
              </div>
              <div className="mt-3 space-y-2">
                {stack.php.map((p) => (
                  <Checkbox
                    key={p.version}
                    label={`PHP ${p.version}${p.native ? " (recommended)" : ""}`}
                    checked={php.includes(p.version)}
                    onChange={(on) => toggle(p.version, on)}
                  />
                ))}
              </div>
            </Tile>
            <Tile>
              <div className="flex items-center gap-1 text-sm font-medium">
                MariaDB <InfoTip>The database most sites need, including WordPress.</InfoTip>
              </div>
              <div className="mt-3">
                <Checkbox label="Install MariaDB" checked={mariadb} onChange={setMariaDB} />
              </div>
            </Tile>
            <Tile>
              <div className="flex items-center gap-1 text-sm font-medium">
                PostgreSQL{" "}
                <InfoTip>
                  A second database server, for apps built on PostgreSQL (many Python and Node.js apps). You can add it
                  later too.
                </InfoTip>
              </div>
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
            <Server size={16} aria-hidden /> Install web server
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
  const missing = stack.php.filter((p) => !p.installed);
  return (
    <Card title="Web stack" info="Software your sites run on.">
      <div className="flex flex-wrap gap-2">
        <Badge tone="good">Nginx {shortVersion(stack.nginx.version)}</Badge>
        {stack.php
          .filter((p) => p.installed)
          .map((p) => (
            <Badge key={p.version} tone="good">
              PHP {p.version}
            </Badge>
          ))}
        {stack.mariadb.installed ? (
          <Badge tone="good">MariaDB {shortVersion(stack.mariadb.version)}</Badge>
        ) : (
          <Badge>MariaDB not installed</Badge>
        )}
        {stack.postgres?.installed && <Badge tone="good">PostgreSQL {stack.postgres.version}</Badge>}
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
              <Plus size={14} aria-hidden /> PHP {p.version}
            </Button>
          ))}
          {!stack.mariadb.installed && (
            <Button
              size="sm"
              variant="secondary"
              disabled={busy || install.isPending}
              onClick={() => install.mutate({ php: [], mariadb: true })}
            >
              <Plus size={14} aria-hidden /> MariaDB
            </Button>
          )}
          {stack.postgres && !stack.postgres.installed && (
            <Button
              size="sm"
              variant="secondary"
              disabled={busy || install.isPending}
              onClick={() => install.mutate({ php: [], mariadb: false, postgres: true })}
            >
              <Plus size={14} aria-hidden /> PostgreSQL
            </Button>
          )}
        </div>
      )}
      {busy && !jobId && <p className="mt-3 text-xs text-ink-muted">An installation is running…</p>}
      {install.isError && (
        <div className="mt-3">
          <Alert>{errorMessage(install.error)}</Alert>
        </div>
      )}
    </Card>
  );
}

export function shortVersion(v?: string): string {
  if (!v) return "";
  const m = v.match(/^(?:\d+:)?(\d+\.\d+(?:\.\d+)?)/);
  return m?.[1] ?? v;
}
