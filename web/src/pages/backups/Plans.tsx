import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ArchiveRestore, CalendarClock, Pause, Pencil, Play, Plus, Server, Trash2 } from "lucide-react";
import { api, BackupPlan, errorMessage, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Button, Card, EmptyState, IconButton, Modal } from "../../components/ui";
import { formatBytes, formatDateTime, timeAgo, timeUntil } from "../../format";
import { navigate } from "../../router";
import { hourLabel, lastRunDot, lastRunText, runBadge, useBackups, weekdays } from "./common";
import { PlanForm } from "./PlanForm";

/** PlanCard shows one backup plan: when it runs, what it keeps, how it went. */
export function PlanCard({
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

export function Plans() {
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
