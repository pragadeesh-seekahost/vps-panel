import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { ArchiveRestore, History, ShieldCheck } from "lucide-react";
import { api, BackupSnapshot, errorMessage, Job, Site } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, EmptyState, Select, TableScroll } from "../../components/ui";
import { formatBytes, formatDateTime, timeAgo } from "../../format";
import { navigate } from "../../router";
import { useCanEdit, useIsAdmin } from "../../session";
import RestoreDialog from "../backups/RestoreDialog";

export default function SiteBackups({ site }: { site: Site }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const isAdmin = useIsAdmin();
  const dests = useQuery({
    queryKey: ["site-backup-destinations", site.id],
    queryFn: () => api.siteBackupDestinations(site.id),
  });
  const [dest, setDest] = useState(0);
  useEffect(() => {
    const list = dests.data?.destinations ?? [];
    if (list.length > 0 && !list.some((d) => d.id === dest)) setDest(list[0]!.id);
  }, [dests.data, dest]);
  const snaps = useQuery({
    queryKey: ["site-backups", site.id, dest],
    queryFn: () => api.siteBackups(site.id, dest),
    enabled: dest > 0,
  });
  const running = useQuery({
    queryKey: ["jobs", site.slug],
    queryFn: () => api.jobs(100),
    select: (d) =>
      d.jobs.find((j) => j.target === `site:${site.slug}` && j.state === "running" && j.kind.startsWith("backup.")),
  });
  const [job, setJob] = useState<Job>();
  const [restoreFrom, setRestoreFrom] = useState<BackupSnapshot>();
  const backupNow = useMutation({
    mutationFn: () => api.siteBackupNow(site.id, dest),
    onSuccess: (r) => setJob(r.job),
  });
  const active = job ?? running.data;
  const done = () => {
    setJob(undefined);
    void qc.invalidateQueries({ queryKey: ["site-backups", site.id] });
    void qc.invalidateQueries({ queryKey: ["jobs", site.slug] });
    void qc.invalidateQueries({ queryKey: ["files", site.id] });
    void qc.invalidateQueries({ queryKey: ["databases", site.id] });
    void qc.invalidateQueries({ queryKey: ["wordpress", site.id] });
  };

  if (dests.isError) return <Alert>{errorMessage(dests.error)}</Alert>;
  if (dests.data && dests.data.destinations.length === 0) {
    return (
      <Card>
        <EmptyState icon={<ArchiveRestore size={22} aria-hidden />} title="No backup destination yet">
          {isAdmin ? (
            <>
              Add a place to keep backups first.{" "}
              <button
                type="button"
                className="font-medium text-accent-strong underline"
                onClick={() => navigate("/backups/destinations")}
              >
                Set up backups
              </button>
            </>
          ) : (
            "Ask the server's owner to set up backups."
          )}
        </EmptyState>
      </Card>
    );
  }

  return (
    <div className="space-y-6">
      <Card
        title="Backups of this website"
        info="Each backup holds the website's files and its databases. Restoring always takes a safety backup first."
        actions={
          canEdit && (
            <Button disabled={!dest || backupNow.isPending || !!active} onClick={() => backupNow.mutate()}>
              <ShieldCheck size={16} aria-hidden /> {active ? "Working…" : "Back up now"}
            </Button>
          )
        }
      >
        <div className="max-w-sm">
          <Select
            label="Destination"
            value={String(dest)}
            onChange={(v) => setDest(Number(v))}
            options={(dests.data?.destinations ?? []).map((d) => ({ value: String(d.id), label: d.name }))}
          />
        </div>
        {backupNow.isError && (
          <div className="mt-4">
            <Alert>{errorMessage(backupNow.error)}</Alert>
          </div>
        )}
        {active && (
          <div className="mt-4">
            <JobProgress key={active.id} jobId={active.id} onFinished={done} />
          </div>
        )}
      </Card>

      <Card title="Snapshots" padded={false}>
        {snaps.isError && (
          <div className="px-5 pb-5">
            <Alert>{errorMessage(snaps.error)}</Alert>
          </div>
        )}
        {snaps.isLoading && <p className="px-5 pb-5 text-sm text-ink-muted">Reading the destination…</p>}
        {snaps.data && snaps.data.snapshots.length === 0 && (
          <div className="px-5 pb-5">
            <EmptyState icon={<History size={22} aria-hidden />} title="No backups of this website here yet">
              {canEdit ? "Click “Back up now” to make the first one." : undefined}
            </EmptyState>
          </div>
        )}
        {snaps.data && snaps.data.snapshots.length > 0 && (
          <TableScroll label="Backups">
            <table className="w-full min-w-[560px] text-left text-sm">
              <thead className="bg-surface-sunken text-xs font-medium text-ink-muted">
                <tr>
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
                        <span>{formatDateTime(s.time)}</span>
                        {s.safety && <Badge tone="accent">Safety backup</Badge>}
                      </div>
                      <div className="text-xs text-ink-faint">
                        {timeAgo(s.time)} · <span className="font-mono">{s.id.slice(0, 8)}</span>
                      </div>
                    </td>
                    <td className="px-5 py-3 tabular-nums text-ink-muted">
                      {s.files ? s.files.toLocaleString() : "—"}
                    </td>
                    <td className="px-5 py-3 tabular-nums text-ink-muted">{s.bytes ? formatBytes(s.bytes) : "—"}</td>
                    <td className="px-5 py-3 text-right">
                      {canEdit && (
                        <Button size="sm" variant="secondary" disabled={!!active} onClick={() => setRestoreFrom(s)}>
                          Restore…
                        </Button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableScroll>
        )}
      </Card>

      {restoreFrom && (
        <RestoreDialog
          siteId={site.id}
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
