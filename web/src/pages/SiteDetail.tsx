import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChangeEvent, useState } from "react";
import {
  ArchiveRestore,
  BarChart3,
  HardDrive,
  CornerUpRight,
  Cpu,
  SquareTerminal,
  Boxes,
  Clock,
  Database,
  FolderOpen as FolderIcon,
  KeyRound,
  ExternalLink,
  FolderOpen,
  LayoutGrid,
  Lock,
  RefreshCw,
  Trash2,
  Upload,
} from "lucide-react";
import { api, errorMessage, Job, PHPSettings, Site, WWWMode } from "../api";
import JobProgress from "../components/JobProgress";
import { Alert, Badge, Button, Card, Checkbox, Field, Modal, Select, Tabs, TextArea, Tile } from "../components/ui";
import { formatDateTime, timeAgo } from "../format";
import { navigate } from "../router";
import { parseAliases, siteStateBadge, sslBadge, wwwOptions } from "./Sites";
import Access from "./site/Access";
import SiteBackups from "./site/Backups";
import Cron from "./site/Cron";
import Files from "./site/Files";
import WordPress from "./site/WordPress";
import Databases from "./site/Databases";
import TerminalTab from "./site/TerminalTab";
import AppTab from "./site/App";
import Staging from "./site/Staging";
import Redirects from "./site/Redirects";
import Stats from "./site/Stats";
import Usage from "./site/Usage";
import { useCanEdit, useIsAdmin } from "../session";

export const siteTabs = [
  { id: "overview", label: "Overview", icon: <LayoutGrid size={16} aria-hidden /> },
  { id: "app", label: "App", icon: <Cpu size={16} aria-hidden /> },
  { id: "wordpress", label: "WordPress", icon: <Boxes size={16} aria-hidden /> },
  { id: "stats", label: "Stats", icon: <BarChart3 size={16} aria-hidden /> },
  { id: "usage", label: "Disk usage", icon: <HardDrive size={16} aria-hidden /> },
  { id: "files", label: "Files", icon: <FolderIcon size={16} aria-hidden /> },
  { id: "databases", label: "Databases", icon: <Database size={16} aria-hidden /> },
  { id: "redirects", label: "Redirects", icon: <CornerUpRight size={16} aria-hidden /> },
  { id: "cron", label: "Cron jobs", icon: <Clock size={16} aria-hidden /> },
  { id: "access", label: "SSH & SFTP", icon: <KeyRound size={16} aria-hidden /> },
  { id: "terminal", label: "Terminal", icon: <SquareTerminal size={16} aria-hidden /> },
  { id: "backups", label: "Backups", icon: <ArchiveRestore size={16} aria-hidden /> },
];

export function siteKindLabel(s: Site): string {
  if (s.kind === "php") return `PHP ${s.php}`;
  if (s.kind === "node") return `Node.js ${s.app?.version ?? ""} app`;
  if (s.kind === "python") return "Python app";
  return "Static site";
}

function canonical(s: Site): string {
  return s.www === "www" ? `www.${s.display_domain}` : s.display_domain;
}

function allHosts(s: Site): string[] {
  const h = [s.www === "www" ? `www.${s.domain}` : s.domain];
  if (s.www === "apex") h.push(`www.${s.domain}`);
  if (s.www === "www") h.push(s.domain);
  return [...h, ...s.aliases];
}

function useSiteJobs(site?: Site) {
  return useQuery({
    queryKey: ["jobs", site?.slug],
    queryFn: () => api.jobs(100),
    enabled: !!site,
    select: (d) => d.jobs.filter((j) => j.target === `site:${site?.slug}`),
    refetchInterval: site?.busy ? 3000 : false,
  });
}

const phpDefaults: PHPSettings = {
  memory_mb: 256,
  upload_mb: 128,
  max_execution: 300,
  max_input_vars: 3000,
  display_errors: false,
};

function choices(values: number[], current: number, label: (n: number) => string) {
  return [...new Set([...values, current])].sort((a, b) => a - b).map((n) => ({ value: String(n), label: label(n) }));
}

const mb = (n: number) => (n >= 1024 && n % 1024 === 0 ? `${n / 1024} GB` : `${n} MB`);
const secs = (n: number) => (n >= 60 && n % 60 === 0 ? `${n / 60} min` : `${n} s`);

/** PHPLimits edits the site's PHP limits; saving re-applies the site. */
function PHPLimits({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const cur = site.php_settings!;
  const [p, setP] = useState<PHPSettings>(cur);
  const save = useMutation({
    mutationFn: (next: PHPSettings) =>
      api.updateSite(site.id, {
        php: site.php ?? "",
        www: site.www,
        aliases: site.aliases,
        force_https: site.force_https,
        php_settings: next,
      }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const dirty = JSON.stringify(p) !== JSON.stringify(cur);
  const isDefault = JSON.stringify(cur) === JSON.stringify(phpDefaults);
  return (
    <Card
      title="PHP settings"
      info="Limits for this website's PHP. The web server's upload limit and timeouts follow them."
      actions={
        !isDefault && (
          <Button
            size="sm"
            variant="ghost"
            disabled={save.isPending || site.busy}
            onClick={() => save.mutate(phpDefaults)}
          >
            Reset to defaults
          </Button>
        )
      }
    >
      <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
        <Select
          label="Memory limit"
          value={String(p.memory_mb)}
          onChange={(v) => setP({ ...p, memory_mb: Number(v) })}
          options={choices([128, 256, 512, 768, 1024, 2048], p.memory_mb, mb)}
          hint="Per PHP process. WordPress needs 256 MB or more."
        />
        <Select
          label="Max upload size"
          value={String(p.upload_mb)}
          onChange={(v) => setP({ ...p, upload_mb: Number(v) })}
          options={choices([8, 32, 64, 128, 256, 512, 1024, 2048], p.upload_mb, mb)}
          hint="Largest file a visitor or admin can upload."
        />
        <Select
          label="Max execution time"
          value={String(p.max_execution)}
          onChange={(v) => setP({ ...p, max_execution: Number(v) })}
          options={choices([30, 60, 120, 300, 600, 1200], p.max_execution, secs)}
          hint="How long one request may run."
        />
        <Select
          label="Max input vars"
          value={String(p.max_input_vars)}
          onChange={(v) => setP({ ...p, max_input_vars: Number(v) })}
          options={choices([1000, 3000, 5000, 10000, 20000], p.max_input_vars, String)}
          hint="Raise it if long menus or forms do not save."
        />
      </div>
      <div className="mt-4 space-y-2">
        <Checkbox
          label="Show PHP errors on the page (only while debugging)"
          checked={p.display_errors}
          onChange={(v) => setP({ ...p, display_errors: v })}
        />
        {p.display_errors && (
          <Alert tone="warning">
            Visitors will see error details, which can reveal file paths. Turn this off when you are done.
          </Alert>
        )}
      </div>
      {save.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      <div className="mt-4 flex justify-end">
        <Button disabled={!dirty || save.isPending || site.busy} onClick={() => save.mutate(p)}>
          {save.isPending ? "Saving…" : "Save PHP settings"}
        </Button>
      </div>
    </Card>
  );
}

function Settings({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const stack = useQuery({ queryKey: ["stack"], queryFn: api.stack });
  const [php, setPHP] = useState(site.php ?? "");
  const [www, setWWW] = useState<WWWMode>(site.www);
  const [aliases, setAliases] = useState(site.aliases.join("\n"));
  const save = useMutation({
    mutationFn: () =>
      api.updateSite(site.id, { php, www, aliases: parseAliases(aliases), force_https: site.force_https }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const dirty =
    php !== (site.php ?? "") || www !== site.www || parseAliases(aliases).join(",") !== site.aliases.join(",");
  const installed = stack.data?.stack.php.filter((p) => p.installed || p.version === site.php) ?? [];

  return (
    <Card
      title="Settings"
      info="Changes are checked before they go live; if the web server rejects them, nothing changes."
    >
      <div className="space-y-5">
        <div className="grid gap-5 md:grid-cols-2">
          <Select
            label="www address"
            value={www}
            onChange={(v) => setWWW(v as WWWMode)}
            options={wwwOptions(site.display_domain)}
          />
          {site.kind === "php" && (
            <Select
              label="PHP version"
              value={php}
              onChange={setPHP}
              options={installed.map((p) => ({ value: p.version, label: `PHP ${p.version}` }))}
              hint="Switching takes effect without downtime."
            />
          )}
        </div>
        <TextArea
          label="Extra domains"
          value={aliases}
          onChange={setAliases}
          placeholder="shop.example.net"
          hint="Other names that show this same site, one per line."
          rows={3}
        />
        {site.ssl_state === "active" && dirty && site.ssl_source !== "custom" && (
          <Alert tone="info">
            New names get the certificate extended to them when you save, once they point to this server.
          </Alert>
        )}
        {site.ssl_state === "active" && dirty && site.ssl_source === "custom" && (
          <Alert tone="info">Your own certificate is not changed: upload one that covers any new names.</Alert>
        )}
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex gap-2">
          <Button disabled={!dirty || site.busy || save.isPending} onClick={() => save.mutate()}>
            Save changes
          </Button>
        </div>
      </div>
    </Card>
  );
}

function HTTPS({ site, onJob, readOnly }: { site: Site; onJob: (id: string) => void; readOnly: boolean }) {
  const issue = useMutation({ mutationFn: () => api.issueCert(site.id), onSuccess: (r) => onJob(r.job.id) });
  const force = useMutation({
    mutationFn: (on: boolean) =>
      api.updateSite(site.id, { php: site.php ?? "", www: site.www, aliases: site.aliases, force_https: on }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const [uploading, setUploading] = useState(false);
  const hasCert = !!site.ssl_expires;
  const custom = site.ssl_source === "custom";
  const uncovered = hasCert ? allHosts(site).filter((h) => !site.ssl_hosts.includes(h)) : [];
  const days = site.ssl_expires ? Math.round((new Date(site.ssl_expires).getTime() - Date.now()) / 86_400_000) : 0;

  return (
    <Card
      title="HTTPS"
      info={
        custom
          ? "This site uses your own certificate. It is not renewed automatically: upload a new one before it expires, or switch to a free Let's Encrypt certificate."
          : "Free certificates from Let's Encrypt, renewed automatically 30 days before they expire. You can also upload your own."
      }
      actions={sslBadge(site)}
    >
      <div className="space-y-4">
        {hasCert ? (
          <div className="grid gap-3 md:grid-cols-2">
            <Tile>
              <div className="text-xs text-ink-muted">
                {custom ? "Your certificate, valid until" : "Let's Encrypt, valid until"}
              </div>
              <div className="mt-1 text-sm font-medium">
                {formatDateTime(site.ssl_expires!)} <span className="text-ink-muted">({days} days)</span>
              </div>
            </Tile>
            <Tile>
              <div className="text-xs text-ink-muted">Covers</div>
              <div className="mt-1 break-words text-sm font-medium">{site.ssl_hosts.join(", ")}</div>
            </Tile>
          </div>
        ) : (
          <p className="text-sm text-ink-muted">
            Before you start, point <span className="font-medium text-ink">{canonical(site)}</span> to this server in
            your domain's DNS settings. Let's Encrypt checks it can reach the site over HTTP.
          </p>
        )}
        {site.ssl_error && <Alert tone={site.ssl_state === "active" ? "warning" : "error"}>{site.ssl_error}</Alert>}
        {uncovered.length > 0 && (
          <Alert tone="info">
            Not covered by the certificate: {uncovered.join(", ")}.{" "}
            {custom
              ? "Get a certificate that includes them to serve them over HTTPS."
              : "Renew to include them once their DNS points here."}
          </Alert>
        )}
        {custom && days <= 30 && (
          <Alert tone={days <= 7 ? "error" : "warning"}>
            Your certificate expires in {days} days. Upload the renewed certificate, or switch to Let's Encrypt.
          </Alert>
        )}
        {issue.isError && <Alert>{errorMessage(issue.error)}</Alert>}
        {force.isError && <Alert>{errorMessage(force.error)}</Alert>}
        <div className={`flex flex-wrap items-center gap-4 ${readOnly ? "hidden" : ""}`}>
          <Button disabled={site.busy || site.state !== "active" || issue.isPending} onClick={() => issue.mutate()}>
            <Lock size={16} aria-hidden />{" "}
            {!hasCert ? "Get free certificate" : custom ? "Switch to Let's Encrypt" : "Renew now"}
          </Button>
          <Button
            variant="secondary"
            disabled={site.busy || site.state !== "active"}
            onClick={() => setUploading(true)}
          >
            <Upload size={16} aria-hidden /> {custom ? "Upload renewed certificate" : "Upload your own"}
          </Button>
          {hasCert && (
            <Checkbox
              label="Always use HTTPS (redirect http:// visitors)"
              checked={site.force_https}
              onChange={(on) => !site.busy && force.mutate(on)}
            />
          )}
        </div>
      </div>
      {uploading && (
        <UploadCert
          site={site}
          onClose={() => setUploading(false)}
          onJob={(id) => {
            setUploading(false);
            onJob(id);
          }}
        />
      )}
    </Card>
  );
}

function UploadCert({ site, onClose, onJob }: { site: Site; onClose: () => void; onJob: (id: string) => void }) {
  const [certificate, setCertificate] = useState("");
  const [key, setKey] = useState("");
  const [chain, setChain] = useState("");
  const [untrusted, setUntrusted] = useState(false);
  const upload = useMutation({
    mutationFn: () => api.uploadCert(site.id, { certificate, private_key: key, chain, allow_untrusted: untrusted }),
    onSuccess: (r) => onJob(r.job.id),
  });
  const readFile = (set: (v: string) => void) => (e: ChangeEvent<HTMLInputElement>) => {
    const f = e.target.files?.[0];
    if (f) void f.text().then(set);
  };
  return (
    <Modal
      title="Upload your own certificate"
      description={`For ${canonical(site)}. Paste the PEM text or choose the files your certificate provider sent.`}
      onClose={onClose}
      wide
    >
      <div className="space-y-4">
        {[
          {
            label: "Certificate",
            value: certificate,
            set: setCertificate,
            hint: "Starts with -----BEGIN CERTIFICATE-----. The full chain may go here too.",
            accept: ".crt,.pem,.cer",
          },
          {
            label: "Private key",
            value: key,
            set: setKey,
            hint: "Starts with -----BEGIN PRIVATE KEY----- (or RSA / EC PRIVATE KEY). It never leaves this server.",
            accept: ".key,.pem",
          },
          {
            label: "Intermediate certificates (CA bundle)",
            value: chain,
            set: setChain,
            hint: "Optional if the certificate field already holds the full chain.",
            accept: ".crt,.pem,.ca-bundle,.cer",
          },
        ].map((f) => (
          <div key={f.label} className="space-y-1.5">
            <div className="flex items-center justify-between gap-3">
              <span className="text-sm font-medium">{f.label}</span>
              <label className="cursor-pointer text-xs font-medium text-accent-strong hover:underline">
                Choose file
                <input type="file" className="sr-only" accept={f.accept} onChange={readFile(f.set)} />
              </label>
            </div>
            <textarea
              aria-label={f.label}
              rows={4}
              value={f.value}
              spellCheck={false}
              onChange={(e) => f.set(e.target.value)}
              className="block w-full rounded-control border border-line bg-surface-sunken px-3.5 py-2.5 font-mono text-xs text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
            />
            <p className="text-xs text-ink-faint">{f.hint}</p>
          </div>
        ))}
        <Checkbox
          label="It is self-signed or from a private CA (browsers will show a warning)"
          checked={untrusted}
          onChange={setUntrusted}
        />
        {upload.isError && <Alert>{errorMessage(upload.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button disabled={upload.isPending || !certificate.trim() || !key.trim()} onClick={() => upload.mutate()}>
            {upload.isPending ? "Checking…" : "Check and install"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}

function DeleteSite({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const [open, setOpen] = useState(false);
  const [confirm, setConfirm] = useState("");
  const del = useMutation({ mutationFn: () => api.deleteSite(site.id, confirm), onSuccess: (r) => onJob(r.job.id) });
  return (
    <Card
      title="Delete site"
      info={`Removes the site's web server settings, ${site.kind === "php" ? "PHP process, " : site.kind === "node" || site.kind === "python" ? "app and its service, " : ""}certificate, system user and every file in its folder.`}
    >
      {!open ? (
        <Button variant="danger" disabled={site.busy} onClick={() => setOpen(true)}>
          <Trash2 size={16} aria-hidden /> Delete site…
        </Button>
      ) : (
        <div className="max-w-md space-y-4">
          <Alert tone="warning">This cannot be undone. Download anything you need first.</Alert>
          <Field
            label={`Type ${site.display_domain} to confirm`}
            value={confirm}
            onChange={(e) => setConfirm(e.target.value)}
            autoComplete="off"
          />
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="flex gap-2">
            <Button
              variant="danger"
              disabled={del.isPending || confirm.trim().toLowerCase() !== site.display_domain.toLowerCase()}
              onClick={() => del.mutate()}
            >
              Delete permanently
            </Button>
            <Button variant="ghost" onClick={() => setOpen(false)}>
              Cancel
            </Button>
          </div>
        </div>
      )}
    </Card>
  );
}

/** Configuration: the site's files on the server, compared with its
 * settings, and a repair that writes them again. */
function Configuration({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const q = useQuery({
    queryKey: ["site-check", site.id, site.busy],
    queryFn: () => api.siteCheck(site.id),
    enabled: !site.busy,
  });
  const repair = useMutation({ mutationFn: () => api.repairSite(site.id), onSuccess: (r) => onJob(r.job.id) });
  const problems = q.data?.problems ?? [];
  const broken = problems.length > 0 || site.state === "error";
  return (
    <Card
      title="Configuration"
      info="This site's files on the server (web server, PHP or app, cron jobs, SSH access), compared with its settings in the panel."
      actions={q.data && (broken ? <Badge tone="bad">Needs repair</Badge> : <Badge tone="good">In order</Badge>)}
    >
      <div className="space-y-4">
        {q.isLoading || site.busy ? (
          <p className="text-sm text-ink-muted">Checking…</p>
        ) : q.isError ? (
          <Alert>{errorMessage(q.error)}</Alert>
        ) : problems.length > 0 ? (
          <ul className="space-y-1.5 text-sm">
            {problems.map((p) => (
              <li key={p.path + p.problem} className="break-words">
                {p.text}
              </li>
            ))}
          </ul>
        ) : site.state === "error" ? (
          <p className="text-sm">The files match, but the last change did not complete. A repair finishes it.</p>
        ) : (
          <p className="text-sm text-ink-muted">Everything matches the panel's settings.</p>
        )}
        <p className="text-xs text-ink-muted">
          Repair writes the configuration, cron jobs and SSH access again from the panel's settings and reloads only
          what changed. Edits made by hand to these files are replaced. Your website's own files and databases are not
          touched.
        </p>
        {repair.isError && <Alert>{errorMessage(repair.error)}</Alert>}
        <Button
          variant={broken ? "primary" : "secondary"}
          disabled={site.busy || repair.isPending}
          onClick={() => repair.mutate()}
        >
          <RefreshCw size={16} aria-hidden /> Repair
        </Button>
      </div>
    </Card>
  );
}

function History({ jobs }: { jobs: Job[] }) {
  if (jobs.length === 0) return null;
  return (
    <Card title="Recent changes">
      <ul className="space-y-2 text-sm">
        {jobs.slice(0, 8).map((j) => (
          <li key={j.id} className="flex flex-wrap items-center justify-between gap-2">
            <span>{j.title}</span>
            <span className="flex items-center gap-2 text-xs text-ink-muted">
              {timeAgo(j.created_at)}
              <Badge tone={j.state === "succeeded" ? "good" : j.state === "running" ? "accent" : "bad"}>
                {j.state}
              </Badge>
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}

export default function SiteDetail({ id, tab }: { id: number; tab: string }) {
  const qc = useQueryClient();
  const admin = useIsAdmin();
  const canEdit = useCanEdit();
  const q = useQuery({
    queryKey: ["site", id],
    queryFn: () => api.site(id),
    refetchInterval: (query) => (query.state.data?.site.busy ? 3000 : false),
  });
  const site = q.data?.site;
  const jobs = useSiteJobs(site);
  const [jobId, setJobId] = useState<string>();
  const running = jobId ?? jobs.data?.find((j) => j.state === "running")?.id;
  const last = jobs.data?.[0];

  const refresh = (j: Job) => {
    void qc.invalidateQueries({ queryKey: ["site", id] });
    void qc.invalidateQueries({ queryKey: ["sites"] });
    void qc.invalidateQueries({ queryKey: ["jobs"] });
    if (j.kind === "site.delete" && j.state === "succeeded") navigate("/sites");
  };

  // The way back to the list is on the title line (App.tsx).
  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!site) return <p className="text-sm text-ink-muted">Loading…</p>;
  const scheme = site.ssl_state === "active" ? "https" : "http";

  return (
    <div className="space-y-6">
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="truncate text-xl font-semibold">{site.display_domain}</h2>
              {siteStateBadge(site)}
              {sslBadge(site)}
              {site.staging_of ? <Badge tone="warn">Staging copy</Badge> : null}
            </div>
            <div className="mt-1 text-sm text-ink-muted">
              {siteKindLabel(site)} · created {formatDateTime(site.created_at)}
            </div>
          </div>
          <a
            href={`${scheme}://${canonical(site)}/`}
            target="_blank"
            rel="noreferrer noopener"
            className="inline-flex h-10 items-center gap-2 rounded-control border border-line bg-surface-raised px-4 text-sm font-medium hover:border-line-strong"
          >
            Visit site <ExternalLink size={14} aria-hidden />
          </a>
        </div>
        <div className="mt-5 grid gap-3 md:grid-cols-2">
          <Tile>
            <div className="flex items-center gap-2 text-xs text-ink-muted">
              <FolderOpen size={14} aria-hidden /> {site.app ? "App folder" : "Files folder"}
            </div>
            <div className="mt-1 break-all font-mono text-sm">
              {site.app ? site.doc_root.replace(/\/public$/, "/app") : site.doc_root}
            </div>
          </Tile>
          <Tile>
            <div className="text-xs text-ink-muted">System user</div>
            <div className="mt-1 font-mono text-sm">{site.system_user}</div>
          </Tile>
        </div>
      </Card>

      {running && (
        <Card title={jobs.data?.find((j) => j.id === running)?.title ?? "Working…"}>
          <JobProgress
            key={running}
            jobId={running}
            onFinished={(j) => {
              setJobId(undefined);
              refresh(j);
            }}
          />
        </Card>
      )}
      {!running && site.state === "error" && last && last.state !== "succeeded" && (
        <Card title="The last change did not complete">
          <JobProgress key={last.id} jobId={last.id} />
        </Card>
      )}

      {site.state !== "deleting" && (
        <>
          <Tabs
            label="Site sections"
            tabs={siteTabs.filter((t) => (t.id !== "app" || site.app) && (t.id !== "wordpress" || site.kind === "php"))}
            current={tab}
            onSelect={(t) => navigate(t === "overview" ? `/sites/${site.id}` : `/sites/${site.id}/${t}`)}
          />
          {tab === "overview" && (
            <>
              <HTTPS site={site} onJob={setJobId} readOnly={!canEdit} />
              {canEdit && (
                <Settings key={`${site.php}-${site.www}-${site.aliases.join()}`} site={site} onJob={setJobId} />
              )}
              {canEdit && site.kind === "php" && site.php_settings && (
                <PHPLimits key={JSON.stringify(site.php_settings)} site={site} onJob={setJobId} />
              )}
              {canEdit && <Configuration site={site} onJob={setJobId} />}
              {admin && (site.state === "active" || site.state === "error") && <Staging site={site} onJob={setJobId} />}
              <History jobs={jobs.data ?? []} />
              {admin && <DeleteSite site={site} onJob={setJobId} />}
            </>
          )}
          {tab !== "overview" && site.state !== "active" && site.state !== "error" && (
            <Alert tone="info">The site is still being set up.</Alert>
          )}
          {tab === "app" && site.app && (site.state === "active" || site.state === "error") && (
            <AppTab site={site} onJob={setJobId} />
          )}
          {tab === "wordpress" && site.kind === "php" && (site.state === "active" || site.state === "error") && (
            <WordPress site={site} />
          )}
          {tab === "stats" && (site.state === "active" || site.state === "error") && <Stats site={site} />}
          {tab === "usage" && (site.state === "active" || site.state === "error") && <Usage site={site} />}
          {tab === "files" && (site.state === "active" || site.state === "error") && <Files site={site} />}
          {tab === "databases" && (site.state === "active" || site.state === "error") && <Databases site={site} />}
          {tab === "redirects" && (site.state === "active" || site.state === "error") && (
            <Redirects key={JSON.stringify(site.redirects)} site={site} onJob={setJobId} />
          )}
          {tab === "cron" && (site.state === "active" || site.state === "error") && <Cron site={site} />}
          {tab === "access" && (site.state === "active" || site.state === "error") && <Access site={site} />}
          {tab === "terminal" && (site.state === "active" || site.state === "error") && <TerminalTab site={site} />}
          {tab === "backups" && (site.state === "active" || site.state === "error") && <SiteBackups site={site} />}
        </>
      )}
    </div>
  );
}
