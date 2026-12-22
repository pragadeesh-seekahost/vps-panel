import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { ArchiveRestore, History } from "lucide-react";
import { api, BackupSnapshot, errorMessage, Job, Site } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, LinkButton, Row, Select, TableScroll, Td, Th } from "../../components/ui";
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
  const list = dests.data?.destinations ?? [];
  if (dests.data && list.length === 0) {
    return (
      <Row>
        <Card wash="brand" title="No backup destination yet" icon={<ArchiveRestore />}>
          <p className="text-sm text-ink-muted">
            {isAdmin ? "Add a place to keep backups first." : "Ask the server's owner to set up backups."}
          </p>
          {isAdmin && (
            <Button className="mt-5" onClick={() => navigate("/backups/destinations")}>
              Set up backups
            </Button>
          )}
        </Card>
      </Row>
    );
  }
  const destName = list.find((d) => d.id === dest)?.name;
  const shots = snaps.data?.snapshots ?? [];

  return (
    <>
      <Row>
        <Card
          title="Snapshots"
          icon={<History />}
          actions={destName && <span className="text-sm text-ink-faint">On {destName}</span>}
        >
          {snaps.isError && <Alert>{errorMessage(snaps.error)}</Alert>}
          {snaps.isLoading && <p className="text-sm text-ink-muted">Reading the destination…</p>}
          {snaps.data && shots.length === 0 && (
            <p className="text-sm text-ink-muted">
              No backups of this website here yet.{canEdit && " Use Back up now below to make the first one."}
            </p>
          )}
          {shots.length > 0 && (
            <TableScroll label="Backups" bleed>
              <table className="w-full min-w-[560px]">
                <thead className="border-b border-line">
                  <tr>
                    <Th>Taken</Th>
                    <Th>Files</Th>
                    <Th>Size</Th>
                    <Th right>Action</Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {shots.map((s) => (
                    <tr key={s.id}>
                      <Td>
                        <span className="flex flex-wrap items-center gap-2.5">
                          <span title={timeAgo(s.time)}>{formatDateTime(s.time)}</span>
                          {s.safety && <Badge tone="brand">Safety backup</Badge>}
                        </span>
                      </Td>
                      <Td className="tabular-nums text-ink-muted">{s.files ? s.files.toLocaleString() : "–"}</Td>
                      <Td className="tabular-nums text-ink-muted">{s.bytes ? formatBytes(s.bytes) : "–"}</Td>
                      <Td right>
                        {canEdit && (
                          <LinkButton disabled={!!active} onClick={() => setRestoreFrom(s)}>
                            Restore
                          </LinkButton>
                        )}
                      </Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
      </Row>

      <Row>
        <Card wash="brand" title="Back up this website" icon={<ArchiveRestore />}>
          <div className="flex flex-wrap items-end justify-between gap-6">
            <p className="max-w-md text-sm text-ink-muted">
              Each backup holds the website&apos;s files and its databases. Restoring always takes a safety backup
              first.
            </p>
            <div className="flex flex-wrap items-center gap-3">
              {list.length > 1 && (
                <Select
                  inline
                  label="Destination"
                  value={String(dest)}
                  onChange={(v) => setDest(Number(v))}
                  options={list.map((d) => ({ value: String(d.id), label: d.name }))}
                />
              )}
              {canEdit && (
                <Button disabled={!dest || backupNow.isPending || !!active} onClick={() => backupNow.mutate()}>
                  {active ? "Working…" : "Back up now"}
                </Button>
              )}
            </div>
          </div>
          {backupNow.isError && (
            <div className="mt-4">
              <Alert>{errorMessage(backupNow.error)}</Alert>
            </div>
          )}
          {active && (
            <div className="mt-5">
              <JobProgress key={active.id} jobId={active.id} onFinished={done} />
            </div>
          )}
        </Card>
      </Row>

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
    </>
  );
}
