import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useEffect, useState } from "react";
import { Clock, FileText, Pencil, Play, Plus, Timer, Trash2 } from "lucide-react";
import { api, CronInput, CronJob, CronRunResult, errorMessage, Site } from "../../api";
import { Alert, Badge, Button, Card, Checkbox, EmptyState, Field, Modal } from "../../components/ui";
import { formatDateTime, timeAgo } from "../../format";
import { useCanEdit } from "../../session";

const schedulePresets = [
  { label: "Every 5 minutes", value: "*/5 * * * *" },
  { label: "Every 15 minutes", value: "*/15 * * * *" },
  { label: "Hourly", value: "0 * * * *" },
  { label: "Daily at 03:00", value: "0 3 * * *" },
  { label: "Weekly (Mon 03:00)", value: "0 3 * * 1" },
  { label: "Monthly (1st, 03:00)", value: "0 3 1 * *" },
];

const commandPresets = [
  { label: "WordPress cron", value: "php wp-cron.php" },
  { label: "Laravel scheduler", value: "php artisan schedule:run" },
  { label: "PHP script", value: "php script.php" },
];

function useDebounced<T>(value: T, ms: number): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const t = setTimeout(() => setV(value), ms);
    return () => clearTimeout(t);
  }, [value, ms]);
  return v;
}

function inMinutes(iso: string): string {
  const mins = Math.round((new Date(iso).getTime() - Date.now()) / 60_000);
  if (mins <= 0) return "in under a minute";
  if (mins < 60) return `in ${mins} min`;
  const h = Math.round(mins / 60);
  if (h < 48) return `in ${h} h`;
  return `in ${Math.round(h / 24)} days`;
}

function Editor({ site, job, onClose }: { site: Site; job?: CronJob; onClose: () => void }) {
  const qc = useQueryClient();
  const [form, setForm] = useState<CronInput>(
    job
      ? { label: job.label, schedule: job.schedule, command: job.command, enabled: job.enabled }
      : { label: "", schedule: "*/15 * * * *", command: "", enabled: true },
  );
  const schedule = useDebounced(form.schedule, 250);
  const preview = useQuery({
    queryKey: ["cron-preview", schedule],
    queryFn: () => api.cronPreview(schedule),
    enabled: schedule.trim() !== "",
  });
  const save = useMutation({
    mutationFn: () =>
      job ? api.updateCronJob(site.id, job.id, form) : api.addCronJob(site.id, form).then(() => undefined),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["cron", site.id] });
      onClose();
    },
  });
  const set = (k: keyof CronInput, v: string | boolean) => setForm({ ...form, [k]: v });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const p = preview.data;
  return (
    <Modal
      title={job ? "Edit cron job" : "New cron job"}
      description={`Runs as ${site.system_user} from ${site.doc_root}.`}
      onClose={onClose}
      wide
    >
      <form onSubmit={submit} className="space-y-5">
        <Field
          label="Name (optional)"
          placeholder="Nightly cleanup"
          value={form.label}
          maxLength={100}
          onChange={(e) => set("label", e.target.value)}
        />
        <div className="space-y-2">
          <div className="text-sm font-medium">When</div>
          <div className="flex flex-wrap gap-2">
            {schedulePresets.map((s) => (
              <button
                key={s.value}
                type="button"
                onClick={() => set("schedule", s.value)}
                className={`rounded-pill border px-3 py-1 text-xs font-medium transition-colors ${form.schedule === s.value ? "border-ink bg-ink text-white" : "border-line text-ink-muted hover:border-line-strong hover:text-ink"}`}
              >
                {s.label}
              </button>
            ))}
          </div>
          <input
            aria-label="Schedule"
            className="block h-11 w-full rounded-control border border-line bg-surface-sunken px-3.5 font-mono text-sm text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
            value={form.schedule}
            onChange={(e) => set("schedule", e.target.value)}
            spellCheck={false}
          />
          <div className="min-h-5 text-xs" aria-live="polite">
            {p?.valid === false && <span className="text-bad-ink">{p.error}</span>}
            {p?.valid && (
              <span className="text-ink-muted">
                <span className="font-medium text-ink">{p.description}</span>
                {p.next && p.next.length > 0 && <> · next: {p.next.map((n) => formatDateTime(n)).join(", ")}</>}
              </span>
            )}
          </div>
          <p className="text-xs text-ink-faint">
            Format: minute hour day-of-month month day-of-week, in the server's time zone (UTC).
          </p>
        </div>
        <div className="space-y-2">
          <label htmlFor="cron-command" className="block text-sm font-medium">
            Command
          </label>
          <div className="flex flex-wrap gap-2">
            {commandPresets.map((c) => (
              <button
                key={c.value}
                type="button"
                onClick={() => set("command", c.value)}
                className="rounded-pill border border-line px-3 py-1 text-xs font-medium text-ink-muted hover:border-line-strong hover:text-ink"
              >
                {c.label}
              </button>
            ))}
          </div>
          <input
            id="cron-command"
            className="block h-11 w-full rounded-control border border-line bg-surface-sunken px-3.5 font-mono text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
            value={form.command}
            placeholder="php wp-cron.php"
            maxLength={850}
            spellCheck={false}
            onChange={(e) => set("command", e.target.value)}
          />
        </div>
        <Checkbox label="Enabled" checked={form.enabled} onChange={(v) => set("enabled", v)} />
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={save.isPending || !form.command.trim() || p?.valid === false}>
            {job ? "Save" : "Add job"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function Output({ text }: { text: string }) {
  return (
    <pre className="max-h-[50vh] overflow-auto whitespace-pre-wrap break-words rounded-control border border-line bg-surface-sunken p-3 font-mono text-xs leading-relaxed text-ink-muted">
      {text || "(no output)"}
    </pre>
  );
}

function RunResult({ job, result, onClose }: { job: CronJob; result: CronRunResult; onClose: () => void }) {
  const ok = result.exit_code === 0;
  return (
    <Modal title={`Ran ${job.label || job.command}`} onClose={onClose} wide>
      <div className="space-y-3">
        <div className="flex flex-wrap items-center gap-2 text-sm">
          {result.timed_out ? (
            <Badge tone="bad">Stopped after 5 minutes</Badge>
          ) : (
            <Badge tone={ok ? "good" : "bad"}>Exit code {result.exit_code}</Badge>
          )}
          <span className="text-ink-muted">{(result.duration_ms / 1000).toFixed(1)} s</span>
        </div>
        <Output text={result.output} />
        <div className="flex justify-end">
          <Button variant="secondary" onClick={onClose}>
            Close
          </Button>
        </div>
      </div>
    </Modal>
  );
}

function LastLog({ site, job, onClose }: { site: Site; job: CronJob; onClose: () => void }) {
  const q = useQuery({ queryKey: ["cron-log", site.id, job.id], queryFn: () => api.cronLog(site.id, job.id) });
  return (
    <Modal title="Last scheduled run" description={job.label || job.command} onClose={onClose} wide>
      <div className="space-y-3">
        {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
        {q.data &&
          (q.data.modified ? (
            <p className="text-xs text-ink-muted">Finished {timeAgo(new Date(q.data.modified * 1000).toISOString())}</p>
          ) : (
            <p className="text-sm text-ink-muted">This job has not run on its schedule yet.</p>
          ))}
        {q.data?.modified ? <Output text={q.data.output} /> : null}
        <div className="flex justify-end">
          <Button variant="secondary" onClick={onClose}>
            Close
          </Button>
        </div>
      </div>
    </Modal>
  );
}

type Dialog =
  | { kind: "edit"; job?: CronJob }
  | { kind: "log"; job: CronJob }
  | { kind: "delete"; job: CronJob }
  | { kind: "result"; job: CronJob; result: CronRunResult };

export default function Cron({ site }: { site: Site }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const q = useQuery({ queryKey: ["cron", site.id], queryFn: () => api.cronJobs(site.id) });
  const [dialog, setDialog] = useState<Dialog>();
  const close = () => setDialog(undefined);
  const invalidate = () => void qc.invalidateQueries({ queryKey: ["cron", site.id] });

  const toggle = useMutation({
    mutationFn: (j: CronJob) =>
      api.updateCronJob(site.id, j.id, {
        label: j.label,
        schedule: j.schedule,
        command: j.command,
        enabled: !j.enabled,
      }),
    onSuccess: invalidate,
  });
  const run = useMutation({
    mutationFn: (j: CronJob) => api.runCronJob(site.id, j.id).then((result) => ({ job: j, result })),
    onSuccess: (r) => setDialog({ kind: "result", ...r }),
  });
  const del = useMutation({
    mutationFn: (j: CronJob) => api.deleteCronJob(site.id, j.id),
    onSuccess: () => {
      invalidate();
      close();
    },
  });

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!q.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  const jobs = q.data.jobs;

  return (
    <div className="space-y-6">
      <Card
        title="Cron jobs"
        info={`Commands that run on a schedule as ${site.system_user}, from the site's public folder.`}
        actions={
          canEdit && (
            <Button onClick={() => setDialog({ kind: "edit" })}>
              <Plus size={16} aria-hidden /> New job
            </Button>
          )
        }
      >
        {(toggle.isError || run.isError) && (
          <div className="mb-4">
            <Alert>{errorMessage(toggle.error ?? run.error)}</Alert>
          </div>
        )}
        {jobs.length === 0 ? (
          <EmptyState icon={<Clock size={22} aria-hidden />} title="No cron jobs yet">
            For WordPress, add <span className="font-mono text-ink">php wp-cron.php</span> every 15 minutes so scheduled
            posts and updates run on time.
          </EmptyState>
        ) : (
          <ul className="divide-y divide-line">
            {jobs.map((j) => (
              <li
                key={j.id}
                className={`flex flex-wrap items-center justify-between gap-3 py-3.5 ${j.enabled ? "" : "opacity-60"}`}
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-control bg-surface-raised text-ink-muted">
                    <Timer size={17} aria-hidden />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium">
                      {j.label || <span className="font-mono">{j.command}</span>}
                    </div>
                    {j.label && <div className="truncate font-mono text-xs text-ink-muted">{j.command}</div>}
                    <div className="mt-0.5 text-xs text-ink-muted">
                      {j.description}
                      {j.description !== j.schedule && (
                        <span className="font-mono text-ink-faint"> · {j.schedule}</span>
                      )}
                      {j.enabled ? j.next_run && <> · next {inMinutes(j.next_run)}</> : " · paused"}
                    </div>
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  {canEdit && (
                    <>
                      <Checkbox label="On" checked={j.enabled} onChange={() => !toggle.isPending && toggle.mutate(j)} />
                      <Button size="sm" variant="secondary" disabled={run.isPending} onClick={() => run.mutate(j)}>
                        <Play size={14} aria-hidden />{" "}
                        {run.isPending && run.variables.id === j.id ? "Running…" : "Run now"}
                      </Button>
                    </>
                  )}
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label="Last output"
                    title="Last output"
                    onClick={() => setDialog({ kind: "log", job: j })}
                  >
                    <FileText size={14} aria-hidden />
                  </Button>
                  {canEdit && (
                    <>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label="Edit"
                        title="Edit"
                        onClick={() => setDialog({ kind: "edit", job: j })}
                      >
                        <Pencil size={14} aria-hidden />
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label="Delete"
                        title="Delete"
                        onClick={() => setDialog({ kind: "delete", job: j })}
                      >
                        <Trash2 size={14} aria-hidden />
                      </Button>
                    </>
                  )}
                </div>
              </li>
            ))}
          </ul>
        )}
      </Card>

      {dialog?.kind === "edit" && <Editor site={site} job={dialog.job} onClose={close} />}
      {dialog?.kind === "log" && <LastLog site={site} job={dialog.job} onClose={close} />}
      {dialog?.kind === "result" && <RunResult job={dialog.job} result={dialog.result} onClose={close} />}
      {dialog?.kind === "delete" && (
        <Modal title="Delete this cron job?" description={dialog.job.label || dialog.job.command} onClose={close}>
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={del.isPending} onClick={() => del.mutate(dialog.job)}>
              Delete job
            </Button>
          </div>
        </Modal>
      )}
    </div>
  );
}
