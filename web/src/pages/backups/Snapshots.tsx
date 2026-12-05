import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { ArchiveRestore } from "lucide-react";
import { api, BackupSnapshot, errorMessage, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, EmptyState, Select } from "../../components/ui";
import { formatBytes, formatDateTime, timeAgo } from "../../format";
import { navigate } from "../../router";
import RestoreDialog from "./RestoreDialog";
import { useBackups } from "./common";

export function Snapshots() {
  const qc = useQueryClient();
  const q = useBackups();
  const [dest, setDest] = useState(0);
  const [restoreFrom, setRestoreFrom] = useState<BackupSnapshot>();
  const [job, setJob] = useState<Job>();
  const dests = useMemo(() => q.data?.destinations ?? [], [q.data]);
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
