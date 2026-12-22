import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Flame, Plus, ShieldPlus, Waypoints } from "lucide-react";
import { api, errorMessage, FirewallChange, FirewallRule, FirewallRuleSpec } from "../../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Choice,
  Field,
  LinkButton,
  Modal,
  Row,
  Select,
  TableScroll,
  Td,
  Th,
  Tone,
} from "../../components/ui";
import { PendingChange, SecurityTop, ToolInstall } from "./common";

const actions: Record<FirewallRule["action"], { label: string; tone: Tone }> = {
  allow: { label: "Allow", tone: "green" },
  limit: { label: "Allow, rate-limited", tone: "brand" },
  deny: { label: "Block", tone: "red" },
  reject: { label: "Reject", tone: "red" },
};

const protoName = (p: string) => (p === "tcp" ? "TCP" : p === "udp" ? "UDP" : "TCP and UDP");

const presets: { label: string; rules: FirewallRuleSpec[] }[] = [
  {
    label: "Websites (80, 443)",
    rules: [
      {
        action: "allow",
        port: "80",
        proto: "tcp",
        from: "any",
        comment: "websites (HTTP)",
      },
      {
        action: "allow",
        port: "443",
        proto: "tcp",
        from: "any",
        comment: "websites (HTTPS)",
      },
    ],
  },
  {
    label: "Mail (25)",
    rules: [
      {
        action: "allow",
        port: "25",
        proto: "tcp",
        from: "any",
        comment: "mail (SMTP)",
      },
    ],
  },
  {
    label: "FTP (21)",
    rules: [
      {
        action: "allow",
        port: "21",
        proto: "tcp",
        from: "any",
        comment: "FTP",
      },
    ],
  },
];

function AddRule({ onAdded, locked }: { onAdded: () => void; locked: boolean }) {
  const empty: FirewallRuleSpec = { action: "allow", port: "", proto: "tcp", from: "", comment: "" };
  const [rule, setRule] = useState<FirewallRuleSpec>(empty);
  const add = useMutation({
    mutationFn: async (rules: FirewallRuleSpec[]) => {
      for (const r of rules) await api.firewallChange({ action: "add", rule: r });
    },
    onSuccess: () => {
      setRule(empty);
      onAdded();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate([
      {
        ...rule,
        from: rule.from.trim() || "any",
        port: rule.port.trim(),
        comment: rule.comment?.trim(),
      },
    ]);
  };
  return (
    <Card className="xl:col-span-4" wash="brand" title="Add a rule" icon={<ShieldPlus />}>
      {locked && <p className="mb-4 text-sm text-ink-muted">Confirm the change above first, or let it undo itself.</p>}
      <form onSubmit={submit} className="space-y-4">
        <div className="grid grid-cols-2 gap-3">
          <Field
            label="Port"
            placeholder="e.g. 21 or 6000:6010"
            value={rule.port}
            onChange={(e) => setRule({ ...rule, port: e.target.value })}
          />
          <Select
            label="Protocol"
            value={rule.proto}
            onChange={(v) => setRule({ ...rule, proto: v as FirewallRuleSpec["proto"] })}
            options={[
              { value: "tcp", label: "TCP" },
              { value: "udp", label: "UDP" },
              { value: "any", label: "TCP and UDP" },
            ]}
          />
        </div>
        <Field
          label="From"
          placeholder="Anywhere"
          value={rule.from}
          onChange={(e) => setRule({ ...rule, from: e.target.value })}
          hint="An address or network such as 203.0.113.0/24. Empty means anywhere; an empty port then needs one."
        />
        <Choice
          showLabel
          label="Action"
          value={rule.action}
          onChange={(v) => setRule({ ...rule, action: v })}
          options={[
            { value: "allow", label: "Allow" },
            { value: "limit", label: "Allow, rate-limited" },
            { value: "deny", label: "Block" },
          ]}
        />
        <Field
          label="Note"
          placeholder="Optional"
          value={rule.comment}
          onChange={(e) => setRule({ ...rule, comment: e.target.value })}
        />
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-sm text-ink-muted">Quick add</span>
          {presets.map((p) => (
            <button
              key={p.label}
              type="button"
              disabled={add.isPending || locked}
              onClick={() => add.mutate(p.rules)}
              className="rounded-full border-card border-edge bg-surface px-3 py-1 text-xs text-ink-muted hover:text-ink disabled:opacity-45"
            >
              {p.label}
            </button>
          ))}
        </div>
        {add.isError && <Alert>{errorMessage(add.error)}</Alert>}
        <Button type="submit" disabled={add.isPending || locked}>
          <Plus size={16} aria-hidden /> {add.isPending ? "Adding…" : "Add rule"}
        </Button>
      </form>
    </Card>
  );
}

export default function Firewall() {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["firewall"],
    queryFn: api.firewall,
    refetchInterval: (s) => (s.state.data?.pending ? 2000 : false),
  });
  const [confirmDelete, setConfirmDelete] = useState<FirewallRule>();
  const [added, setAdded] = useState<string[]>();
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["firewall"] });
    void qc.invalidateQueries({ queryKey: ["security"] });
  };
  const change = useMutation({
    mutationFn: (c: FirewallChange) => api.firewallChange(c),
    onSuccess: (r) => {
      setAdded(r.added);
      setConfirmDelete(undefined);
      refresh();
    },
  });

  const st = q.data;
  const top = (
    <SecurityTop
      current="firewall"
      actions={
        st?.installed &&
        (st.active ? (
          <Button variant="secondary" disabled={change.isPending} onClick={() => change.mutate({ action: "disable" })}>
            Turn off
          </Button>
        ) : (
          <Button disabled={change.isPending || !!st.pending} onClick={() => change.mutate({ action: "enable" })}>
            {change.isPending ? "Turning on…" : "Turn on"}
          </Button>
        ))
      }
      status={
        st?.installed &&
        (st.active ? (
          <Badge tone="green" dot>
            Firewall on
          </Badge>
        ) : (
          <Badge tone="red" dot>
            Firewall off
          </Badge>
        ))
      }
    />
  );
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
  if (!st.installed) {
    return (
      <>
        {top}
        <ToolInstall tool="ufw" title="Install the firewall" icon={<Flame />}>
          Once the firewall is on, only the ports you allow can be reached from the internet. SSH (port {st.ssh_port})
          and this panel (port {st.panel_port}) always stay open.
        </ToolInstall>
      </>
    );
  }
  const ask = (r: FirewallRule) =>
    r.protects ? setConfirmDelete(r) : change.mutate({ action: "delete", rule_id: r.id });
  const notes = [
    !st.active &&
      `Every service on this server can be reached from the internet. Turning the firewall on keeps SSH (port ${st.ssh_port}), this panel (port ${st.panel_port}) and websites (80 and 443) open; you then have 60 seconds to confirm, or it switches back off by itself.`,
  ].filter(Boolean);

  return (
    <>
      {top}
      {st.pending && <PendingChange pending={st.pending} />}
      {(notes.length > 0 || (added && added.length > 0) || change.isError) && (
        <Row>
          {notes.map((n) => (
            <Alert key={String(n)} tone="info">
              {n}
            </Alert>
          ))}
          {added && added.length > 0 && <Alert tone="info">Opened to keep your access: {added.join(", ")}.</Alert>}
          {change.isError && <Alert>{errorMessage(change.error)}</Alert>}
        </Row>
      )}

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          follow
          title="Rules"
          icon={<Waypoints />}
          actions={<span className="text-sm text-ink-faint">{st.active ? "In force now" : "Apply once it is on"}</span>}
        >
          {st.rules.length === 0 ? (
            <p className="text-sm text-ink-muted">
              No rules yet. Turning the firewall on adds the ones you need to keep access.
            </p>
          ) : (
            <TableScroll label="Firewall rules">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>Port</Th>
                    <Th>Protocol</Th>
                    <Th>From</Th>
                    <Th>Action</Th>
                    <Th>Note</Th>
                    <Th right>
                      <span className="sr-only">Remove</span>
                    </Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {st.rules.map((r) => (
                    <tr key={r.id}>
                      {r.supported ? (
                        <>
                          <Td className="whitespace-nowrap font-medium tabular-nums">
                            {r.app || r.port || "Every port"}
                          </Td>
                          <Td className="whitespace-nowrap text-ink-muted">{r.app ? "" : protoName(r.proto)}</Td>
                          <Td className="whitespace-nowrap tabular-nums text-ink-muted">
                            {r.from === "any" ? "Anywhere" : r.from}
                          </Td>
                          <Td>
                            <span className="flex flex-wrap items-center gap-2">
                              <Badge tone={actions[r.action].tone}>{actions[r.action].label}</Badge>
                              {r.direction === "out" && <span className="text-xs text-ink-faint">Outgoing</span>}
                            </span>
                          </Td>
                        </>
                      ) : (
                        <Td className="text-ink-muted" colSpan={4}>
                          <span className="font-mono text-xs">ufw {r.id}</span>, set up outside the panel
                        </Td>
                      )}
                      <Td className="text-ink-muted">
                        <span className="flex flex-wrap items-center gap-2">
                          {r.comment}
                          {r.protects && (
                            <Badge tone="brand">Keeps {r.protects === "ssh" ? "SSH" : "the panel"} reachable</Badge>
                          )}
                        </span>
                      </Td>
                      <Td right>
                        <LinkButton
                          tone="red"
                          aria-label={`Remove rule ${r.id}`}
                          disabled={change.isPending || !!st.pending}
                          onClick={() => ask(r)}
                        >
                          Remove
                        </LinkButton>
                      </Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
        <AddRule onAdded={refresh} locked={!!st.pending} />
      </Row>

      {confirmDelete && (
        <Modal title="Remove this rule?" onClose={() => setConfirmDelete(undefined)}>
          <div className="space-y-4">
            <Alert tone="warning">
              This rule is what keeps{" "}
              {confirmDelete.protects === "ssh" ? `SSH (port ${st.ssh_port})` : `this panel (port ${st.panel_port})`}{" "}
              reachable. Without it you may be locked out. If the panel stops answering after you remove it, the rule
              comes back by itself after 60 seconds.
            </Alert>
            <div className="flex justify-end gap-2">
              <Button variant="secondary" onClick={() => setConfirmDelete(undefined)}>
                Cancel
              </Button>
              <Button
                variant="danger"
                disabled={change.isPending}
                onClick={() =>
                  change.mutate({
                    action: "delete",
                    rule_id: confirmDelete.id,
                    force: true,
                  })
                }
              >
                Remove anyway
              </Button>
            </div>
          </div>
        </Modal>
      )}
    </>
  );
}
