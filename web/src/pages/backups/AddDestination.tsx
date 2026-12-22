import { useMutation, useQuery } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Copy } from "lucide-react";
import { api, DestinationInput, DestinationKind, errorMessage } from "../../api";
import { Alert, Button, Checkbox, Choice, copyText, Field, Modal, Tile } from "../../components/ui";
import { emptyDest } from "./common";

const defaultName: Record<DestinationKind, string> = {
  local: "This server",
  s3: "Offsite storage",
  sftp: "Backup server",
};

const fresh = (k: DestinationKind): DestinationInput => ({
  ...emptyDest,
  kind: k,
  name: defaultName[k],
  path: k === "local" ? "/var/backups/skpanel" : k === "sftp" ? "/backups/" : "",
});

export function AddDestination({
  kind = "local",
  onClose,
  onCreated,
}: {
  kind?: DestinationKind;
  onClose: () => void;
  onCreated: (name: string, password: string, created: boolean) => void;
}) {
  const [d, setD] = useState<DestinationInput>(() => fresh(kind));
  const [existing, setExisting] = useState(false);
  const key = useQuery({ queryKey: ["backup-ssh-key"], queryFn: api.backupSSHKey, enabled: d.kind === "sftp" });
  const create = useMutation({
    mutationFn: () => api.createBackupDestination({ ...d, password: existing ? d.password : "" }),
    onSuccess: (r) => onCreated(r.destination.name, r.password, r.created),
  });
  const setKind = (k: DestinationKind) => setD(fresh(k));
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <Modal
      title="Add a backup destination"
      description="Backups are encrypted before they leave the server; only the repository password opens them."
      onClose={onClose}
      wide
    >
      <form onSubmit={submit} className="space-y-5">
        <Choice
          label="Destination type"
          value={d.kind}
          onChange={setKind}
          options={[
            { value: "local", label: "This server" },
            { value: "s3", label: "S3-compatible" },
            { value: "sftp", label: "SFTP server" },
          ]}
        />
        {d.kind === "local" && (
          <Alert tone="warning">
            A copy on the same server protects against mistakes and hacked websites, but not against losing the server
            or its disk. Add an offsite destination too.
          </Alert>
        )}
        <div className="grid gap-4 sm:grid-cols-2">
          <Field label="Name" value={d.name} onChange={(e) => setD({ ...d, name: e.target.value })} required />
          {d.kind === "local" && (
            <Field
              label="Folder"
              value={d.path}
              onChange={(e) => setD({ ...d, path: e.target.value })}
              hint="An absolute path, e.g. /var/backups/skpanel or a mounted disk."
              required
            />
          )}
        </div>
        {d.kind === "s3" && (
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label="Endpoint"
              placeholder="s3.eu-central-1.amazonaws.com"
              value={d.endpoint}
              onChange={(e) => setD({ ...d, endpoint: e.target.value })}
              hint="Amazon S3, Backblaze B2, Wasabi, Cloudflare R2, MinIO…"
              required
            />
            <Field label="Bucket" value={d.bucket} onChange={(e) => setD({ ...d, bucket: e.target.value })} required />
            <Field
              label="Access key"
              value={d.access_key}
              onChange={(e) => setD({ ...d, access_key: e.target.value })}
              autoComplete="off"
              required
            />
            <Field
              label="Secret key"
              type="password"
              value={d.secret_key}
              onChange={(e) => setD({ ...d, secret_key: e.target.value })}
              autoComplete="new-password"
              required
            />
            <Field
              label="Folder in the bucket (optional)"
              placeholder="server1"
              value={d.path}
              onChange={(e) => setD({ ...d, path: e.target.value })}
            />
            <Field
              label="Region (optional)"
              placeholder="eu-central-1"
              value={d.region}
              onChange={(e) => setD({ ...d, region: e.target.value })}
            />
          </div>
        )}
        {d.kind === "sftp" && (
          <>
            <div className="grid gap-4 sm:grid-cols-3">
              <Field
                label="Server"
                placeholder="backup.example.com"
                value={d.host}
                onChange={(e) => setD({ ...d, host: e.target.value })}
                required
              />
              <Field
                label="Port"
                type="number"
                min={1}
                max={65535}
                value={d.port}
                onChange={(e) => setD({ ...d, port: Number(e.target.value) })}
              />
              <Field label="User" value={d.user} onChange={(e) => setD({ ...d, user: e.target.value })} required />
            </div>
            <Field
              label="Folder on the server"
              value={d.path}
              onChange={(e) => setD({ ...d, path: e.target.value })}
              hint="Absolute (/backups/server1) or relative to the user's home (server1)."
              required
            />
            <Tile className="space-y-2">
              <div className="text-sm font-medium">Allow this server's key on the SFTP server</div>
              <p className="text-xs text-ink-muted">
                Add this line to <span className="font-mono">~/.ssh/authorized_keys</span> of that user before you save.
              </p>
              {key.isError && <Alert>{errorMessage(key.error)}</Alert>}
              {key.data && (
                <div className="flex items-start gap-2">
                  <code className="min-w-0 flex-1 break-all rounded-control border border-line bg-surface px-3 py-2 font-mono text-xs">
                    {key.data.public_key}
                  </code>
                  <Button size="sm" variant="secondary" onClick={() => void copyText(key.data.public_key)}>
                    <Copy size={14} aria-hidden /> Copy
                  </Button>
                </div>
              )}
            </Tile>
          </>
        )}
        <div className="space-y-2">
          <Checkbox
            label="This destination already holds backups from the panel (connect them)"
            checked={existing}
            onChange={setExisting}
          />
          {existing && (
            <Field
              label="Repository password"
              type="password"
              value={d.password}
              onChange={(e) => setD({ ...d, password: e.target.value })}
              hint="The password shown when the destination was first set up."
              required
            />
          )}
        </div>
        {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={create.isPending}>
            {create.isPending ? "Connecting…" : "Connect and save"}
          </Button>
        </div>
      </form>
    </Modal>
  );
}
