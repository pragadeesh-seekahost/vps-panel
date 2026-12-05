import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useEffect, useState } from "react";
import {
  ArchiveRestore,
  CalendarClock,
  Cloud,
  Copy,
  HardDrive,
  KeyRound,
  Pause,
  Pencil,
  Play,
  Plus,
  Server,
  Trash2,
} from "lucide-react";
import {
  api,
  BackupDestination,
  BackupPlan,
  BackupPlanInput,
  BackupRun,
  BackupSnapshot,
  DestinationInput,
  DestinationKind,
  errorMessage,
  Job,
} from "../../api";
import JobProgress from "../../components/JobProgress";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  EmptyState,
  Field,
  IconButton,
  Modal,
  Secrets,
  Segmented,
  Select,
  Tabs,
  Tile,
} from "../../components/ui";
import { formatBytes, formatDateTime, timeAgo, timeUntil } from "../../format";
import { navigate } from "../../router";
import RestoreDialog from "./RestoreDialog";

export const backupTabs = [
  { id: "plans", label: "Plans", icon: <CalendarClock size={16} aria-hidden /> },
  { id: "snapshots", label: "Snapshots", icon: <ArchiveRestore size={16} aria-hidden /> },
  { id: "destinations", label: "Destinations", icon: <HardDrive size={16} aria-hidden /> },
];

const weekdays = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const hourLabel = (h: number) => `${String(h).padStart(2, "0")}:00`;
const kindIcon = { local: Server, s3: Cloud, sftp: KeyRound };
const kindLabel = { local: "Folder on this server", s3: "S3-compatible storage", sftp: "SFTP server" };

function runBadge(r: BackupRun) {
  switch (r.state) {
    case "running":
      return <Badge tone="accent">Running</Badge>;
    case "done":
      return <Badge tone="good">Done</Badge>;
    case "partial":
      return <Badge tone="warn">Partly failed</Badge>;
    default:
      return <Badge tone="bad">Failed</Badge>;
  }
}

const lastRunText: Record<BackupRun["state"], string> = {
  running: "Backing up now",
  done: "Last backup finished",
  partial: "Last backup partly failed",
  failed: "Last backup failed",
};
const lastRunDot: Record<BackupRun["state"], string> = {
  running: "bg-accent animate-pulse",
  done: "bg-good",
  partial: "bg-warn",
  failed: "bg-bad",
};

/** PlanCard shows one backup plan: when it runs, what it keeps, how it went. */
function PlanCard({
  plan: p,
  tz,
  sites,
  busy,
  toggling,
  onRun,
  onEdit,
  onToggle,
  onDelete,
}: {
  plan: BackupPlan;
  tz: string;
  sites: string;
  busy: boolean;
  toggling: boolean;
  onRun: () => void;
  onEdit: () => void;
  onToggle: () => void;
  onDelete: () => void;
}) {
  const keeps = [
    { n: p.keep_daily, label: "daily" },
    { n: p.keep_weekly, label: "weekly" },
    { n: p.keep_monthly, label: "monthly" },
  ].filter((k) => k.n > 0);
  return (
    <article className="flex min-w-0 flex-col rounded-tile border border-white bg-white/90 p-5 shadow-card">
      <header className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <h3 className="truncate text-lg font-semibold tracking-[-0.01em] text-ink">{p.name}</h3>
          <p className="mt-0.5 truncate text-sm text-ink-muted">
            {sites}
            {p.include_system && " and the panel's settings"}
          </p>
        </div>
        <button
          type="button"
          aria-pressed={p.enabled}
          disabled={toggling}
          onClick={onToggle}
          title={p.enabled ? "Pause this plan" : "Turn this plan back on"}
          className={`inline-flex h-8 shrink-0 items-center gap-2 rounded-pill pl-1 pr-3 text-xs font-medium transition-colors disabled:opacity-50 ${
            p.enabled ? "bg-accent-soft text-accent-strong" : "bg-surface-sunken text-ink-muted"
          }`}
        >
          <span
            className={`flex h-6 w-6 items-center justify-center rounded-pill ${p.enabled ? "bg-accent text-white" : "bg-white text-ink-faint"}`}
          >
            {p.enabled ? <Play size={11} fill="currentColor" aria-hidden /> : <Pause size={11} aria-hidden />}
          </span>
          {p.enabled ? "On" : "Paused"}
        </button>
      </header>

      <div className="mt-6 grid grid-cols-[auto_1fr] items-end gap-x-8 gap-y-1">
        <div className="text-4xl font-light tabular-nums leading-none text-ink">{hourLabel(p.hour)}</div>
        <div className="text-right">
          <div className="text-xs text-ink-faint">Next run</div>
          <div className="text-sm font-medium text-ink">
            {p.enabled && p.next_run ? timeUntil(p.next_run) : "Paused"}
          </div>
        </div>
        <div className="text-sm text-ink-muted">
          {p.frequency === "daily" ? "Every day" : `Every ${weekdays[p.weekday]}`}, {tz}
        </div>
        <div className="text-right text-xs text-ink-faint">
          {p.enabled && p.next_run ? formatDateTime(p.next_run) : ""}
        </div>
      </div>

      <div className="mt-5 flex flex-wrap items-center gap-2">
        <span className="mr-1 text-xs text-ink-faint">Keeps</span>
        {keeps.map((k) => (
          <span
            key={k.label}
            className="inline-flex items-baseline gap-1 rounded-pill bg-surface-sunken px-3 py-1 text-xs text-ink-muted"
          >
            <span className="text-sm font-semibold tabular-nums text-ink">{k.n}</span> {k.label}
          </span>
        ))}
        <span className="ml-auto inline-flex items-center gap-1.5 text-xs text-ink-muted">
          <Server size={13} aria-hidden /> {p.destination}
        </span>
      </div>

      <div className="mt-5 flex items-center gap-2.5 rounded-control bg-surface-sunken px-3.5 py-2.5 text-sm">
        {p.last_run ? (
          <>
            <span className={`h-2 w-2 shrink-0 rounded-pill ${lastRunDot[p.last_run.state]}`} aria-hidden />
            <span className="text-ink">{lastRunText[p.last_run.state]}</span>
            <span className="ml-auto text-xs text-ink-muted">{timeAgo(p.last_run.started_at)}</span>
          </>
        ) : (
          <>
            <span className="h-2 w-2 shrink-0 rounded-pill bg-line-strong" aria-hidden />
            <span className="text-ink-muted">No backup yet</span>
          </>
        )}
      </div>

      <footer className="mt-5 flex items-center gap-2">
        <Button size="sm" disabled={busy} onClick={onRun}>
          <Play size={13} fill="currentColor" aria-hidden /> Run now
        </Button>
        <div className="ml-auto flex gap-1.5">
          <IconButton label="Edit plan" className="h-9 w-9" onClick={onEdit}>
            <Pencil size={15} aria-hidden />
          </IconButton>
          <IconButton label="Delete plan" className="h-9 w-9 hover:!text-bad" onClick={onDelete}>
            <Trash2 size={15} aria-hidden />
          </IconButton>
        </div>
      </footer>
    </article>
  );
}

function useBackups() {
  return useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    refetchInterval: (q) => (q.state.data?.runs.some((r) => r.state === "running") ? 4000 : false),
  });
}

// ---------------------------------------------------------------- plans

function PlanForm({
  plan,
  destinations,
  timeZone,
  onClose,
  onSaved,
}: {
  plan?: BackupPlan;
  destinations: BackupDestination[];
  timeZone: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const sites = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const [p, setP] = useState<BackupPlanInput>(
    plan ?? {
      name: "Nightly backup",
      destination_id: destinations[0]?.id ?? 0,
      all_sites: true,
      site_ids: [],
      include_system: true,
      frequency: "daily",
      weekday: 0,
      hour: 3,
      keep_daily: 7,
      keep_weekly: 4,
      keep_monthly: 6,
      enabled: true,
    },
  );
  const save = useMutation({
    mutationFn: () => (plan ? api.updateBackupPlan(plan.id, p) : api.createBackupPlan(p)),
    onSuccess: () => {
      onSaved();
      onClose();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const num = (v: string) => Math.max(0, Math.min(365, Number(v) || 0));
  return (
    <Modal title={plan ? "Edit backup plan" : "New backup plan"} onClose={onClose} wide>
      <form onSubmit={submit} className="space-y-5">
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" value={p.name} onChange={(e) => setP({ ...p, name: e.target.value })} required />
          <Select
            label="Destination"
            value={String(p.destination_id)}
            onChange={(v) => setP({ ...p, destination_id: Number(v) })}
            options={destinations.map((d) => ({ value: String(d.id), label: d.name }))}
          />
        </div>
        <div className="space-y-2">
          <div className="text-sm font-medium">What to back up</div>
          <Segmented
            label="Websites"
            value={p.all_sites ? "all" : "some"}
            onChange={(v) => setP({ ...p, all_sites: v === "all" })}
            options={[
              { value: "all", label: "Every website" },
              { value: "some", label: "Chosen websites" },
            ]}
          />
          {!p.all_sites && (
            <div className="grid gap-2 rounded-control border border-line bg-surface-sunken p-3 sm:grid-cols-2">
              {(sites.data?.sites ?? []).map((s) => (
                <Checkbox
                  key={s.id}
                  label={s.display_domain}
                  checked={p.site_ids.includes(s.id)}
                  onChange={(v) =>
                    setP({ ...p, site_ids: v ? [...p.site_ids, s.id] : p.site_ids.filter((x) => x !== s.id) })
                  }
                />
              ))}
              {sites.data?.sites.length === 0 && <p className="text-sm text-ink-muted">No websites yet.</p>}
            </div>
          )}
          <p className="text-xs text-ink-faint">
            Websites include their files and databases. New websites are included automatically with “Every website”.
          </p>
          <Checkbox
            label="Also back up the panel's own settings (users, sites, certificates)"
            checked={p.include_system}
            onChange={(v) => setP({ ...p, include_system: v })}
          />
        </div>
        <div className="grid gap-4 sm:grid-cols-3">
          <Select
            label="How often"
            value={p.frequency}
            onChange={(v) => setP({ ...p, frequency: v as BackupPlanInput["frequency"] })}
            options={[
              { value: "daily", label: "Every day" },
              { value: "weekly", label: "Once a week" },
            ]}
          />
          {p.frequency === "weekly" && (
            <Select
              label="Day"
              value={String(p.weekday)}
              onChange={(v) => setP({ ...p, weekday: Number(v) })}
              options={weekdays.map((d, i) => ({ value: String(i), label: d }))}
            />
          )}
          <Select
            label={`Time (${timeZone}, the server's time)`}
            value={String(p.hour)}
            onChange={(v) => setP({ ...p, hour: Number(v) })}
            options={Array.from({ length: 24 }, (_, h) => ({ value: String(h), label: hourLabel(h) }))}
          />
        </div>
        <div>
          <div className="text-sm font-medium">Keep</div>
          <p className="mb-2 text-xs text-ink-faint">
            The newest backup of each day, week and month is kept this many times; older ones are removed.
          </p>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field
              label="Daily"
              type="number"
              min={0}
              max={365}
              value={p.keep_daily}
              onChange={(e) => setP({ ...p, keep_daily: num(e.target.value) })}
            />
            <Field
              label="Weekly"
              type="number"
              min={0}
              max={365}
              value={p.keep_weekly}
              onChange={(e) => setP({ ...p, keep_weekly: num(e.target.value) })}
            />
            <Field
              label="Monthly"
              type="number"
              min={0}
              max={365}
              value={p.keep_monthly}
              onChange={(e) => setP({ ...p, keep_monthly: num(e.target.value) })}
            />
          </div>
        </div>
        <Checkbox label="Run on schedule" checked={p.enabled} onChange={(v) => setP({ ...p, enabled: v })} />
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={save.isPending}>
            {save.isPending ? "Saving…" : plan ? "Save plan" : "Create plan"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function Plans() {
  const qc = useQueryClient();
  const q = useBackups();
  const sites = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const [editing, setEditing] = useState<BackupPlan | "new">();
  const [deleting, setDeleting] = useState<BackupPlan>();
  const [job, setJob] = useState<Job>();
  const [showJob, setShowJob] = useState<string>();
  const refresh = () => void qc.invalidateQueries({ queryKey: ["backups"] });
  const run = useMutation({ mutationFn: api.runBackupPlan, onSuccess: (r) => setJob(r.job), onSettled: refresh });
  const toggle = useMutation({
    mutationFn: (p: BackupPlan) => api.updateBackupPlan(p.id, { ...p, enabled: !p.enabled }),
    onSettled: refresh,
  });
  const del = useMutation({
    mutationFn: (id: number) => api.deleteBackupPlan(id),
    onSuccess: () => setDeleting(undefined),
    onSettled: refresh,
  });

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!q.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  const { destinations, plans, runs, time_zone: tz } = q.data;
  const running = runs.find((r) => r.state === "running");
  const siteName = (id: number) => sites.data?.sites.find((s) => s.id === id)?.display_domain ?? `site ${id}`;

  if (destinations.length === 0) {
    return (
      <Card>
        <EmptyState icon={<ArchiveRestore size={22} aria-hidden />} title="Choose where backups go">
          Backups can stay on this server, or better, go to separate storage (an S3-compatible bucket or an SFTP server)
          so they survive if this server is lost.
          <div className="mt-4">
            <Button onClick={() => navigate("/backups/destinations")}>
              <Plus size={16} aria-hidden /> Add a destination
            </Button>
          </div>
        </EmptyState>
      </Card>
    );
  }

  return (
    <div className="space-y-6">
      {(job || running?.job_id) && (
        <Card
          title={job?.title ?? running?.title}
          actions={
            job && (
              <Button variant="ghost" size="sm" onClick={() => setJob(undefined)}>
                Close
              </Button>
            )
          }
        >
          <JobProgress key={job?.id ?? running?.job_id} jobId={(job?.id ?? running?.job_id)!} onFinished={refresh} />
        </Card>
      )}
      {run.isError && <Alert>{errorMessage(run.error)}</Alert>}
      <Card
        title="Backup plans"
        info="Plans back up on a schedule and remove old backups by their retention."
        actions={
          <Button onClick={() => setEditing("new")}>
            <Plus size={16} aria-hidden /> New plan
          </Button>
        }
        padded={plans.length > 0}
      >
        {plans.length === 0 ? (
          <div className="px-5 pb-5">
            <EmptyState icon={<CalendarClock size={22} aria-hidden />} title="No plan yet">
              Create a plan so backups happen on their own, every night for example.
            </EmptyState>
          </div>
        ) : (
          <div className="grid gap-4 xl:grid-cols-2">
            {plans.map((p) => (
              <PlanCard
                key={p.id}
                plan={p}
                tz={tz}
                sites={
                  p.all_sites
                    ? "Every website"
                    : p.site_ids.length
                      ? p.site_ids.map(siteName).join(", ")
                      : "No websites"
                }
                busy={run.isPending || !!running}
                toggling={toggle.isPending}
                onRun={() => run.mutate(p.id)}
                onEdit={() => setEditing(p)}
                onToggle={() => toggle.mutate(p)}
                onDelete={() => setDeleting(p)}
              />
            ))}
          </div>
        )}
      </Card>

      <Card title="Recent backups" padded={false}>
        {runs.length === 0 ? (
          <p className="px-5 pb-5 text-sm text-ink-muted">Nothing has been backed up yet.</p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[680px] text-left text-sm">
              <thead className="bg-surface-sunken text-xs font-medium text-ink-muted">
                <tr>
                  <th className="px-5 py-3 font-medium">What</th>
                  <th className="px-5 py-3 font-medium">When</th>
                  <th className="px-5 py-3 font-medium">Result</th>
                  <th className="px-5 py-3 font-medium">New data</th>
                  <th className="px-5 py-3" />
                </tr>
              </thead>
              <tbody>
                {runs.map((r) => (
                  <tr key={r.id} className="border-t border-line align-top">
                    <td className="px-5 py-3">
                      <div>{r.title}</div>
                      <div className="text-xs text-ink-faint">
                        {r.destination}
                        {r.origin === "schedule" && " · scheduled"}
                        {r.origin === "pre_restore" && " · before a restore"}
                      </div>
                    </td>
                    <td className="whitespace-nowrap px-5 py-3 text-ink-muted">{formatDateTime(r.started_at)}</td>
                    <td className="px-5 py-3">
                      {runBadge(r)}
                      {r.error && <div className="mt-1 max-w-xs text-xs text-bad">{r.error}</div>}
                    </td>
                    <td className="px-5 py-3 tabular-nums text-ink-muted">
                      {r.state === "running" ? "…" : formatBytes(r.added)}
                    </td>
                    <td className="px-5 py-3 text-right">
                      {r.job_id && (
                        <Button size="sm" variant="ghost" onClick={() => setShowJob(r.job_id)}>
                          Details
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {editing && (
        <PlanForm
          plan={editing === "new" ? undefined : editing}
          destinations={destinations}
          timeZone={tz}
          onClose={() => setEditing(undefined)}
          onSaved={refresh}
        />
      )}
      {deleting && (
        <Modal title={`Delete the plan “${deleting.name}”?`} onClose={() => setDeleting(undefined)}>
          <div className="space-y-4">
            <p className="text-sm text-ink-muted">
              The plan stops running. Backups it already made stay at {deleting.destination}.
            </p>
            {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setDeleting(undefined)}>
                Cancel
              </Button>
              <Button variant="danger" disabled={del.isPending} onClick={() => del.mutate(deleting.id)}>
                Delete plan
              </Button>
            </div>
          </div>
        </Modal>
      )}
      {showJob && (
        <Modal title="Backup details" onClose={() => setShowJob(undefined)} wide>
          <JobProgress jobId={showJob} />
        </Modal>
      )}
    </div>
  );
}

// ---------------------------------------------------------------- snapshots

function Snapshots() {
  const qc = useQueryClient();
  const q = useBackups();
  const [dest, setDest] = useState(0);
  const [restoreFrom, setRestoreFrom] = useState<BackupSnapshot>();
  const [job, setJob] = useState<Job>();
  const dests = q.data?.destinations ?? [];
  useEffect(() => {
    if (dests.length > 0 && !dests.some((d) => d.id === dest)) setDest(dests[0]!.id);
  }, [dests, dest]);
  const snaps = useQuery({
    queryKey: ["backup-snapshots", dest],
    queryFn: () => api.backupDestinationSnapshots(dest),
    enabled: dest > 0,
  });
  if (q.data && dests.length === 0) {
    return (
      <Card>
        <EmptyState icon={<ArchiveRestore size={22} aria-hidden />} title="No destination yet">
          <Button onClick={() => navigate("/backups/destinations")}>Add a destination</Button>
        </EmptyState>
      </Card>
    );
  }
  return (
    <div className="space-y-6">
      {job && (
        <Card
          title={job.title}
          actions={
            <Button variant="ghost" size="sm" onClick={() => setJob(undefined)}>
              Close
            </Button>
          }
        >
          <JobProgress
            jobId={job.id}
            onFinished={() => void qc.invalidateQueries({ queryKey: ["backup-snapshots", dest] })}
          />
        </Card>
      )}
      <Card
        title="Snapshots"
        info="Every backup kept at the destination, newest first. Restore a website from any of its snapshots."
        padded={false}
        actions={
          <div className="w-64">
            <Select
              label="Destination"
              value={String(dest)}
              onChange={(v) => setDest(Number(v))}
              options={dests.map((d) => ({ value: String(d.id), label: d.name }))}
            />
          </div>
        }
      >
        {snaps.isError && (
          <div className="px-5 pb-5">
            <Alert>{errorMessage(snaps.error)}</Alert>
          </div>
        )}
        {snaps.isLoading && <p className="px-5 pb-5 text-sm text-ink-muted">Reading the destination…</p>}
        {snaps.data && snaps.data.snapshots.length === 0 && (
          <p className="px-5 pb-5 text-sm text-ink-muted">No backups here yet.</p>
        )}
        {snaps.data && snaps.data.snapshots.length > 0 && (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] text-left text-sm">
              <thead className="bg-surface-sunken text-xs font-medium text-ink-muted">
                <tr>
                  <th className="px-5 py-3 font-medium">Of</th>
                  <th className="px-5 py-3 font-medium">Taken</th>
                  <th className="px-5 py-3 font-medium">Files</th>
                  <th className="px-5 py-3 font-medium">Size</th>
                  <th className="px-5 py-3" />
                </tr>
              </thead>
              <tbody>
                {snaps.data.snapshots.map((s) => (
                  <tr key={s.id} className="border-t border-line">
                    <td className="px-5 py-3">
                      <div className="flex flex-wrap items-center gap-2">
                        <span className="font-medium">{s.system ? "Panel settings" : s.site}</span>
                        {s.safety && <Badge tone="accent">Safety backup</Badge>}
                        {s.site_deleted && <Badge>Website deleted</Badge>}
                      </div>
                      <div className="font-mono text-xs text-ink-faint">{s.id.slice(0, 8)}</div>
                    </td>
                    <td className="whitespace-nowrap px-5 py-3 text-ink-muted">
                      {formatDateTime(s.time)}
                      <div className="text-xs text-ink-faint">{timeAgo(s.time)}</div>
                    </td>
                    <td className="px-5 py-3 tabular-nums text-ink-muted">
                      {s.files ? s.files.toLocaleString() : "—"}
                    </td>
                    <td className="px-5 py-3 tabular-nums text-ink-muted">{s.bytes ? formatBytes(s.bytes) : "—"}</td>
                    <td className="px-5 py-3 text-right">
                      {s.site_id ? (
                        <Button size="sm" variant="secondary" disabled={!!job} onClick={() => setRestoreFrom(s)}>
                          Restore…
                        </Button>
                      ) : s.system ? (
                        <span className="text-xs text-ink-faint">For disaster recovery</span>
                      ) : null}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>
      {restoreFrom?.site_id && (
        <RestoreDialog
          siteId={restoreFrom.site_id}
          destinationId={dest}
          snapshot={restoreFrom}
          onClose={() => setRestoreFrom(undefined)}
          onStarted={(j) => {
            setRestoreFrom(undefined);
            setJob(j);
          }}
        />
      )}
    </div>
  );
}

// ---------------------------------------------------------------- destinations

const emptyDest: DestinationInput = {
  name: "",
  kind: "local",
  path: "/var/backups/skpanel",
  endpoint: "",
  bucket: "",
  region: "",
  access_key: "",
  secret_key: "",
  host: "",
  port: 22,
  user: "",
  password: "",
};

function AddDestination({
  onClose,
  onCreated,
}: {
  onClose: () => void;
  onCreated: (name: string, password: string, created: boolean) => void;
}) {
  const [d, setD] = useState<DestinationInput>({ ...emptyDest, name: "This server" });
  const [existing, setExisting] = useState(false);
  const key = useQuery({ queryKey: ["backup-ssh-key"], queryFn: api.backupSSHKey, enabled: d.kind === "sftp" });
  const create = useMutation({
    mutationFn: () => api.createBackupDestination({ ...d, password: existing ? d.password : "" }),
    onSuccess: (r) => onCreated(r.destination.name, r.password, r.created),
  });
  const setKind = (k: DestinationKind) =>
    setD({
      ...emptyDest,
      kind: k,
      name: k === "local" ? "This server" : k === "s3" ? "Offsite storage" : "Backup server",
      path: k === "local" ? "/var/backups/skpanel" : k === "sftp" ? "/backups/" : "",
    });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <Modal
      title="Add a backup destination"
      description="Backups are encrypted before they leave the server; only the repository password opens them."
      onClose={onClose}
      wide
    >
      <form onSubmit={submit} className="space-y-5">
        <Segmented
          label="Destination type"
          value={d.kind}
          onChange={setKind}
          options={[
            { value: "local", label: "This server" },
            { value: "s3", label: "S3-compatible" },
            { value: "sftp", label: "SFTP server" },
          ]}
        />
        {d.kind === "local" && (
          <Alert tone="warning">
            A copy on the same server protects against mistakes and hacked websites, but not against losing the server
            or its disk. Add an offsite destination too.
          </Alert>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" value={d.name} onChange={(e) => setD({ ...d, name: e.target.value })} required />
          {d.kind === "local" && (
            <Field
              label="Folder"
              value={d.path}
              onChange={(e) => setD({ ...d, path: e.target.value })}
              hint="An absolute path, e.g. /var/backups/skpanel or a mounted disk."
              required
            />
          )}
        </div>
        {d.kind === "s3" && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label="Endpoint"
              placeholder="s3.eu-central-1.amazonaws.com"
              value={d.endpoint}
              onChange={(e) => setD({ ...d, endpoint: e.target.value })}
              hint="Amazon S3, Backblaze B2, Wasabi, Cloudflare R2, MinIO…"
              required
            />
            <Field label="Bucket" value={d.bucket} onChange={(e) => setD({ ...d, bucket: e.target.value })} required />
            <Field
              label="Access key"
              value={d.access_key}
              onChange={(e) => setD({ ...d, access_key: e.target.value })}
              autoComplete="off"
              required
            />
            <Field
              label="Secret key"
              type="password"
              value={d.secret_key}
              onChange={(e) => setD({ ...d, secret_key: e.target.value })}
              autoComplete="new-password"
              required
            />
            <Field
              label="Folder in the bucket (optional)"
              placeholder="server1"
              value={d.path}
              onChange={(e) => setD({ ...d, path: e.target.value })}
            />
            <Field
              label="Region (optional)"
              placeholder="eu-central-1"
              value={d.region}
              onChange={(e) => setD({ ...d, region: e.target.value })}
            />
          </div>
        )}
        {d.kind === "sftp" && (
          <>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field
                label="Server"
                placeholder="backup.example.com"
                value={d.host}
                onChange={(e) => setD({ ...d, host: e.target.value })}
                required
              />
              <Field
                label="Port"
                type="number"
                min={1}
                max={65535}
                value={d.port}
                onChange={(e) => setD({ ...d, port: Number(e.target.value) })}
              />
              <Field label="User" value={d.user} onChange={(e) => setD({ ...d, user: e.target.value })} required />
            </div>
            <Field
              label="Folder on the server"
              value={d.path}
              onChange={(e) => setD({ ...d, path: e.target.value })}
              hint="Absolute (/backups/server1) or relative to the user's home (server1)."
              required
            />
            <Tile className="space-y-2">
              <div className="text-sm font-medium">Allow this server's key on the SFTP server</div>
              <p className="text-xs text-ink-muted">
                Add this line to <span className="font-mono">~/.ssh/authorized_keys</span> of that user before you save.
              </p>
              {key.isError && <Alert>{errorMessage(key.error)}</Alert>}
              {key.data && (
                <div className="flex items-start gap-2">
                  <code className="min-w-0 flex-1 break-all rounded-control border border-line bg-surface px-3 py-2 font-mono text-xs">
                    {key.data.public_key}
                  </code>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => void navigator.clipboard?.writeText(key.data.public_key)}
                  >
                    <Copy size={14} aria-hidden /> Copy
                  </Button>
                </div>
              )}
            </Tile>
          </>
        )}
        <div className="space-y-2">
          <Checkbox
            label="This destination already holds backups from the panel (connect them)"
            checked={existing}
            onChange={setExisting}
          />
          {existing && (
            <Field
              label="Repository password"
              type="password"
              value={d.password}
              onChange={(e) => setD({ ...d, password: e.target.value })}
              hint="The password shown when the destination was first set up."
              required
            />
          )}
        </div>
        {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={create.isPending}>
            {create.isPending ? "Connecting…" : "Connect and save"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function Destinations() {
  const qc = useQueryClient();
  const q = useBackups();
  const [adding, setAdding] = useState(false);
  const [shown, setShown] = useState<{ title: string; name: string; password: string }>();
  const [deleting, setDeleting] = useState<BackupDestination>();
  const [job, setJob] = useState<Job>();
  const refresh = () => void qc.invalidateQueries({ queryKey: ["backups"] });
  const reveal = useMutation({
    mutationFn: (d: BackupDestination) => api.backupDestinationPassword(d.id).then((r) => ({ d, r })),
    onSuccess: ({ d, r }) =>
      setShown({ title: `Repository password for ${d.name}`, name: d.name, password: r.password }),
  });
  const check = useMutation({ mutationFn: api.checkBackupDestination, onSuccess: (r) => setJob(r.job) });
  const del = useMutation({
    mutationFn: (id: number) => api.deleteBackupDestination(id),
    onSuccess: () => setDeleting(undefined),
    onSettled: refresh,
  });
  const download = (name: string, password: string) => {
    const blob = new Blob(
      [
        `Backup repository password for "${name}"\n\n${password}\n\nKeep this safe. Without it, these backups cannot be restored on a new server.\n`,
      ],
      { type: "text/plain" },
    );
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `backup-password-${name.replace(/[^A-Za-z0-9]+/g, "-")}.txt`;
    a.click();
    URL.revokeObjectURL(a.href);
  };

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  const dests = q.data?.destinations ?? [];
  return (
    <div className="space-y-6">
      {shown && (
        <div className="space-y-3">
          <Secrets
            title={shown.title}
            items={[{ label: "Repository password", value: shown.password, secret: true }]}
            onDismiss={() => setShown(undefined)}
          />
          <Alert tone="warning">
            Store this password somewhere safe outside this server (a password manager, or the file below). If the
            server is lost, it is the only way to open these backups.{" "}
            <button
              type="button"
              className="font-medium underline"
              onClick={() => download(shown.name, shown.password)}
            >
              Download as a file
            </button>
          </Alert>
        </div>
      )}
      {job && (
        <Card
          title={job.title}
          actions={
            <Button variant="ghost" size="sm" onClick={() => setJob(undefined)}>
              Close
            </Button>
          }
        >
          <JobProgress jobId={job.id} onFinished={refresh} />
        </Card>
      )}
      {(reveal.isError || check.isError) && <Alert>{errorMessage(reveal.error ?? check.error)}</Alert>}
      <Card
        title="Destinations"
        info="Where backups are kept. Each destination is an encrypted restic repository."
        actions={
          <Button onClick={() => setAdding(true)}>
            <Plus size={16} aria-hidden /> Add destination
          </Button>
        }
        padded={dests.length > 0}
      >
        {dests.length === 0 ? (
          <div className="px-5 pb-5">
            <EmptyState icon={<HardDrive size={22} aria-hidden />} title="No destination yet">
              Start with this server, then add offsite storage so backups survive if the server is lost.
            </EmptyState>
          </div>
        ) : (
          <div className="grid gap-4 lg:grid-cols-2">
            {dests.map((d) => {
              const Icon = kindIcon[d.kind];
              return (
                <Tile key={d.id} className="space-y-3">
                  <div className="flex items-start gap-3">
                    <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-control bg-accent/15 text-accent-strong">
                      <Icon size={18} aria-hidden />
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="font-medium">{d.name}</div>
                      <div className="text-xs text-ink-muted">{kindLabel[d.kind]}</div>
                      <div className="mt-1 break-all font-mono text-xs text-ink-faint">{d.summary}</div>
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-2 text-xs">
                    {d.last_check_at ? (
                      d.last_check_ok ? (
                        <Badge tone="good">Checked {timeAgo(d.last_check_at)}</Badge>
                      ) : (
                        <Badge tone="bad">Check failed {timeAgo(d.last_check_at)}</Badge>
                      )
                    ) : (
                      <Badge>Not checked yet</Badge>
                    )}
                    <span className="text-ink-faint">
                      {d.plans} plan{d.plans === 1 ? "" : "s"}
                    </span>
                  </div>
                  {d.last_check_error && <p className="text-xs text-bad">{d.last_check_error}</p>}
                  <div className="flex flex-wrap gap-2 border-t border-line pt-3">
                    <Button
                      size="sm"
                      variant="ghost"
                      disabled={check.isPending || !!job}
                      onClick={() => check.mutate(d.id)}
                    >
                      Check now
                    </Button>
                    <Button size="sm" variant="ghost" disabled={reveal.isPending} onClick={() => reveal.mutate(d)}>
                      Show password
                    </Button>
                    <Button size="sm" variant="ghost" aria-label={`Remove ${d.name}`} onClick={() => setDeleting(d)}>
                      <Trash2 size={14} aria-hidden /> Remove
                    </Button>
                  </div>
                </Tile>
              );
            })}
          </div>
        )}
      </Card>
      {adding && (
        <AddDestination
          onClose={() => setAdding(false)}
          onCreated={(name, password, created) => {
            setAdding(false);
            refresh();
            setShown({
              title: created ? `Destination “${name}” is ready` : `Connected to the backups at “${name}”`,
              name,
              password,
            });
          }}
        />
      )}
      {deleting && (
        <Modal title={`Remove “${deleting.name}”?`} onClose={() => setDeleting(undefined)}>
          <div className="space-y-4">
            <p className="text-sm text-ink-muted">
              The panel stops using this destination. The backups stored there are not deleted; you can connect them
              again later with the repository password.
            </p>
            {deleting.plans > 0 && (
              <Alert tone="warning">Plans still back up here. Delete them or point them elsewhere first.</Alert>
            )}
            {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setDeleting(undefined)}>
                Cancel
              </Button>
              <Button
                variant="danger"
                disabled={del.isPending || deleting.plans > 0}
                onClick={() => del.mutate(deleting.id)}
              >
                Remove
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </div>
  );
}

export default function Backups({ tab }: { tab: string }) {
  return (
    <div className="space-y-6">
      <Tabs
        label="Backup sections"
        tabs={backupTabs}
        current={tab}
        onSelect={(id) => navigate(id === "plans" ? "/backups" : `/backups/${id}`)}
      />
      {tab === "plans" && <Plans />}
      {tab === "snapshots" && <Snapshots />}
      {tab === "destinations" && <Destinations />}
    </div>
  );
}
