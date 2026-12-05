import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, ReactNode, useState } from "react";
import { FolderLock, KeyRound, Plus, Terminal, Trash2, Ban } from "lucide-react";
import { api, errorMessage, Site, SSHAccess, SSHKey, SSHMode } from "../../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  EmptyState,
  Field,
  Modal,
  Secrets,
  TextArea,
  Tile,
} from "../../components/ui";
import { formatDateTime } from "../../format";
import { useCanEdit } from "../../session";

const modes: { id: SSHMode; title: string; text: string; icon: ReactNode }[] = [
  { id: "none", title: "No access", text: "Nobody can log in as this site.", icon: <Ban size={18} aria-hidden /> },
  {
    id: "sftp",
    title: "SFTP only",
    text: "Upload and edit files with FileZilla or WinSCP. Locked to the site's own folder.",
    icon: <FolderLock size={18} aria-hidden />,
  },
  {
    id: "shell",
    title: "SSH shell",
    text: "Command line as the site user, for git, Composer or WP-CLI. Can't read other sites.",
    icon: <Terminal size={18} aria-hidden />,
  },
];

function ModePicker({ value, onChange }: { value: SSHMode; onChange: (m: SSHMode) => void }) {
  return (
    <div role="radiogroup" aria-label="Login access" className="grid gap-3 md:grid-cols-3">
      {modes.map((m) => {
        const active = m.id === value;
        return (
          <button
            key={m.id}
            type="button"
            role="radio"
            aria-checked={active}
            onClick={() => onChange(m.id)}
            className={`rounded-control border p-4 text-left transition-colors ${active ? "border-accent/60 bg-accent/10" : "border-line bg-surface-sunken hover:border-line-strong"}`}
          >
            <div
              className={`flex items-center gap-2 text-sm font-medium ${active ? "text-accent-strong" : "text-ink"}`}
            >
              {m.icon}
              {m.title}
              {m.id === "sftp" && <Badge tone="accent">Recommended</Badge>}
            </div>
            <p className="mt-1.5 text-xs text-ink-muted">{m.text}</p>
          </button>
        );
      })}
    </div>
  );
}

function ConnectionDetails({ access }: { access: SSHAccess }) {
  const host = window.location.hostname;
  const rows = [
    { label: "Protocol", value: access.mode === "shell" ? "SSH / SFTP" : "SFTP" },
    { label: "Host", value: host },
    { label: "Port", value: String(access.port) },
    { label: "Username", value: access.user },
  ];
  return (
    <div className="space-y-3">
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
        {rows.map((r) => (
          <Tile key={r.label}>
            <div className="text-xs text-ink-muted">{r.label}</div>
            <div className="mt-1 break-all font-mono text-sm">{r.value}</div>
          </Tile>
        ))}
      </div>
      {access.mode === "shell" && (
        <p className="text-xs text-ink-muted">
          From a terminal:{" "}
          <span className="font-mono text-ink">
            ssh {access.port !== 22 ? `-p ${access.port} ` : ""}
            {access.user}@{host}
          </span>
        </p>
      )}
      {access.mode === "sftp" && (
        <p className="text-xs text-ink-muted">
          After logging in you start in the site's public folder (the files visitors see).
        </p>
      )}
    </div>
  );
}

function AddKey({ site, onClose }: { site: Site; onClose: () => void }) {
  const qc = useQueryClient();
  const [label, setLabel] = useState("");
  const [key, setKey] = useState("");
  const add = useMutation({
    mutationFn: () => api.addSSHKey(site.id, label, key),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["ssh", site.id] });
      onClose();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  return (
    <Modal
      title="Add an SSH key"
      description="Paste the public key (the .pub file). Keep the private key on your computer."
      onClose={onClose}
      wide
    >
      <form onSubmit={submit} className="space-y-5">
        <Field
          label="Name"
          placeholder="My laptop"
          value={label}
          maxLength={100}
          onChange={(e) => setLabel(e.target.value)}
        />
        <TextArea
          label="Public key"
          value={key}
          onChange={setKey}
          rows={4}
          placeholder="ssh-ed25519 AAAAC3Nza… you@laptop"
        />
        <details className="rounded-control border border-line bg-surface-sunken p-3 text-sm">
          <summary className="cursor-pointer text-ink-muted hover:text-ink">I don't have a key yet</summary>
          <div className="mt-3 space-y-2 text-xs text-ink-muted">
            <p>On Windows (PowerShell), macOS or Linux, run:</p>
            <pre className="rounded-control border border-line bg-surface p-2 font-mono text-ink">
              ssh-keygen -t ed25519
            </pre>
            <p>
              Press Enter to accept the defaults. Then show the public key with{" "}
              <span className="font-mono text-ink">cat ~/.ssh/id_ed25519.pub</span> (PowerShell:{" "}
              <span className="font-mono text-ink">type $HOME\.ssh\id_ed25519.pub</span>) and paste it above.
            </p>
          </div>
        </details>
        {add.isError && <Alert>{errorMessage(add.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!key.trim() || add.isPending}>
            Add key
          </Button>
        </div>
      </form>
    </Modal>
  );
}

export default function Access({ site }: { site: Site }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const q = useQuery({ queryKey: ["ssh", site.id], queryFn: () => api.ssh(site.id) });
  const [draft, setDraft] = useState<{ mode: SSHMode; password: boolean }>();
  const [password, setPassword] = useState<string>();
  const [dialog, setDialog] = useState<{ kind: "add" } | { kind: "delete"; key: SSHKey }>();

  const save = useMutation({
    mutationFn: (b: { mode: SSHMode; password_enabled: boolean; reset_password?: boolean }) =>
      api.updateSSH(site.id, b),
    onSuccess: (r) => {
      if (r.password) setPassword(r.password);
      setDraft(undefined);
      void qc.invalidateQueries({ queryKey: ["ssh", site.id] });
      void qc.invalidateQueries({ queryKey: ["site", site.id] });
    },
  });
  const del = useMutation({
    mutationFn: (k: SSHKey) => api.deleteSSHKey(site.id, k.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["ssh", site.id] });
      setDialog(undefined);
    },
  });

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!q.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  const access = q.data;
  if (!access.installed) return <Alert>The SSH server is not installed on this server.</Alert>;

  const mode = draft?.mode ?? access.mode;
  const pwOn = draft?.password ?? access.password_enabled;
  const dirty = mode !== access.mode || pwOn !== access.password_enabled;
  const noLogin = access.mode !== "none" && access.keys.length === 0 && !access.password_enabled;

  return (
    <div className="space-y-6">
      {password && (
        <Secrets
          title="Password for logging in"
          items={[
            { label: "Username", value: access.user },
            { label: "Password", value: password, secret: true },
          ]}
          onDismiss={() => setPassword(undefined)}
        />
      )}

      <Card
        title="Login access"
        info={`Log in as the site's own user, ${access.user}. It can only touch this site's files.`}
      >
        <div className={`space-y-5 ${canEdit ? "" : "pointer-events-none opacity-70"}`} aria-disabled={!canEdit}>
          <ModePicker value={mode} onChange={(m) => setDraft({ mode: m, password: m === "none" ? false : pwOn })} />
          {mode !== "none" && (
            <div className="rounded-control border border-line bg-surface-sunken p-4">
              <Checkbox
                label="Also allow logging in with a password"
                checked={pwOn}
                onChange={(v) => setDraft({ mode, password: v })}
              />
              <p className="mt-1.5 pl-6 text-xs text-ink-muted">
                SSH keys are safer. A strong password is generated for you and shown once.
              </p>
            </div>
          )}
          {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
          <div className={`flex flex-wrap gap-2 ${canEdit ? "" : "hidden"}`}>
            <Button disabled={!dirty || save.isPending} onClick={() => save.mutate({ mode, password_enabled: pwOn })}>
              Save access
            </Button>
            {access.password_enabled && !dirty && (
              <Button
                variant="secondary"
                disabled={save.isPending}
                onClick={() => save.mutate({ mode: access.mode, password_enabled: true, reset_password: true })}
              >
                <KeyRound size={16} aria-hidden /> New password
              </Button>
            )}
          </div>
        </div>
      </Card>

      {access.mode !== "none" && (
        <Card title="Connection details">
          {noLogin && (
            <div className="mb-4">
              <Alert tone="warning">Add an SSH key below (or allow password login) so you can log in.</Alert>
            </div>
          )}
          <ConnectionDetails access={access} />
        </Card>
      )}

      <Card
        title="SSH keys"
        info={
          access.mode === "none"
            ? "Keys are kept but unused while access is off."
            : "Each key lets one computer log in without a password."
        }
        actions={
          canEdit && (
            <Button variant="secondary" onClick={() => setDialog({ kind: "add" })}>
              <Plus size={16} aria-hidden /> Add key
            </Button>
          )
        }
      >
        {access.keys.length === 0 ? (
          <EmptyState icon={<KeyRound size={22} aria-hidden />} title="No keys yet" />
        ) : (
          <ul className="divide-y divide-line">
            {access.keys.map((k) => (
              <li key={k.id} className="flex flex-wrap items-center justify-between gap-3 py-3.5">
                <div className="flex min-w-0 items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-control bg-surface-raised text-ink-muted">
                    <KeyRound size={17} aria-hidden />
                  </span>
                  <div className="min-w-0">
                    <div className="flex items-center gap-2 text-sm font-medium">
                      {k.label} <Badge>{k.type.replace("ssh-", "").replace("ecdsa-sha2-", "ecdsa ")}</Badge>
                    </div>
                    <div className="truncate font-mono text-xs text-ink-muted">{k.fingerprint}</div>
                    <div className="text-xs text-ink-faint">Added {formatDateTime(k.created_at)}</div>
                  </div>
                </div>
                {canEdit && (
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={`Remove ${k.label}`}
                    onClick={() => setDialog({ kind: "delete", key: k })}
                  >
                    <Trash2 size={14} aria-hidden />
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
      </Card>

      {dialog?.kind === "add" && <AddKey site={site} onClose={() => setDialog(undefined)} />}
      {dialog?.kind === "delete" && (
        <Modal
          title={`Remove ${dialog.key.label}?`}
          description="That computer can no longer log in with this key."
          onClose={() => setDialog(undefined)}
        >
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={() => setDialog(undefined)}>
              Cancel
            </Button>
            <Button variant="danger" disabled={del.isPending} onClick={() => del.mutate(dialog.key)}>
              Remove key
            </Button>
          </div>
        </Modal>
      )}
    </div>
  );
}
