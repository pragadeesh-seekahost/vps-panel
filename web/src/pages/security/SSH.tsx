import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Terminal } from "lucide-react";
import { api, ApiError, errorMessage, SSHDSettings } from "../../api";
import { Alert, Badge, Button, Card, Checkbox, Field, Select, Tile } from "../../components/ui";

const rootLabels: Record<string, string> = {
  yes: "Password or key",
  "prohibit-password": "Key only",
  "without-password": "Key only",
  "forced-commands-only": "Key only (commands)",
  no: "Not allowed",
};

export default function SSHServer() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["ssh-server"], queryFn: api.sshServer });
  const [s, setS] = useState<SSHDSettings>({});
  const [port, setPort] = useState("");
  const [force, setForce] = useState(false);
  useEffect(() => {
    if (q.data) {
      setS(q.data.managed);
      setPort(q.data.managed.port ? String(q.data.managed.port) : "");
    }
  }, [q.data]);
  const save = useMutation({
    mutationFn: () => api.sshServerApply({ ...s, port: port.trim() ? Number(port) : undefined }, force),
    onSuccess: () => {
      setForce(false);
      void qc.invalidateQueries({ queryKey: ["ssh-server"] });
      void qc.invalidateQueries({ queryKey: ["security"] });
      void qc.invalidateQueries({ queryKey: ["firewall"] });
    },
  });

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  const st = q.data;
  if (!st) return <p className="text-sm text-ink-muted">Loading…</p>;
  if (!st.installed) {
    return (
      <Card>
        <p className="text-sm text-ink-muted">No SSH server (openssh-server) is installed on this server.</p>
      </Card>
    );
  }
  const noKeyConflict =
    save.error instanceof ApiError && save.error.status === 409 && /SSH key/.test(save.error.message);
  const newPort = port.trim() ? Number(port) : st.port;
  const portChanging = newPort !== st.port;

  return (
    <div className="space-y-6">
      <div className="grid gap-4 md:grid-cols-4">
        <Tile>
          <div className="text-xs text-ink-faint">Port</div>
          <div className="mt-1 text-lg font-semibold tabular-nums">{st.port}</div>
        </Tile>
        <Tile>
          <div className="text-xs text-ink-faint">Root login</div>
          <div className="mt-1 text-sm font-medium">{rootLabels[st.permit_root_login] ?? st.permit_root_login}</div>
        </Tile>
        <Tile>
          <div className="text-xs text-ink-faint">Password login</div>
          <div className="mt-1 text-sm font-medium">{st.password_auth ? "Allowed" : "Keys only"}</div>
        </Tile>
        <Tile>
          <div className="text-xs text-ink-faint">Keys for root</div>
          <div className="mt-1 text-lg font-semibold tabular-nums">{st.root_keys}</div>
        </Tile>
      </div>

      <Card
        title="SSH settings"
        info="Server-wide settings for SSH. Website users' SFTP access is set per website and is not affected."
      >
        <div className="grid gap-4 md:grid-cols-3">
          <Select
            label="Root can log in with"
            value={s.permit_root_login ?? ""}
            onChange={(v) => setS({ ...s, permit_root_login: v as SSHDSettings["permit_root_login"] })}
            options={[
              { value: "", label: `Server default (${rootLabels[st.permit_root_login] ?? st.permit_root_login})` },
              { value: "prohibit-password", label: "Key only (recommended)" },
              { value: "yes", label: "Password or key" },
              { value: "no", label: "Not allowed" },
            ]}
          />
          <Select
            label="Password login for other accounts"
            value={s.password_auth ?? ""}
            onChange={(v) => setS({ ...s, password_auth: v as SSHDSettings["password_auth"] })}
            options={[
              { value: "", label: `Server default (${st.password_auth ? "allowed" : "keys only"})` },
              { value: "no", label: "Keys only (recommended)" },
              { value: "yes", label: "Allowed" },
            ]}
          />
          <Field
            label="Port"
            type="number"
            min={1}
            max={65535}
            placeholder={String(st.port)}
            value={port}
            onChange={(e) => setPort(e.target.value)}
            hint="Leave empty to keep the current port."
          />
        </div>
        {st.root_keys === 0 && (
          <div className="mt-4">
            <Alert tone="warning">
              Root has no SSH key on this server. Add your public key to{" "}
              <span className="font-mono">/root/.ssh/authorized_keys</span> before switching root to keys only, or you
              will need the VNC console to get back in.
            </Alert>
          </div>
        )}
        {portChanging && (
          <div className="mt-4">
            <Alert tone="info">
              After saving, connect with <span className="font-mono">ssh -p {newPort} root@your-server</span>. The
              firewall opens the new port first (if it is on), and sessions already open stay connected.
            </Alert>
          </div>
        )}
        {save.isError && (
          <div className="mt-4 space-y-3">
            <Alert>{errorMessage(save.error)}</Alert>
            {noKeyConflict && (
              <Checkbox
                label="I can still get in another way (another account with a key, or the VNC console). Change it anyway."
                checked={force}
                onChange={setForce}
              />
            )}
          </div>
        )}
        {save.isSuccess && (
          <div className="mt-4">
            <Alert tone="success">Saved. The SSH server checked and applied the new settings.</Alert>
          </div>
        )}
        <div className="mt-4 flex justify-end">
          <Button disabled={save.isPending} onClick={() => save.mutate()}>
            {save.isPending ? "Applying…" : "Save SSH settings"}
          </Button>
        </div>
      </Card>

      <Card title="Who is connected" info="SSH sessions open right now." padded={false}>
        {st.sessions.length === 0 ? (
          <p className="px-5 pb-5 text-sm text-ink-muted">Nobody is connected over SSH.</p>
        ) : (
          <ul>
            {st.sessions.map((x, i) => (
              <li key={i} className="flex items-center gap-3 border-t border-line px-5 py-3 text-sm first:border-t-0">
                <Terminal size={16} className="text-ink-faint" aria-hidden />
                <span className="font-medium">{x.user}</span>
                <span className="font-mono text-xs text-ink-muted">{x.from}</span>
                <span className="ml-auto text-xs text-ink-faint">since {x.since}</span>
                {x.user === "root" && <Badge tone="warn">root</Badge>}
              </li>
            ))}
          </ul>
        )}
      </Card>
    </div>
  );
}
