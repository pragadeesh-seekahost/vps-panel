import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import {
  ArrowUpCircle,
  CheckCircle2,
  ExternalLink,
  KeyRound,
  Lock,
  Package,
  Palette,
  ShieldCheck,
  Trash2,
  Wrench,
} from "lucide-react";
import { api, ChecksumReport, errorMessage, Job, Site, WPIntegrity, WPItem, WPStatus } from "../../api";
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
  Select,
  Tile,
} from "../../components/ui";
import { navigate } from "../../router";
import { useCanEdit, useMe } from "../../session";

const locales = [
  { value: "en_US", label: "English (US)" },
  { value: "en_GB", label: "English (UK)" },
  { value: "de_DE", label: "Deutsch" },
  { value: "fr_FR", label: "Français" },
  { value: "es_ES", label: "Español" },
  { value: "it_IT", label: "Italiano" },
  { value: "nl_NL", label: "Nederlands" },
  { value: "pt_BR", label: "Português (Brasil)" },
  { value: "pl_PL", label: "Polski" },
  { value: "tr_TR", label: "Türkçe" },
  { value: "ru_RU", label: "Русский" },
  { value: "hi_IN", label: "हिन्दी" },
  { value: "ta_IN", label: "தமிழ்" },
  { value: "ja", label: "日本語" },
  { value: "zh_CN", label: "简体中文" },
  { value: "ar", label: "العربية" },
];

type Shown = { title: string; items: { label: string; value: string; secret?: boolean }[] };

function InstallForm({
  site,
  status,
  onStarted,
}: {
  site: Site;
  status: WPStatus;
  onStarted: (job: Job, shown: Shown) => void;
}) {
  const me = useMe();
  const [title, setTitle] = useState(site.display_domain);
  const [user, setUser] = useState("");
  const [email, setEmail] = useState(me.user.email);
  const [locale, setLocale] = useState("en_US");
  const [replace, setReplace] = useState(false);
  const files = status.public_files ?? [];
  const install = useMutation({
    mutationFn: () => api.installWordPress(site.id, { title, admin_user: user, admin_email: email, locale, replace }),
    onSuccess: (r) =>
      onStarted(r.job, {
        title: "WordPress admin sign-in",
        items: [
          {
            label: "Admin address",
            value: `${site.ssl_state === "active" ? "https" : "http"}://${site.www === "www" ? "www." : ""}${site.display_domain}/wp-admin`,
          },
          { label: "Username", value: r.admin_user },
          { label: "Password", value: r.admin_password, secret: true },
        ],
      }),
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    install.mutate();
  };
  if (site.kind !== "php") return <Alert tone="info">WordPress needs a PHP site. This is a static site.</Alert>;
  if (!status.mariadb) {
    return (
      <Card>
        <EmptyState icon={<Package size={22} aria-hidden />} title="WordPress needs MariaDB">
          <p>Install the MariaDB database on the Websites page first.</p>
          <div className="mt-4">
            <Button onClick={() => navigate("/sites")}>Go to Websites</Button>
          </div>
        </EmptyState>
      </Card>
    );
  }
  return (
    <Card
      title="Install WordPress"
      info="A fresh, secure WordPress in about a minute: its own database, verified files, unique security keys and scheduled tasks run by the server."
    >
      <form onSubmit={submit} className="space-y-5">
        <div className="grid gap-5 md:grid-cols-2">
          <Field label="Site title" value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} required />
          <Select label="Language" value={locale} onChange={setLocale} options={locales} />
          <Field
            label="Admin username"
            value={user}
            onChange={(e) => setUser(e.target.value)}
            placeholder="e.g. pragadeesh"
            autoComplete="off"
            required
            hint="Avoid “admin”: it is the first name attackers try."
          />
          <Field
            label="Admin email"
            type="email"
            value={email}
            onChange={(e) => setEmail(e.target.value)}
            required
            hint="For password resets and WordPress notices."
          />
        </div>
        <p className="text-sm text-ink-muted">
          A strong admin password is generated for you and shown once when the installation starts.
        </p>
        {files.length > 0 && (
          <div className="space-y-3 rounded-control border border-warn/30 bg-warn/10 p-4">
            <p className="text-sm">
              The public folder already has files: <span className="font-mono">{files.slice(0, 5).join(", ")}</span>
              {files.length > 5 && ` and ${files.length - 5} more`}.
            </p>
            <Checkbox label="Replace existing files (they are deleted)" checked={replace} onChange={setReplace} />
          </div>
        )}
        {site.ssl_state !== "active" && (
          <Alert tone="info">
            This site has no HTTPS certificate yet. WordPress will use http:// now and switch to https:// automatically
            when you get a certificate.
          </Alert>
        )}
        {install.isError && <Alert>{errorMessage(install.error)}</Alert>}
        <Button
          type="submit"
          disabled={install.isPending || !title || !user || !email || (files.length > 0 && !replace)}
        >
          <Package size={16} aria-hidden /> Install WordPress
        </Button>
      </form>
    </Card>
  );
}

function ItemTable({
  items,
  kind,
  canEdit,
  onUpdate,
  busy,
}: {
  items: WPItem[];
  kind: "plugin" | "theme";
  canEdit: boolean;
  onUpdate: (names: string[]) => void;
  busy: boolean;
}) {
  const updates = items.filter((i) => i.update === "available");
  return (
    <>
      {items.length === 0 ? (
        <p className="text-sm text-ink-muted">No {kind}s installed.</p>
      ) : (
        <ul className="divide-y divide-line">
          {items.map((i) => (
            <li key={i.name} className="flex flex-wrap items-center justify-between gap-3 py-3">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2 text-sm font-medium">
                  <span className="truncate">{i.title || i.name}</span>
                  {i.status === "active" || i.status === "active-network" ? (
                    <Badge tone="good">Active</Badge>
                  ) : i.status === "must-use" ? (
                    <Badge>Must-use</Badge>
                  ) : (
                    <Badge>Inactive</Badge>
                  )}
                  {i.update === "available" && <Badge tone="warn">Update to {i.update_version}</Badge>}
                </div>
                <div className="text-xs text-ink-muted">
                  {i.name} · version {i.version || "—"}
                  {kind === "plugin" && i.auto_update === "on" && " · updates automatically"}
                </div>
              </div>
              {canEdit && i.update === "available" && (
                <Button size="sm" variant="secondary" disabled={busy} onClick={() => onUpdate([i.name])}>
                  <ArrowUpCircle size={14} aria-hidden /> Update
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {canEdit && updates.length > 1 && (
        <div className="mt-3">
          <Button size="sm" disabled={busy} onClick={() => onUpdate(["*"])}>
            Update all {kind}s ({updates.length})
          </Button>
        </div>
      )}
    </>
  );
}

function Manage({ site, status, onJob }: { site: Site; status: WPStatus; onJob: (job: Job) => void }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const [shown, setShown] = useState<Shown>();
  const [integrity, setIntegrity] = useState<WPIntegrity>();
  const [dialog, setDialog] = useState<"uninstall" | "reset">();
  const [confirm, setConfirm] = useState("");
  const refresh = () => void qc.invalidateQueries({ queryKey: ["wordpress", site.id] });

  const update = useMutation({
    mutationFn: (b: Parameters<typeof api.updateWordPress>[1]) => api.updateWordPress(site.id, b),
    onSuccess: (r) => onJob(r.job),
  });
  const login = useMutation({
    mutationFn: async () => {
      // Open the tab now (inside the click) so pop-up blockers allow it.
      const tab = window.open("about:blank", "_blank");
      try {
        const r = await api.wordpressLogin(site.id);
        if (tab) {
          tab.opener = null;
          tab.location.href = r.url;
        } else {
          window.location.href = r.url;
        }
      } catch (e) {
        tab?.close();
        throw e;
      }
    },
  });
  const reset = useMutation({
    mutationFn: () => api.resetWordPressPassword(site.id),
    onSuccess: (r) => {
      setShown({
        title: "New WordPress admin password",
        items: [
          { label: "Username", value: r.user },
          { label: "Password", value: r.password, secret: true },
        ],
      });
      setDialog(undefined);
    },
  });
  const verify = useMutation({ mutationFn: () => api.verifyWordPress(site.id), onSuccess: setIntegrity });
  // The switches flip at once; the server's answer follows in the background
  // and a failure puts them back.
  const settings = useMutation({
    mutationFn: (b: Parameters<typeof api.wordpressSettings>[1]) => api.wordpressSettings(site.id, b),
    onMutate: async (b) => {
      const key = ["wordpress", site.id];
      await qc.cancelQueries({ queryKey: key });
      const before = qc.getQueryData<WPStatus>(key);
      qc.setQueryData<WPStatus>(
        key,
        (s) =>
          s && {
            ...s,
            maintenance: b.maintenance ?? s.maintenance,
            plugins:
              b.plugin_auto_updates === undefined
                ? s.plugins
                : s.plugins.map((p) =>
                    p.status === "must-use" ? p : { ...p, auto_update: b.plugin_auto_updates ? "on" : "off" },
                  ),
          },
      );
      return { before };
    },
    onError: (_e, _b, ctx) => ctx?.before && qc.setQueryData(["wordpress", site.id], ctx.before),
    onSettled: refresh,
  });
  const uninstall = useMutation({
    mutationFn: () => api.uninstallWordPress(site.id, confirm),
    onSuccess: (r) => {
      setDialog(undefined);
      onJob(r.job);
    },
  });

  const autoOn =
    status.plugins.length > 0 &&
    status.plugins.filter((p) => p.status !== "must-use").every((p) => p.auto_update === "on");
  const httpOnly = site.ssl_state === "active" && status.url?.startsWith("http://");
  const actionError = login.error ?? verify.error ?? settings.error ?? update.error;

  return (
    <div className="space-y-6">
      {shown && <Secrets title={shown.title} items={shown.items} onDismiss={() => setShown(undefined)} />}
      <Card>
        <div className="flex flex-wrap items-start justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="text-lg font-semibold">WordPress {status.version}</h2>
              {status.core_update ? (
                <Badge tone="warn">Version {status.core_update} available</Badge>
              ) : (
                <Badge tone="good">Up to date</Badge>
              )}
              {status.maintenance && <Badge tone="warn">Maintenance mode</Badge>}
              {!status.managed && <Badge>Installed outside the panel</Badge>}
            </div>
            {status.url && (
              <a
                href={status.url}
                target="_blank"
                rel="noreferrer noopener"
                className="mt-1 inline-flex items-center gap-1 text-sm text-ink-muted hover:text-ink"
              >
                {status.url} <ExternalLink size={12} aria-hidden />
              </a>
            )}
          </div>
          {canEdit && (
            <div className="flex flex-wrap gap-2">
              <Button disabled={login.isPending} onClick={() => login.mutate()}>
                <ExternalLink size={16} aria-hidden /> Open wp-admin
              </Button>
              {status.core_update && (
                <Button variant="secondary" disabled={update.isPending} onClick={() => update.mutate({ core: true })}>
                  <ArrowUpCircle size={16} aria-hidden /> Update WordPress
                </Button>
              )}
            </div>
          )}
        </div>
        {actionError && (
          <div className="mt-4">
            <Alert>{errorMessage(actionError)}</Alert>
          </div>
        )}
        {httpOnly && canEdit && (
          <div className="mt-4 flex flex-wrap items-center justify-between gap-3 rounded-control border border-accent/30 bg-accent/10 px-4 py-3 text-sm">
            <span>The site has a certificate but WordPress still uses http:// addresses.</span>
            <Button size="sm" disabled={settings.isPending} onClick={() => settings.mutate({ https: true })}>
              <Lock size={14} aria-hidden /> Switch WordPress to HTTPS
            </Button>
          </div>
        )}
        {canEdit && (
          <div className="mt-5 grid gap-3 md:grid-cols-2">
            <Tile>
              <Checkbox
                label="Maintenance mode (visitors see “briefly unavailable”)"
                checked={status.maintenance}
                onChange={(v) => !settings.isPending && settings.mutate({ maintenance: v })}
              />
            </Tile>
            <Tile>
              <Checkbox
                label="Update plugins automatically"
                checked={autoOn}
                onChange={(v) => !settings.isPending && settings.mutate({ plugin_auto_updates: v })}
              />
            </Tile>
          </div>
        )}
        <p className="mt-3 text-xs text-ink-faint">
          Security and minor WordPress releases install automatically. Theme and plugin file editing in wp-admin is
          switched off.
        </p>
      </Card>

      <Card
        title="Security check"
        info="Compares every WordPress and plugin file with the official versions, to spot changed or injected code."
        actions={
          canEdit && (
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" disabled={verify.isPending} onClick={() => verify.mutate()}>
                <ShieldCheck size={16} aria-hidden /> {verify.isPending ? "Checking…" : "Check files"}
              </Button>
              <Button variant="secondary" onClick={() => setDialog("reset")}>
                <KeyRound size={16} aria-hidden /> New admin password
              </Button>
            </div>
          )
        }
      >
        {!integrity && (
          <p className="text-sm text-ink-muted">Run a check after an update or if the site behaves strangely.</p>
        )}
        {integrity && (
          <div className="space-y-3">
            <IntegrityRow label="WordPress core" report={integrity.core} />
            <IntegrityRow label="Plugins" report={integrity.plugins} />
          </div>
        )}
      </Card>

      {status.list_error && (
        <Alert>WordPress did not answer as expected, so the lists below may be incomplete: {status.list_error}</Alert>
      )}
      <Card
        title="Plugins"
        description={`${status.plugins.length} installed`}
        actions={<Wrench size={18} className="text-ink-faint" aria-hidden />}
      >
        <ItemTable
          items={status.plugins}
          kind="plugin"
          canEdit={canEdit}
          busy={update.isPending}
          onUpdate={(names) => update.mutate({ plugins: names })}
        />
      </Card>
      <Card
        title="Themes"
        description={`${status.themes.length} installed`}
        actions={<Palette size={18} className="text-ink-faint" aria-hidden />}
      >
        <ItemTable
          items={status.themes}
          kind="theme"
          canEdit={canEdit}
          busy={update.isPending}
          onUpdate={(names) => update.mutate({ themes: names })}
        />
      </Card>

      {canEdit && status.managed && (
        <Card
          title="Remove WordPress"
          info="Deletes WordPress files, uploads, its database and its scheduled task. The site itself stays."
        >
          <Button variant="danger" onClick={() => setDialog("uninstall")}>
            <Trash2 size={16} aria-hidden /> Remove WordPress…
          </Button>
        </Card>
      )}

      {dialog === "reset" && (
        <Modal
          title="New admin password?"
          description="The administrator's current password stops working. Sessions already signed in stay open."
          onClose={() => setDialog(undefined)}
        >
          {reset.isError && <Alert>{errorMessage(reset.error)}</Alert>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={() => setDialog(undefined)}>
              Cancel
            </Button>
            <Button disabled={reset.isPending} onClick={() => reset.mutate()}>
              Create new password
            </Button>
          </div>
        </Modal>
      )}
      {dialog === "uninstall" && (
        <Modal
          title="Remove WordPress?"
          description="All posts, pages, uploads, plugins and the database are deleted. Export the database first if you may need it."
          onClose={() => setDialog(undefined)}
        >
          <div className="space-y-4">
            <Field
              label={`Type ${site.display_domain} to confirm`}
              value={confirm}
              onChange={(e) => setConfirm(e.target.value)}
              autoComplete="off"
              autoFocus
            />
            {uninstall.isError && <Alert>{errorMessage(uninstall.error)}</Alert>}
            <div className="flex justify-end gap-2">
              <Button variant="ghost" onClick={() => setDialog(undefined)}>
                Cancel
              </Button>
              <Button
                variant="danger"
                disabled={uninstall.isPending || confirm.trim().toLowerCase() !== site.display_domain.toLowerCase()}
                onClick={() => uninstall.mutate()}
              >
                Remove WordPress
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  );
}

function FileList({ title, files, tone }: { title: string; files: string[]; tone: "bad" | "muted" }) {
  if (files.length === 0) return null;
  return (
    <div className="mt-2">
      <div className={`text-xs font-medium ${tone === "bad" ? "text-bad" : "text-ink-muted"}`}>
        {title} ({files.length})
      </div>
      <ul className="mt-1 max-h-40 overflow-auto font-mono text-xs text-ink-muted">
        {files.slice(0, 200).map((f) => (
          <li key={f} className="truncate">
            {f}
          </li>
        ))}
      </ul>
    </div>
  );
}

function IntegrityRow({ label, report }: { label: string; report: ChecksumReport }) {
  const ok = report.ok;
  const message = !ok
    ? report.detail && report.changed.length + report.missing.length === 0
      ? report.detail
      : "some official files were changed or are missing; this can mean the site was hacked"
    : report.extra.length > 0
      ? "all official files match"
      : "all files match the official versions";
  return (
    <div className={`rounded-control border px-4 py-3 ${ok ? "border-good/30 bg-good/5" : "border-bad/30 bg-bad/10"}`}>
      <div className="flex items-center gap-2 text-sm font-medium">
        {ok ? (
          <CheckCircle2 size={16} className="text-good" aria-hidden />
        ) : (
          <ShieldCheck size={16} className="text-bad" aria-hidden />
        )}
        {label}: {message}
      </div>
      <FileList title="Changed" files={report.changed} tone="bad" />
      <FileList title="Missing" files={report.missing} tone="bad" />
      <FileList
        title="Not on the official list (check these if you did not add them)"
        files={report.extra}
        tone="muted"
      />
      {ok && report.detail && <p className="mt-2 text-xs text-ink-muted">{report.detail}</p>}
    </div>
  );
}

export default function WordPress({ site }: { site: Site }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["wordpress", site.id], queryFn: () => api.wordpress(site.id), staleTime: 30_000 });
  const jobs = useQuery({
    queryKey: ["jobs", site.slug],
    queryFn: () => api.jobs(100),
    select: (d) => d.jobs.filter((j) => j.target === `site:${site.slug}` && j.kind.startsWith("wordpress.")),
  });
  const [job, setJob] = useState<Job>();
  const [shown, setShown] = useState<Shown>();
  const running = job ?? jobs.data?.find((j) => j.state === "running");

  const done = () => {
    setJob(undefined);
    void qc.invalidateQueries({ queryKey: ["wordpress", site.id] });
    void qc.invalidateQueries({ queryKey: ["jobs"] });
    void qc.invalidateQueries({ queryKey: ["cron", site.id] });
    void qc.invalidateQueries({ queryKey: ["databases", site.id] });
  };

  return (
    <div className="space-y-6">
      {shown && <Secrets title={shown.title} items={shown.items} onDismiss={() => setShown(undefined)} />}
      {running && (
        <Card title={running.title}>
          <JobProgress key={running.id} jobId={running.id} onFinished={done} />
        </Card>
      )}
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {!q.data && !q.isError && (
        <Card>
          <p className="text-sm text-ink-muted">Checking WordPress…</p>
        </Card>
      )}
      {q.data && !running && !q.data.installed && (
        <InstallForm
          site={site}
          status={q.data}
          onStarted={(j, s) => {
            setJob(j);
            setShown(s);
          }}
        />
      )}
      {q.data && q.data.installed && !running && <Manage site={site} status={q.data} onJob={setJob} />}
    </div>
  );
}
