import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { KeyRound, LogIn, PlugZap } from "lucide-react";
import { api, errorMessage, Site, SSHKey, SSHMode } from "../../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Field,
  LinkButton,
  Modal,
  OptionBoxes,
  Row,
  Secrets,
  TextArea,
  Toggle,
} from "../../components/ui";
import { formatDate } from "../../format";
import { useCanEdit } from "../../session";

const modes: { value: SSHMode; label: string; about: string; badge?: string }[] = [
  { value: "none", label: "No access", about: "Nobody can log in as this site." },
  {
    value: "sftp",
    label: "SFTP only",
    about: "Upload and edit files with FileZilla or WinSCP. Locked to the site's own folder.",
    badge: "Recommended",
  },
  {
    value: "shell",
    label: "SSH shell",
    about: "Command line as the site user, for git, Composer or WP-CLI. Can't read other sites.",
  },
];

const keyType = (t: string) => t.replace("ssh-", "").replace("ecdsa-sha2-", "ecdsa ");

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
        <details className="rounded-xl bg-surface-muted p-4 text-sm">
          <summary className="cursor-pointer text-ink-muted hover:text-ink">I don't have a key yet</summary>
          <div className="mt-3 space-y-2 text-xs text-ink-muted">
            <p>On Windows (PowerShell), macOS or Linux, run:</p>
            <pre className="rounded-lg bg-code p-3 font-mono text-code-ink">ssh-keygen -t ed25519</pre>
            <p>
              Press Enter to accept the defaults. Then show the public key with{" "}
              <span className="font-mono text-ink">cat ~/.ssh/id_ed25519.pub</span> (PowerShell:{" "}
              <span className="font-mono text-ink">type $HOME\.ssh\id_ed25519.pub</span>) and paste it above.
            </p>
          </div>
        </details>
        {add.isError && <Alert>{errorMessage(add.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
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
  const host = window.location.hostname;
  const details = [
    ["Protocol", access.mode === "shell" ? "SSH / SFTP" : "SFTP"],
    ["Port", String(access.port)],
    ["Host", host],
    ["Username", access.user],
  ];

  return (
    <>
      {password && (
        <Row>
          <Secrets
            title="Password for logging in"
            items={[
              { label: "Username", value: access.user },
              { label: "Password", value: password, secret: true },
            ]}
            onDismiss={() => setPassword(undefined)}
          />
        </Row>
      )}

      <Row>
        <Card title="Login access" icon={<LogIn />}>
          <OptionBoxes
            label="Login access"
            value={mode}
            options={modes.map((m) => ({ ...m, disabled: !canEdit }))}
            onChange={(m) => setDraft({ mode: m, password: m === "none" ? false : pwOn })}
            className="md:grid-cols-3"
          />
          <div className="mt-5 flex flex-wrap items-center justify-between gap-4">
            {mode !== "none" ? (
              <Toggle
                showLabel
                label="Also allow logging in with a password"
                checked={pwOn}
                disabled={!canEdit}
                onChange={(v) => setDraft({ mode, password: v })}
              />
            ) : (
              <span />
            )}
            {canEdit && (
              <div className="flex flex-wrap gap-2">
                {access.password_enabled && !dirty && (
                  <Button
                    variant="secondary"
                    disabled={save.isPending}
                    onClick={() => save.mutate({ mode: access.mode, password_enabled: true, reset_password: true })}
                  >
                    New password
                  </Button>
                )}
                <Button
                  disabled={!dirty || save.isPending}
                  onClick={() => save.mutate({ mode, password_enabled: pwOn })}
                >
                  Save access
                </Button>
              </div>
            )}
          </div>
          {save.isError && (
            <div className="mt-4">
              <Alert>{errorMessage(save.error)}</Alert>
            </div>
          )}
        </Card>
      </Row>

      <Row className="xl:grid-cols-12">
        <Card
          className={access.mode === "none" ? "xl:col-span-12" : "xl:col-span-7"}
          title="SSH keys"
          icon={<KeyRound />}
          actions={
            canEdit && (
              <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "add" })}>
                Add an SSH key
              </Button>
            )
          }
        >
          {access.keys.length === 0 ? (
            <p className="text-sm text-ink-muted">No keys yet. Each key lets one computer log in without a password.</p>
          ) : (
            <ul className="-my-4 divide-y divide-line">
              {access.keys.map((k) => (
                <li key={k.id} className="flex items-center justify-between gap-4 py-4">
                  <div className="min-w-0">
                    <div className="flex flex-wrap items-center gap-2 text-sm font-medium">
                      {k.label} <Badge>{keyType(k.type)}</Badge>
                    </div>
                    <div className="mt-1 truncate font-mono text-xs text-ink-muted">{k.fingerprint}</div>
                    <div className="mt-0.5 text-xs text-ink-faint">Added {formatDate(k.created_at)}</div>
                  </div>
                  {canEdit && (
                    <LinkButton
                      tone="red"
                      aria-label={`Remove ${k.label}`}
                      onClick={() => setDialog({ kind: "delete", key: k })}
                    >
                      Remove
                    </LinkButton>
                  )}
                </li>
              ))}
            </ul>
          )}
          {access.mode === "none" && access.keys.length > 0 && (
            <p className="mt-6 text-sm text-ink-faint">Keys are kept but unused while access is off.</p>
          )}
        </Card>
        {access.mode !== "none" && (
          <Card
            className="xl:col-span-5"
            follow
            wash={noLogin ? "warm" : "brand"}
            bodyClass="flex flex-col"
            title="Connection details"
            icon={<PlugZap />}
          >
            {noLogin && (
              <p className="mb-4 text-sm text-ink">Add an SSH key (or allow password login) so you can log in.</p>
            )}
            <dl className="grid grid-cols-2 gap-x-6 gap-y-4">
              {details.map(([k, v]) => (
                <div key={k} className="min-w-0">
                  <dt className="text-sm text-ink-muted">{k}</dt>
                  <dd className="mt-1 break-all font-mono text-[13px]">{v}</dd>
                </div>
              ))}
            </dl>
            <div className="mt-auto pt-5">
              {access.mode === "shell" ? (
                <div className="break-all rounded-xl bg-surface px-4 py-3 font-mono text-[13px] ring-1 ring-inset ring-line">
                  ssh {access.port !== 22 ? `-p ${access.port} ` : ""}
                  {access.user}@{host}
                </div>
              ) : (
                <p className="text-sm text-ink-muted">After logging in you start in the site&apos;s public folder.</p>
              )}
            </div>
          </Card>
        )}
      </Row>

      {dialog?.kind === "add" && <AddKey site={site} onClose={() => setDialog(undefined)} />}
      {dialog?.kind === "delete" && (
        <Modal
          title={`Remove ${dialog.key.label}?`}
          description="That computer can no longer log in with this key."
          onClose={() => setDialog(undefined)}
        >
          {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
          <div className="mt-4 flex justify-end gap-2">
            <Button variant="secondary" onClick={() => setDialog(undefined)}>
              Cancel
            </Button>
            <Button variant="danger" disabled={del.isPending} onClick={() => del.mutate(dialog.key)}>
              Remove key
            </Button>
          </div>
        </Modal>
      )}
    </>
  );
}
