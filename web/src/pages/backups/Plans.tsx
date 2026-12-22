import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { CalendarClock, HardDrive, History, Play, Plus, Timer } from "lucide-react";
import { api, BackupPlan, errorMessage, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, LinkButton, Modal, Row, TableScroll, Td, Th, Toggle } from "../../components/ui";
import { formatBytes, formatDateTime, formatDuration, timeUntil } from "../../format";
import { navigate } from "../../router";
import { BackupsTop, hourLabel, runBadge, useBackups, weekdays } from "./common";
import { PlanForm } from "./PlanForm";

function keepsText(p: BackupPlan): string {
  const parts = [
    p.keep_daily && `${p.keep_daily} daily`,
    p.keep_weekly && `${p.keep_weekly} weekly`,
    p.keep_monthly && `${p.keep_monthly} monthly`,
  ].filter(Boolean);
  return parts.join(", ") || "Only the newest";
}

const whenText = (p: BackupPlan) =>
  `${p.frequency === "daily" ? "Every day" : `${weekdays[p.weekday]}s`} at ${hourLabel(p.hour)}`;

function Fact({ k, v }: { k: string; v: string }) {
  return (
    <div className="rounded-xl bg-surface px-4 py-3 ring-1 ring-inset ring-line">
      <dt className="text-xs text-ink-faint">{k}</dt>
      <dd className="mt-0.5 text-md font-medium tabular-nums">{v}</dd>
    </div>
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

  const top = (
    <BackupsTop
      current="plans"
      actions={
        q.data &&
        q.data.destinations.length > 0 && (
          <Button onClick={() => setEditing("new")}>
            <Plus size={16} aria-hidden /> New plan
          </Button>
        )
      }
    />
  );
  if (q.isError)
    return (
      <>
        {top}
        <Row>
          <Alert>{errorMessage(q.error)}</Alert>
        </Row>
      </>
    );
  if (!q.data) return top;
  const { destinations, plans, runs, time_zone: tz } = q.data;
  const running = runs.find((r) => r.state === "running");
  const siteName = (id: number) => sites.data?.sites.find((s) => s.id === id)?.display_domain ?? `site ${id}`;
  const what = (p: BackupPlan) =>
    `${p.all_sites ? "Every website" : p.site_ids.length ? p.site_ids.map(siteName).join(", ") : "No websites"}${p.include_system ? " and the panel's settings" : ""}`;
  const next = plans.filter((p) => p.enabled && p.next_run).sort((a, b) => a.next_run!.localeCompare(b.next_run!))[0];
  const last = next?.last_run;
  const took =
    last?.finished_at &&
    formatDuration(
      Math.max(1, Math.round((new Date(last.finished_at).getTime() - new Date(last.started_at).getTime()) / 1000)),
    );

  if (destinations.length === 0) {
    return (
      <>
        {top}
        <Row>
          <Card title="Choose where backups go" icon={<HardDrive />} wash="brand">
            <p className="max-w-2xl text-sm text-ink-muted">
              Backups can stay on this server, or better, go to separate storage (an S3-compatible bucket or an SFTP
              server) so they survive if this server is lost.
            </p>
            <Button className="mt-5" onClick={() => navigate("/backups/destinations")}>
              <Plus size={16} aria-hidden /> Add a destination
            </Button>
          </Card>
        </Row>
      </>
    );
  }

  return (
    <>
      {top}
      {(job || running?.job_id || run.isError) && (
        <Row>
          {run.isError && <Alert>{errorMessage(run.error)}</Alert>}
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
              <JobProgress
                key={job?.id ?? running?.job_id}
                jobId={(job?.id ?? running?.job_id)!}
                onFinished={refresh}
              />
            </Card>
          )}
        </Row>
      )}

      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8" title="Plans" icon={<CalendarClock />}>
          {plans.length === 0 ? (
            <p className="text-sm text-ink-muted">
              No plan yet. Create one so backups happen on their own, every night for example.
            </p>
          ) : (
            <ul className="space-y-3">
              {plans.map((p) => (
                <li key={p.id} className="rounded-xl border-card border-edge p-5">
                  <div className="flex flex-wrap items-center justify-between gap-4">
                    <div className="flex min-w-0 items-center gap-3">
                      <span className="truncate text-md font-medium">{p.name}</span>
                      {!p.enabled && <Badge>Paused</Badge>}
                      {p.last_run && p.last_run.state !== "done" && runBadge(p.last_run)}
                    </div>
                    <div className="flex items-center gap-4">
                      <LinkButton disabled={run.isPending || !!running} onClick={() => run.mutate(p.id)}>
                        Run now
                      </LinkButton>
                      <LinkButton onClick={() => setEditing(p)}>Edit</LinkButton>
                      <LinkButton tone="red" onClick={() => setDeleting(p)}>
                        Delete
                      </LinkButton>
                      <Toggle
                        label={`${p.name} on`}
                        checked={p.enabled}
                        disabled={toggle.isPending}
                        onChange={() => toggle.mutate(p)}
                      />
                    </div>
                  </div>
                  <dl className="mt-4 grid grid-cols-2 gap-x-6 gap-y-3 lg:grid-cols-4">
                    {[
                      ["What", what(p)],
                      ["When", `${whenText(p)} (${tz})`],
                      ["Keeps", keepsText(p)],
                      ["Where", p.destination],
                    ].map(([k, v]) => (
                      <div key={k} className="min-w-0">
                        <dt className="text-xs text-ink-faint">{k}</dt>
                        <dd className="mt-0.5 text-sm [overflow-wrap:anywhere]">{v}</dd>
                      </div>
                    ))}
                  </dl>
                </li>
              ))}
            </ul>
          )}
        </Card>
        {next ? (
          <Card
            className="xl:col-span-4"
            follow
            wash="brand"
            title="Next backup"
            icon={<Timer />}
            bodyClass="flex flex-col"
          >
            <div className="text-xl font-medium" title={formatDateTime(next.next_run!)}>
              {timeUntil(next.next_run!)}
            </div>
            <p className="mt-1 text-sm text-ink-muted">
              {next.name}, to {next.destination}
            </p>
            {last && (
              <dl className="mt-5 grid grid-cols-2 gap-3">
                <Fact k="Last one" v={formatBytes(last.bytes)} />
                <Fact k="New data" v={formatBytes(last.added)} />
                <Fact k="Took" v={took || "–"} />
                <Fact k="Snapshots" v={String(last.snapshots)} />
              </dl>
            )}
            <div className="mt-auto pt-5">
              <Button disabled={run.isPending || !!running} onClick={() => run.mutate(next.id)}>
                <Play size={16} aria-hidden /> Back up now
              </Button>
            </div>
          </Card>
        ) : (
          <Card className="xl:col-span-4" follow wash="warm" title="Nothing scheduled" icon={<Timer />}>
            <p className="text-sm text-ink-muted">
              {plans.length ? "Every plan is paused, so no backup will run by itself." : "Create a plan to start."}
            </p>
          </Card>
        )}
      </Row>

      <Row>
        <Card title="Recent backups" icon={<History />}>
          {runs.length === 0 ? (
            <p className="text-sm text-ink-muted">Nothing has been backed up yet.</p>
          ) : (
            <TableScroll label="Recent backup runs">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>When</Th>
                    <Th>What</Th>
                    <Th>Where</Th>
                    <Th>Result</Th>
                    <Th right>New data</Th>
                    <Th right>Size</Th>
                    <Th right>
                      <span className="sr-only">Details</span>
                    </Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {runs.map((r) => (
                    <tr key={r.id} className="align-top">
                      <Td className="whitespace-nowrap">{formatDateTime(r.started_at)}</Td>
                      <Td className="text-ink-muted">
                        {r.title}
                        {r.origin === "pre_restore" && <span className="text-ink-faint">, before a restore</span>}
                      </Td>
                      <Td className="text-ink-muted">{r.destination}</Td>
                      <Td>
                        {runBadge(r)}
                        {r.error && <div className="mt-1 max-w-xs text-xs text-red">{r.error}</div>}
                      </Td>
                      <Td right className="whitespace-nowrap tabular-nums text-ink-muted">
                        {r.state === "running" ? "…" : formatBytes(r.added)}
                      </Td>
                      <Td right className="whitespace-nowrap tabular-nums">
                        {r.state === "running" ? "…" : formatBytes(r.bytes)}
                      </Td>
                      <Td right>{r.job_id && <LinkButton onClick={() => setShowJob(r.job_id)}>Details</LinkButton>}</Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
      </Row>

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
    </>
  );
}
