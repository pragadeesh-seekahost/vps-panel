import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { ChevronRight, Globe, Lock, LockOpen, Plus, RefreshCw, Server } from "lucide-react";
import { api, errorMessage, Site, SiteKind, StackStatus, WWWMode } from "../api";
import { siteKindLabel } from "./SiteDetail";
import { formatBytes, formatDateTime } from "../format";
import JobProgress from "../components/JobProgress";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  EmptyState,
  Field,
  InfoTip,
  Segmented,
  Select,
  TextArea,
  Tile,
} from "../components/ui";
import { navigate } from "../router";
import { useIsAdmin } from "../session";

export function siteStateBadge(s: Site) {
  if (s.state === "error") return <Badge tone="bad">Needs attention</Badge>;
  if (s.state === "creating") return <Badge tone="accent">Setting up</Badge>;
  if (s.state === "deleting") return <Badge tone="warn">Deleting</Badge>;
  if (s.busy) return <Badge tone="accent">Updating</Badge>;
  return <Badge tone="good">Live</Badge>;
}

export function sslBadge(s: Site) {
  if (s.ssl_state === "active")
    return (
      <Badge tone="good">
        <Lock size={12} aria-hidden /> HTTPS
      </Badge>
    );
  if (s.ssl_state === "pending") return <Badge tone="accent">Getting certificate</Badge>;
  if (s.ssl_state === "error") return <Badge tone="bad">Certificate problem</Badge>;
  return (
    <Badge>
      <LockOpen size={12} aria-hidden /> HTTP only
    </Badge>
  );
}

/** StackSetup installs Nginx, PHP and MariaDB on a fresh server. */
function StackSetup({ stack, busy }: { stack: StackStatus; busy: boolean }) {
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

function StackSummary({ stack, busy }: { stack: StackStatus; busy: boolean }) {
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

/** RepairAll writes the server-wide settings and every site's
 * configuration again from the panel's settings. It also runs by itself
 * once after each panel update. */
function RepairAll() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["repair-status"], queryFn: api.repairStatus });
  const [jobId, setJobId] = useState<string>();
  const run = useMutation({ mutationFn: api.repairAll, onSuccess: (r) => setJobId(r.job.id) });
  const last = q.data?.last;
  const drifted = q.data?.sites ?? [];
  const running = jobId ?? (q.data?.busy && last?.state === "running" ? last.id : undefined);
  return (
    <Card
      title="Repair"
      info="Writes the server-wide settings and every site's configuration, cron jobs and SSH access again from the panel's settings. It runs by itself after each panel update."
      actions={
        q.data &&
        (drifted.length > 0 ? (
          <Badge tone="bad">{drifted.length} need repair</Badge>
        ) : (
          <Badge tone="good">In order</Badge>
        ))
      }
    >
      <div className="space-y-4">
        {drifted.length > 0 && (
          <ul className="space-y-1.5 text-sm">
            {drifted.map((d) => (
              <li key={d.id}>
                <button className="text-accent-strong hover:underline" onClick={() => navigate(`/sites/${d.id}`)}>
                  {d.domain}
                </button>
                : {d.problems.map((p) => p.text).join("; ")}
              </li>
            ))}
          </ul>
        )}
        {running ? (
          <JobProgress
            key={running}
            jobId={running}
            onFinished={() => {
              setJobId(undefined);
              void qc.invalidateQueries({ queryKey: ["repair-status"] });
              void qc.invalidateQueries({ queryKey: ["sites"] });
            }}
          />
        ) : (
          last && (
            <p className="text-sm text-ink-muted">
              Last run {formatDateTime(last.created_at)}: {last.title},{" "}
              {last.state === "succeeded" ? "everything in order" : last.state}
              {last.error ? ` (${last.error})` : ""}.
            </p>
          )
        )}
        {run.isError && <Alert>{errorMessage(run.error)}</Alert>}
        <Button
          variant={drifted.length > 0 ? "primary" : "secondary"}
          disabled={!!running || run.isPending}
          onClick={() => run.mutate()}
        >
          <RefreshCw size={16} aria-hidden /> Repair everything
        </Button>
      </div>
    </Card>
  );
}

function shortVersion(v?: string): string {
  if (!v) return "";
  const m = v.match(/^(?:\d+:)?(\d+\.\d+(?:\.\d+)?)/);
  return m?.[1] ?? v;
}

export const wwwOptions = (domain: string): { value: WWWMode; label: string }[] => {
  const d = domain.replace(/^www\./, "") || "example.com";
  return [
    { value: "apex", label: `${d} (www. redirects here)` },
    { value: "www", label: `www.${d} (${d} redirects here)` },
    { value: "off", label: `Only ${d}` },
  ];
};

export function parseAliases(text: string): string[] {
  return text
    .split(/[\s,]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function AddSite({
  stack,
  nodeVersions,
  defaultNode,
  onClose,
}: {
  stack: StackStatus;
  nodeVersions: string[];
  defaultNode: string;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const installed = stack.php.filter((p) => p.installed);
  const [domain, setDomain] = useState("");
  const [kind, setKind] = useState<SiteKind>(installed.length ? "php" : "static");
  const [node, setNode] = useState(defaultNode);
  const [php, setPHP] = useState(
    installed.find((p) => p.native)?.version ?? installed[installed.length - 1]?.version ?? "",
  );
  const [www, setWWW] = useState<WWWMode>("apex");
  const [aliases, setAliases] = useState("");
  const [started, setStarted] = useState<{ job: string; site: number }>();
  const create = useMutation({
    mutationFn: () =>
      api.createSite({
        domain,
        kind,
        php: kind === "php" ? php : "",
        node: kind === "node" ? node : undefined,
        www,
        aliases: parseAliases(aliases),
      }),
    onSuccess: (r) => {
      setStarted({ job: r.job.id, site: r.site!.id });
      void qc.invalidateQueries({ queryKey: ["sites"] });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };

  if (started) {
    return (
      <Card title={`Creating ${domain}`}>
        <JobProgress
          jobId={started.job}
          onFinished={(j) => {
            void qc.invalidateQueries({ queryKey: ["sites"] });
            if (j.state === "succeeded") navigate(`/sites/${started.site}`);
          }}
        />
        <div className="mt-4">
          <Button variant="secondary" onClick={() => navigate(`/sites/${started.site}`)}>
            Open site
          </Button>
        </div>
      </Card>
    );
  }

  return (
    <Card
      title="Add a site"
      info="Each site gets its own system user, folder and PHP process or app, so sites can't read each other's files."
    >
      <form onSubmit={submit} className="space-y-5">
        <div className="grid gap-5 md:grid-cols-2">
          <Field
            label="Domain"
            placeholder="example.com"
            value={domain}
            onChange={(e) => setDomain(e.target.value)}
            required
            autoFocus
            hint="Point the domain's A record to this server's IP address."
          />
          <Select label="www address" value={www} onChange={(v) => setWWW(v as WWWMode)} options={wwwOptions(domain)} />
        </div>
        <div className="space-y-2">
          <div className="text-sm font-medium">Site type</div>
          <Segmented
            label="Site type"
            value={kind}
            onChange={setKind}
            options={[
              { value: "php", label: "PHP (WordPress, Laravel…)" },
              { value: "static", label: "Static HTML" },
              { value: "node", label: "Node.js app" },
              { value: "python", label: "Python app" },
            ]}
          />
        </div>
        {kind === "node" && (
          <div className="max-w-xs">
            <Select
              label="Node.js version"
              value={node}
              onChange={setNode}
              options={nodeVersions.map((v) => ({ value: v, label: `Node.js ${v} LTS` }))}
              hint="Downloaded from nodejs.org and checked the first time it is used."
            />
          </div>
        )}
        {(kind === "node" || kind === "python") && (
          <p className="max-w-2xl text-sm text-ink-muted">
            The site starts with a small starter app in its <code className="font-mono text-xs">app</code> folder.
            Upload your own code there, then set the start command and install its dependencies on the site's App tab.
          </p>
        )}
        {kind === "php" && (
          <div className="max-w-xs">
            <Select
              label="PHP version"
              value={php}
              onChange={setPHP}
              options={installed.map((p) => ({ value: p.version, label: `PHP ${p.version}` }))}
              hint={installed.length === 0 ? "Install a PHP version first." : undefined}
            />
          </div>
        )}
        <TextArea
          label="Extra domains (optional)"
          value={aliases}
          onChange={setAliases}
          placeholder="shop.example.net"
          hint="Other names that show this same site, one per line."
          rows={2}
        />
        {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
        <div className="flex gap-2">
          <Button type="submit" disabled={create.isPending || !domain || (kind === "php" && !php)}>
            Create site
          </Button>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
        </div>
      </form>
    </Card>
  );
}

export default function Sites() {
  const stackQ = useQuery({
    queryKey: ["stack"],
    queryFn: api.stack,
    refetchInterval: (q) => (q.state.data?.busy ? 5000 : false),
  });
  const sitesQ = useQuery({
    queryKey: ["sites"],
    queryFn: api.sites,
    refetchInterval: (q) => (q.state.data?.sites.some((s) => s.busy) ? 3000 : false),
  });
  const [adding, setAdding] = useState(false);
  const admin = useIsAdmin();

  if (stackQ.isError) return <Alert>{errorMessage(stackQ.error)}</Alert>;
  if (!stackQ.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  const { stack, busy } = stackQ.data;
  if (!stack.nginx.installed || !stack.configured) {
    return admin ? (
      <StackSetup stack={stack} busy={busy} />
    ) : (
      <Card>
        <EmptyState icon={<Globe size={22} aria-hidden />} title="No sites yet" />
      </Card>
    );
  }

  const list = sitesQ.data?.sites ?? [];
  const sizes = sitesQ.data?.usage ?? {};
  const measured = list.filter((s) => sizes[s.id]);
  const allSpace = measured.reduce((a, s) => a + sizes[s.id]!.total, 0);
  return (
    <div className="space-y-6">
      {adding && (
        <AddSite
          stack={stack}
          nodeVersions={stackQ.data.node_versions}
          defaultNode={stackQ.data.default_node}
          onClose={() => setAdding(false)}
        />
      )}
      <Card
        title="Sites"
        description={
          list.length
            ? `${list.length} site${list.length === 1 ? "" : "s"} on this server${measured.length ? ` · ${formatBytes(allSpace)} of disk` : ""}`
            : undefined
        }
        actions={
          admin &&
          !adding && (
            <Button onClick={() => setAdding(true)}>
              <Plus size={16} aria-hidden /> Add site
            </Button>
          )
        }
      >
        {sitesQ.isError && <Alert>{errorMessage(sitesQ.error)}</Alert>}
        {sitesQ.data && list.length === 0 && (
          <div className="flex flex-col items-center gap-3 py-10 text-center">
            <span className="flex h-12 w-12 items-center justify-center rounded-card bg-accent/15 text-accent-strong">
              <Globe size={22} aria-hidden />
            </span>
            <div className="text-sm font-medium">No sites yet</div>
            <p className="max-w-sm text-sm text-ink-muted">
              {admin
                ? "Add your first site. You can install WordPress on it or upload your own files."
                : "No sites have been shared with your account yet. Ask the server's owner."}
            </p>
          </div>
        )}
        <ul className="divide-y divide-line">
          {list.map((s) => (
            <li key={s.id}>
              <button
                type="button"
                onClick={() => navigate(`/sites/${s.id}`)}
                className="flex w-full flex-wrap items-center justify-between gap-3 rounded-control px-2 py-3.5 text-left hover:bg-surface-raised/50"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-control bg-surface-raised text-ink-muted">
                    <Globe size={17} aria-hidden />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium">{s.display_domain}</div>
                    <div className="truncate text-xs text-ink-muted">
                      {siteKindLabel(s)}
                      {s.aliases.length > 0 && ` · +${s.aliases.length} domain${s.aliases.length === 1 ? "" : "s"}`}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  {sizes[s.id] && (
                    <span
                      className="mr-1 text-xs tabular-nums text-ink-muted"
                      title="Disk space on this server: files, databases and backups kept here"
                    >
                      {formatBytes(sizes[s.id]!.total)}
                    </span>
                  )}
                  {sslBadge(s)}
                  {s.staging_of ? <Badge tone="warn">Staging</Badge> : null}
                  {siteStateBadge(s)}
                  <ChevronRight size={16} className="text-ink-faint" aria-hidden />
                </div>
              </button>
            </li>
          ))}
        </ul>
      </Card>
      {admin && <StackSummary stack={stack} busy={busy} />}
      {admin && <RepairAll />}
    </div>
  );
}
