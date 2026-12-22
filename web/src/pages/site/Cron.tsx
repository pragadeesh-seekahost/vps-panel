import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useEffect, useState } from "react";
import { Clock, Plus, ScrollText } from "lucide-react";
import { api, CronInput, CronJob, CronRunResult, errorMessage, Site } from "../../api";
import { Alert, Badge, Button, Card, Choice, Field, LinkButton, Modal, Row, Toggle } from "../../components/ui";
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

const blank: CronInput = { label: "", schedule: "*/15 * * * *", command: "", enabled: true };

/** The fields of a cron job, for a new one (inline) or an existing one (in a dialog). */
function CronForm({
  site,
  job,
  onDone,
  onCancel,
}: {
  site: Site;
  job?: CronJob;
  onDone?: () => void;
  onCancel?: () => void;
}) {
  const qc = useQueryClient();
  const [form, setForm] = useState<CronInput>(
    job ? { label: job.label, schedule: job.schedule, command: job.command, enabled: job.enabled } : blank,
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
      if (!job) setForm(blank);
      onDone?.();
    },
  });
  const set = (k: keyof CronInput, v: string | boolean) => setForm({ ...form, [k]: v });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  const p = preview.data;
  return (
    <form onSubmit={submit}>
      <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
        <Field
          label="Name (optional)"
          placeholder="Nightly cleanup"
          value={form.label}
          maxLength={100}
          onChange={(e) => set("label", e.target.value)}
        />
        <Field
          label="Command"
          className="[&_input]:font-mono"
          value={form.command}
          placeholder="php wp-cron.php"
          maxLength={850}
          spellCheck={false}
          onChange={(e) => set("command", e.target.value)}
        />
      </div>
      <div className="mt-5 grid grid-cols-1 gap-5 md:grid-cols-2">
        <div>
          <Choice
            showLabel
            label="When"
            value={form.schedule}
            options={schedulePresets}
            onChange={(v) => set("schedule", v)}
          />
          <Field
            className="mt-3 [&_input]:font-mono"
            label="Schedule"
            value={form.schedule}
            onChange={(e) => set("schedule", e.target.value)}
            spellCheck={false}
            error={p?.valid === false ? p.error : undefined}
            hint={
              p?.valid
                ? `${p.description}${p.next && p.next.length > 0 ? `, next ${formatDateTime(p.next[0]!)}` : ""}. Server time (UTC).`
                : "minute hour day-of-month month day-of-week, in server time (UTC)"
            }
          />
        </div>
        <Choice
          showLabel
          label="Common commands"
          value={form.command}
          options={commandPresets}
          onChange={(v) => set("command", v)}
        />
      </div>
      {save.isError && (
        <div className="mt-5">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      <div className="mt-6 flex flex-wrap items-center gap-4">
        <Button type="submit" disabled={save.isPending || !form.command.trim() || p?.valid === false}>
          {job ? "Save" : "Add cron job"}
        </Button>
        {onCancel && (
          <Button variant="secondary" onClick={onCancel}>
            Cancel
          </Button>
        )}
        <span className="text-sm text-ink-muted">Runs as {site.system_user} from the public folder.</span>
      </div>
    </form>
  );
}

function Output({ text }: { text: string }) {
  return (
    <pre className="mt-3 min-h-[160px] flex-1 overflow-auto whitespace-pre-wrap break-words rounded-xl bg-code p-4 font-mono text-[12px] leading-6 text-code-ink">
      {text || "(no output)"}
    </pre>
  );
}

const jobName = (j: CronJob) => j.label || j.command;

/** The right-hand card: what a job printed when Run now finished, or on its last scheduled run. */
function LastRun({
  site,
  job,
  result,
}: {
  site: Site;
  job?: CronJob;
  result?: { job: CronJob; result: CronRunResult };
}) {
  const q = useQuery({
    queryKey: ["cron-log", site.id, job?.id],
    queryFn: () => api.cronLog(site.id, job!.id),
    enabled: !!job && !result,
  });
  const card = "xl:col-span-5";
  if (result) {
    const r = result.result;
    const ok = r.exit_code === 0 && !r.timed_out;
    return (
      <Card
        className={card}
        follow
        wash="brand"
        bodyClass="flex flex-col"
        title={`Ran ${jobName(result.job)}`}
        icon={<ScrollText />}
        actions={
          r.timed_out ? (
            <Badge tone="red">Stopped after 5 minutes</Badge>
          ) : (
            <Badge tone={ok ? "green" : "red"}>{ok ? "Finished" : `Exit code ${r.exit_code}`}</Badge>
          )
        }
      >
        <div className="text-sm text-ink-muted">Just now, took {(r.duration_ms / 1000).toFixed(1)} s</div>
        <Output text={r.output} />
      </Card>
    );
  }
  if (!job) {
    return (
      <Card className={card} follow wash="brand" title="Last run" icon={<ScrollText />}>
        <p className="text-sm text-ink-muted">
          For WordPress, add <span className="font-mono text-ink">php wp-cron.php</span> every 15 minutes so scheduled
          posts and updates run on time.
        </p>
      </Card>
    );
  }
  return (
    <Card
      className={card}
      follow
      wash="brand"
      bodyClass="flex flex-col"
      title={`Last run of ${jobName(job)}`}
      icon={<ScrollText />}
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data &&
        (q.data.modified ? (
          <>
            <div className="text-sm text-ink-muted">
              Finished {timeAgo(new Date(q.data.modified * 1000).toISOString())}
            </div>
            <Output text={q.data.output} />
          </>
        ) : (
          <p className="text-sm text-ink-muted">This job has not run on its schedule yet.</p>
        ))}
    </Card>
  );
}

type Dialog = { kind: "edit"; job: CronJob } | { kind: "delete"; job: CronJob };

export default function Cron({ site }: { site: Site }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const q = useQuery({ queryKey: ["cron", site.id], queryFn: () => api.cronJobs(site.id) });
  const [dialog, setDialog] = useState<Dialog>();
  const [shown, setShown] = useState<number>();
  const [result, setResult] = useState<{ job: CronJob; result: CronRunResult }>();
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
    onSuccess: (r) => {
      setResult(r);
      setShown(r.job.id);
    },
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
  const current = jobs.find((j) => j.id === shown) ?? jobs[0];
  const scrollToForm = () => document.getElementById("new-cron-job")?.scrollIntoView({ behavior: "smooth" });

  return (
    <>
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-7"
          title="Cron jobs"
          icon={<Clock />}
          actions={
            canEdit && (
              <Button size="sm" onClick={scrollToForm}>
                New job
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
            <p className="text-sm text-ink-muted">No cron jobs yet.</p>
          ) : (
            <ul className="-my-4 divide-y divide-line">
              {jobs.map((j) => (
                <li key={j.id} className="flex flex-wrap items-center justify-between gap-4 py-4">
                  <div className={`min-w-0 ${j.enabled ? "" : "opacity-60"}`}>
                    <div className="text-sm font-medium [overflow-wrap:anywhere]">
                      {j.label || <span className="font-mono">{j.command}</span>}
                    </div>
                    {j.label && (
                      <div className="mt-0.5 font-mono text-[13px] text-ink-muted [overflow-wrap:anywhere]">
                        {j.command}
                      </div>
                    )}
                    <div className="mt-1 text-sm text-ink-muted">
                      {j.description}
                      {j.description !== j.schedule && (
                        <span className="font-mono text-ink-faint"> ({j.schedule})</span>
                      )}
                      {j.enabled ? j.next_run && `, next ${inMinutes(j.next_run)}` : ", paused"}
                    </div>
                  </div>
                  <div className="flex flex-wrap items-center gap-4">
                    {canEdit && (
                      <>
                        <Toggle
                          label={`Run ${jobName(j)} on its schedule`}
                          checked={j.enabled}
                          disabled={toggle.isPending}
                          onChange={() => toggle.mutate(j)}
                        />
                        <Button size="sm" variant="secondary" disabled={run.isPending} onClick={() => run.mutate(j)}>
                          {run.isPending && run.variables.id === j.id ? "Running…" : "Run now"}
                        </Button>
                      </>
                    )}
                    <LinkButton
                      disabled={j.id === current?.id && !result}
                      onClick={() => {
                        setResult(undefined);
                        setShown(j.id);
                      }}
                    >
                      Last output
                    </LinkButton>
                    {canEdit && (
                      <>
                        <LinkButton onClick={() => setDialog({ kind: "edit", job: j })}>Edit</LinkButton>
                        <LinkButton tone="red" onClick={() => setDialog({ kind: "delete", job: j })}>
                          Delete
                        </LinkButton>
                      </>
                    )}
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>
        <LastRun key={`${current?.id}-${result ? "run" : "log"}`} site={site} job={current} result={result} />
      </Row>

      {canEdit && (
        <Row>
          <div id="new-cron-job" className="scroll-mt-6">
            <Card title="New cron job" icon={<Plus />}>
              <CronForm site={site} />
            </Card>
          </div>
        </Row>
      )}

      {dialog?.kind === "edit" && (
        <Modal title="Edit cron job" onClose={close} wide>
          <CronForm site={site} job={dialog.job} onDone={close} onCancel={close} />
        </Modal>
      )}
      {dialog?.kind === "delete" && (
        <Modal title="Delete this cron job?" description={jobName(dialog.job)} onClose={close}>
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={close}>
              Cancel
            </Button>
            <Button variant="danger" disabled={del.isPending} onClick={() => del.mutate(dialog.job)}>
              Delete job
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}
