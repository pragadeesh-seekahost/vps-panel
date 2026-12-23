import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { KeyRound, MonitorSmartphone, ShieldAlert, TerminalSquare } from "lucide-react";
import { api, ApiError, errorMessage, SSHDSettings } from "../../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Checkbox,
  Choice,
  Detail,
  Details,
  Row,
  TableScroll,
  Td,
  Th,
} from "../../components/ui";
import { keyTypeLabel } from "../../format";
import { SecurityTop } from "./common";

type RootLogin = "prohibit-password" | "yes" | "no";

/** sshd's own words for root login, folded into the three choices the panel offers. */
function effectiveRoot(v: string): RootLogin {
  if (v === "yes") return "yes";
  if (v === "no") return "no";
  return "prohibit-password";
}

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
  const done = () => {
    setForce(false);
    void qc.invalidateQueries({ queryKey: ["ssh-server"] });
    void qc.invalidateQueries({ queryKey: ["security"] });
    void qc.invalidateQueries({ queryKey: ["firewall"] });
  };
  const save = useMutation({
    mutationFn: (settings: SSHDSettings) => api.sshServerApply(settings, force),
    onSuccess: done,
  });
  const st = q.data;

  const top = <SecurityTop current="ssh" />;
  if (q.isError)
    return (
      <>
        {top}
        <Row>
          <Alert>{errorMessage(q.error)}</Alert>
        </Row>
      </>
    );
  if (!st) return top;
  if (!st.installed)
    return (
      <>
        {top}
        <Row>
          <Card title="SSH" icon={<TerminalSquare />}>
            <p className="text-sm text-ink-muted">No SSH server (openssh-server) is installed on this server.</p>
          </Card>
        </Row>
      </>
    );

  const noKeyConflict =
    save.error instanceof ApiError && save.error.status === 409 && /SSH key/.test(save.error.message);
  const newPort = port.trim() ? Number(port) : st.port;
  const form: SSHDSettings = { ...s, port: port.trim() ? Number(port) : undefined };
  const root = s.permit_root_login || effectiveRoot(st.permit_root_login);
  const passwords = s.password_auth ? s.password_auth === "yes" : st.password_auth;
  const keyCount = `${st.root_keys.length} SSH key${st.root_keys.length === 1 ? "" : "s"}`;

  return (
    <>
      {top}
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="SSH settings" icon={<TerminalSquare />} bodyClass="flex flex-col">
          <Details>
            <Detail k="Root can log in with">
              <Choice
                label="Root can log in with"
                value={root}
                onChange={(v) => setS({ ...s, permit_root_login: v })}
                options={[
                  { value: "prohibit-password", label: "Keys only" },
                  { value: "yes", label: "Password or key" },
                  { value: "no", label: "Not allowed" },
                ]}
              />
            </Detail>
            <Detail k="Other accounts">
              <Choice
                label="Password login for other accounts"
                value={passwords ? "yes" : "no"}
                onChange={(v) => setS({ ...s, password_auth: v })}
                options={[
                  { value: "no", label: "Keys only" },
                  { value: "yes", label: "Password or key" },
                ]}
              />
            </Detail>
            <Detail k="Port">
              <input
                aria-label="SSH port"
                type="number"
                min={1}
                max={65535}
                placeholder={String(st.port)}
                value={port}
                onChange={(e) => setPort(e.target.value)}
                className="h-8 w-24 rounded-control border-card border-edge bg-surface px-2.5 text-right text-sm tabular-nums focus:border-brand focus:outline-none"
              />
            </Detail>
          </Details>
          <div className="space-y-3 pt-4">
            {newPort !== st.port && (
              <Alert tone="info">
                After saving, connect with <span className="font-mono">ssh -p {newPort} root@your-server</span>. The
                firewall opens the new port first, and sessions already open stay connected.
              </Alert>
            )}
            {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
            {save.isError && noKeyConflict && (
              <Checkbox
                label="I can still get in another way (another account with a key, or the VNC console). Change it anyway."
                checked={force}
                onChange={setForce}
              />
            )}
            {save.isSuccess && (
              <Alert tone="success">Saved. The SSH server checked and applied the new settings.</Alert>
            )}
          </div>
          <div className="mt-auto pt-5">
            <Button variant="secondary" disabled={save.isPending} onClick={() => save.mutate(form)}>
              {save.isPending ? "Applying…" : "Save SSH settings"}
            </Button>
          </div>
        </Card>

        {st.password_auth ? (
          <Card
            className="xl:col-span-5"
            follow
            wash="warm"
            title="Passwords still work"
            icon={<ShieldAlert />}
            bodyClass="flex flex-col"
          >
            <p className="text-sm text-ink-muted">
              {st.root_keys.length > 0
                ? `Accounts can still log in with a password, which bots try all day. Root has ${keyCount}, so switching to keys only does not lock you out.`
                : "Accounts can still log in with a password, which bots try all day. Root has no SSH key yet: add your public key to /root/.ssh/authorized_keys first, or you will need the VNC console to get back in."}
            </p>
            <div className="mt-auto pt-5">
              <Button
                disabled={save.isPending || st.root_keys.length === 0}
                onClick={() => save.mutate({ ...form, password_auth: "no" })}
              >
                Switch to keys only
              </Button>
            </div>
          </Card>
        ) : (
          <Card className="xl:col-span-5" follow wash="brand" title="Keys only" icon={<KeyRound />}>
            <p className="text-sm text-ink-muted">
              SSH accepts keys, not passwords, so password guessing cannot get in. Website users' SFTP access is set on
              each website.
            </p>
          </Card>
        )}
      </Row>

      <Row>
        <Card
          title="Keys for root"
          icon={<KeyRound />}
          actions={<span className="text-sm text-ink-faint">{keyCount}</span>}
        >
          {st.root_keys.length === 0 ? (
            <p className="text-sm text-ink-muted">
              Root has no SSH key. Add your public key to /root/.ssh/authorized_keys to log in without a password.
            </p>
          ) : (
            <TableScroll label="Keys for root">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>Name</Th>
                    <Th className="hidden sm:table-cell">Type</Th>
                    <Th>Fingerprint</Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {st.root_keys.map((k, i) => (
                    <tr key={i}>
                      <Td className="font-medium [overflow-wrap:anywhere]">
                        {k.comment || <span className="font-normal text-ink-faint">No name</span>}
                      </Td>
                      <Td className="hidden sm:table-cell">
                        <Badge>{keyTypeLabel(k.type, k.bits)}</Badge>
                      </Td>
                      <Td className="font-mono text-xs text-ink-muted [overflow-wrap:anywhere]">{k.fingerprint}</Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
      </Row>

      <Row>
        <Card
          title="Who is connected"
          icon={<MonitorSmartphone />}
          actions={
            <span className="text-sm text-ink-faint">
              {st.sessions.length} session{st.sessions.length === 1 ? "" : "s"}
            </span>
          }
        >
          {st.sessions.length === 0 ? (
            <p className="text-sm text-ink-muted">Nobody is connected over SSH.</p>
          ) : (
            <TableScroll label="SSH sessions">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>Account</Th>
                    <Th>From</Th>
                    <Th right>Since</Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {st.sessions.map((x, i) => (
                    <tr key={i}>
                      <Td className="font-medium">{x.user}</Td>
                      <Td className="tabular-nums text-ink-muted">{x.from}</Td>
                      <Td right className="whitespace-nowrap text-ink-muted">
                        {x.since}
                      </Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
      </Row>
    </>
  );
}
