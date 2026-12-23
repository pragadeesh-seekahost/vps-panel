import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { HardDrive, Plus } from "lucide-react";
import { api, BackupDestination, DestinationKind, errorMessage, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, LinkButton, Modal, Row, Secrets } from "../../components/ui";
import { formatBytes, timeAgo } from "../../format";
import { BackupsTop, kindLabel, useBackups } from "./common";
import { AddDestination } from "./AddDestination";

const kinds: { kind: DestinationKind; title: string; text: string }[] = [
  { kind: "s3", title: "Offsite storage", text: "Amazon S3, Backblaze B2, Wasabi, Cloudflare R2, MinIO" },
  { kind: "sftp", title: "Backup server", text: "Any server you can reach over SFTP" },
  { kind: "local", title: "This server", text: "A folder or a mounted disk" },
];

export function Destinations() {
  const qc = useQueryClient();
  const q = useBackups();
  const [adding, setAdding] = useState<DestinationKind>();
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

  const dests = q.data?.destinations ?? [];
  return (
    <>
      <BackupsTop current="destinations" />
      {(shown || job || q.isError || reveal.isError || check.isError) && (
        <Row>
          {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
          {shown && (
            <>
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
            </>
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
        </Row>
      )}
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Destinations"
          icon={<HardDrive />}
          actions={<span className="text-sm text-ink-faint">Encrypted before they leave</span>}
        >
          {q.data && dests.length === 0 && (
            <p className="text-sm text-ink-muted">
              No destination yet. Start with this server, then add offsite storage so backups survive if the server is
              lost.
            </p>
          )}
          <ul className="space-y-3">
            {dests.map((d) => (
              <li key={d.id} className="rounded-xl border-card border-edge p-5">
                <div className="flex flex-wrap items-center gap-4">
                  <div className="min-w-0 flex-1 basis-56">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="text-md font-medium">{d.name}</span>
                      {d.last_check_at ? (
                        d.last_check_ok ? (
                          <Badge tone="green" dot>
                            Reachable
                          </Badge>
                        ) : (
                          <Badge tone="red" dot>
                            Check failed
                          </Badge>
                        )
                      ) : (
                        <Badge dot>Not checked yet</Badge>
                      )}
                    </div>
                    <div className="mt-0.5 font-mono text-[13px] text-ink-muted [overflow-wrap:anywhere]">
                      {d.summary}
                    </div>
                    <div className="mt-1 text-xs text-ink-faint">
                      {kindLabel[d.kind]}
                      {d.last_check_at && `, checked ${timeAgo(d.last_check_at)}`}
                    </div>
                  </div>
                  <div
                    className="w-20 text-right"
                    title={d.stored_at ? `Measured ${timeAgo(d.stored_at)}` : "Measured after the first backup"}
                  >
                    <div className="text-md font-medium tabular-nums">
                      {d.stored_at ? formatBytes(d.stored_bytes) : "–"}
                    </div>
                    <div className="text-xs text-ink-faint">stored</div>
                  </div>
                  <div className="w-16 text-right">
                    <div className="text-md font-medium tabular-nums">{d.plans}</div>
                    <div className="text-xs text-ink-faint">{d.plans === 1 ? "plan" : "plans"}</div>
                  </div>
                </div>
                {d.last_check_error && <p className="mt-3 text-xs text-red">{d.last_check_error}</p>}
                <div className="mt-4 flex flex-wrap gap-4 border-t border-line pt-3">
                  <LinkButton disabled={check.isPending || !!job} onClick={() => check.mutate(d.id)}>
                    Check now
                  </LinkButton>
                  <LinkButton disabled={reveal.isPending} onClick={() => reveal.mutate(d)}>
                    Show password
                  </LinkButton>
                  <LinkButton tone="red" aria-label={`Remove ${d.name}`} onClick={() => setDeleting(d)}>
                    Remove
                  </LinkButton>
                </div>
              </li>
            ))}
          </ul>
        </Card>
        <Card className="xl:col-span-4" wash="brand" title="Add a destination" icon={<Plus />}>
          <ul className="space-y-3">
            {kinds.map((k) => (
              <li key={k.kind}>
                <button
                  type="button"
                  onClick={() => setAdding(k.kind)}
                  className="flex w-full items-center gap-3 rounded-xl bg-surface p-4 text-left ring-1 ring-inset ring-line hover:ring-brand"
                >
                  <div className="min-w-0 flex-1">
                    <div className="text-sm font-medium">{k.title}</div>
                    <div className="text-xs text-ink-muted">{k.text}</div>
                  </div>
                  <Plus size={16} className="shrink-0 text-brand" aria-hidden />
                </button>
              </li>
            ))}
          </ul>
        </Card>
      </Row>
      {adding && (
        <AddDestination
          kind={adding}
          onClose={() => setAdding(undefined)}
          onCreated={(name, password, created) => {
            setAdding(undefined);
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
    </>
  );
}
