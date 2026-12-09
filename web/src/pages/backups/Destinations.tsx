import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { HardDrive, Plus, Trash2 } from "lucide-react";
import { api, BackupDestination, errorMessage, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, EmptyState, Modal, Secrets, Tile } from "../../components/ui";
import { timeAgo } from "../../format";
import { kindIcon, kindLabel, useBackups } from "./common";
import { AddDestination } from "./AddDestination";

export function Destinations() {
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
                  {d.last_check_error && <p className="text-xs text-bad-ink">{d.last_check_error}</p>}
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
