import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { ArchiveRestore, HardDrive } from "lucide-react";
import { api, BackupSnapshot, errorMessage, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, LinkButton, Row, Select, TableScroll, Td, Th } from "../../components/ui";
import { formatBytes, formatDateTime } from "../../format";
import { navigate } from "../../router";
import { RestoreForm } from "./RestoreDialog";
import { BackupsTop, useBackups } from "./common";

export function Snapshots() {
  const qc = useQueryClient();
  const q = useBackups();
  const [dest, setDest] = useState(0);
  const [picked, setPicked] = useState<string>();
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
  const list = snaps.data?.snapshots ?? [];
  const chosen: BackupSnapshot | undefined = list.find((s) => s.id === picked) ?? list.find((s) => s.site_id);

  const top = (
    <BackupsTop
      current="snapshots"
      trailing={
        dests.length > 1 && (
          <Select
            inline
            label="Destination"
            value={String(dest)}
            onChange={(v) => {
              setDest(Number(v));
              setPicked(undefined);
            }}
            options={dests.map((d) => ({ value: String(d.id), label: d.name }))}
          />
        )
      }
    />
  );
  if (q.data && dests.length === 0) {
    return (
      <>
        {top}
        <Row>
          <Card title="No destination yet" icon={<HardDrive />} wash="brand">
            <p className="text-sm text-ink-muted">Backups need somewhere to go before there is anything to restore.</p>
            <Button className="mt-5" onClick={() => navigate("/backups/destinations")}>
              Add a destination
            </Button>
          </Card>
        </Row>
      </>
    );
  }

  return (
    <>
      {top}
      {job && (
        <Row>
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
        </Row>
      )}
      <Row className="xl:grid-cols-12">
        <Card
          className={chosen ? "xl:col-span-8" : "xl:col-span-12"}
          title="Snapshots"
          icon={<ArchiveRestore />}
          actions={list.length > 0 && <span className="text-sm text-ink-faint">Newest first</span>}
        >
          {snaps.isError && <Alert>{errorMessage(snaps.error)}</Alert>}
          {snaps.isLoading && <p className="text-sm text-ink-muted">Reading the destination…</p>}
          {snaps.data && list.length === 0 && <p className="text-sm text-ink-muted">No backups here yet.</p>}
          {list.length > 0 && (
            <TableScroll label="Backups">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>Taken</Th>
                    <Th>What</Th>
                    <Th right>Files</Th>
                    <Th right>Size</Th>
                    <Th right>
                      <span className="sr-only">Restore</span>
                    </Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {list.map((s) => (
                    <tr key={s.id} className={s.id === chosen?.id ? "bg-brand-tint" : ""}>
                      <Td className="whitespace-nowrap">{formatDateTime(s.time)}</Td>
                      <Td>
                        <span className="flex flex-wrap items-center gap-2">
                          {s.system ? "Panel settings" : s.site}
                          {s.safety && <Badge tone="violet">Safety backup</Badge>}
                          {s.site_deleted && <Badge>Website deleted</Badge>}
                        </span>
                      </Td>
                      <Td right className="tabular-nums text-ink-muted">
                        {s.files ? s.files.toLocaleString() : "–"}
                      </Td>
                      <Td right className="whitespace-nowrap tabular-nums text-ink-muted">
                        {s.bytes ? formatBytes(s.bytes) : "–"}
                      </Td>
                      <Td right>
                        {s.site_id ? (
                          <LinkButton disabled={!!job} onClick={() => setPicked(s.id)}>
                            Restore
                          </LinkButton>
                        ) : (
                          s.system && <span className="text-xs text-ink-faint">For disaster recovery</span>
                        )}
                      </Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
        {chosen?.site_id && (
          <Card className="xl:col-span-4" follow wash="brand" title="Restore" icon={<ArchiveRestore />}>
            <div className="text-md font-medium [overflow-wrap:anywhere]">{chosen.site}</div>
            <p className="mb-5 text-sm text-ink-muted">From {formatDateTime(chosen.time)}</p>
            <RestoreForm
              key={chosen.id}
              narrow
              siteId={chosen.site_id}
              destinationId={dest}
              snapshot={chosen}
              onStarted={setJob}
            />
          </Card>
        )}
      </Row>
    </>
  );
}
