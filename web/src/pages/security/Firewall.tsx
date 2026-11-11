import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Flame, Plus, Trash2 } from "lucide-react";
import {
  api,
  errorMessage,
  FirewallChange,
  FirewallRule,
  FirewallRuleSpec,
} from "../../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Field,
  Modal,
  Select,
} from "../../components/ui";
import { PendingChange, ToolInstall } from "./common";

const actionTone = {
  allow: "good",
  limit: "accent",
  deny: "bad",
  reject: "bad",
} as const;

function describePort(r: FirewallRule): string {
  if (r.app) return r.app;
  if (!r.port) return "Every port";
  const proto = r.proto === "any" ? "" : `/${r.proto}`;
  return `${r.port}${proto}`;
}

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
    label: "Mail (SMTP 25)",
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

function AddRule({
  onAdded,
  locked,
}: {
  onAdded: () => void;
  locked: boolean;
}) {
  const empty: FirewallRuleSpec = {
    action: "allow",
    port: "",
    proto: "tcp",
    from: "any",
    comment: "",
  };
  const [rule, setRule] = useState<FirewallRuleSpec>(empty);
  const [source, setSource] = useState<"any" | "ip">("any");
  const add = useMutation({
    mutationFn: async (rules: FirewallRuleSpec[]) => {
      for (const r of rules)
        await api.firewallChange({ action: "add", rule: r });
    },
    onSuccess: () => {
      setRule(empty);
      setSource("any");
      onAdded();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate([
      {
        ...rule,
        from: source === "any" ? "any" : rule.from.trim(),
        port: rule.port.trim(),
        comment: rule.comment?.trim(),
      },
    ]);
  };
  return (
    <Card
      title="Add a rule"
      description="Rules apply to incoming connections. Allow what should be reachable; everything else stays closed."
    >
      {locked && (
        <p className="mb-4 text-sm text-ink-muted">
          Confirm the change above first (or let it undo itself), then add
          rules.
        </p>
      )}
      <div className="mb-4 flex flex-wrap gap-2">
        <span className="self-center text-xs text-ink-faint">Quick add:</span>
        {presets.map((p) => (
          <Button
            key={p.label}
            size="sm"
            variant="secondary"
            disabled={add.isPending || locked}
            onClick={() => add.mutate(p.rules)}
          >
            <Plus size={14} aria-hidden /> {p.label}
          </Button>
        ))}
      </div>
      <form
        onSubmit={submit}
        className="grid gap-4 md:grid-cols-2 xl:grid-cols-6"
      >
        <Select
          label="Action"
          value={rule.action}
          onChange={(v) =>
            setRule({ ...rule, action: v as FirewallRuleSpec["action"] })
          }
          options={[
            { value: "allow", label: "Allow" },
            { value: "limit", label: "Allow, rate-limited" },
            { value: "deny", label: "Block" },
          ]}
        />
        <Field
          label="Port"
          placeholder="e.g. 3306 or 6000:6010"
          value={rule.port}
          onChange={(e) => setRule({ ...rule, port: e.target.value })}
          hint="Empty means every port (needs a source address)."
        />
        <Select
          label="Protocol"
          value={rule.proto}
          onChange={(v) =>
            setRule({ ...rule, proto: v as FirewallRuleSpec["proto"] })
          }
          options={[
            { value: "tcp", label: "TCP" },
            { value: "udp", label: "UDP" },
            { value: "any", label: "TCP and UDP" },
          ]}
        />
        <Select
          label="From"
          value={source}
          onChange={(v) => setSource(v as "any" | "ip")}
          options={[
            { value: "any", label: "Anywhere" },
            { value: "ip", label: "One address or network" },
          ]}
        />
        {source === "ip" ? (
          <Field
            label="Address"
            placeholder="203.0.113.7 or 203.0.113.0/24"
            value={rule.from === "any" ? "" : rule.from}
            onChange={(e) => setRule({ ...rule, from: e.target.value })}
          />
        ) : (
          <Field
            label="Note (optional)"
            placeholder="what this is for"
            value={rule.comment}
            onChange={(e) => setRule({ ...rule, comment: e.target.value })}
          />
        )}
        <div className="flex items-end">
          <Button
            type="submit"
            className="w-full"
            disabled={add.isPending || locked}
          >
            {add.isPending ? "Adding…" : "Add rule"}
          </Button>
        </div>
        {source === "ip" && (
          <div className="md:col-span-2">
            <Field
              label="Note (optional)"
              placeholder="what this is for"
              value={rule.comment}
              onChange={(e) => setRule({ ...rule, comment: e.target.value })}
            />
          </div>
        )}
      </form>
      {add.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(add.error)}</Alert>
        </div>
      )}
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

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  const st = q.data;
  if (!st) return <p className="text-sm text-ink-muted">Loading…</p>;
  if (!st.installed) {
    return (
      <ToolInstall
        tool="ufw"
        title="Install the firewall"
        icon={<Flame size={22} aria-hidden />}
      >
        Once the firewall is on, only the ports you allow can be reached from
        the internet. SSH (port {st.ssh_port}) and this panel (port{" "}
        {st.panel_port}) always stay open.
      </ToolInstall>
    );
  }
  const ask = (r: FirewallRule) =>
    r.protects
      ? setConfirmDelete(r)
      : change.mutate({ action: "delete", rule_id: r.id });

  return (
    <div className="space-y-6">
      {st.pending && <PendingChange pending={st.pending} />}
      <Card
        title={
          <span className="flex items-center gap-2">
            Firewall{" "}
            {st.active ? (
              <Badge tone="good">On</Badge>
            ) : (
              <Badge tone="bad">Off</Badge>
            )}
          </span>
        }
        description={
          st.active
            ? `Incoming connections are ${st.default_incoming === "allow" ? "allowed" : "blocked"} unless a rule says otherwise; outgoing ones are ${st.default_outgoing === "allow" ? "allowed" : "blocked"}.`
            : "Every service on this server can be reached from the internet. Turn the firewall on to allow only what you choose."
        }
        actions={
          st.active ? (
            <Button
              variant="secondary"
              disabled={change.isPending}
              onClick={() => change.mutate({ action: "disable" })}
            >
              Turn off
            </Button>
          ) : (
            <Button
              disabled={change.isPending || !!st.pending}
              onClick={() => change.mutate({ action: "enable" })}
            >
              {change.isPending ? "Turning on…" : "Turn on"}
            </Button>
          )
        }
      >
        {!st.active && (
          <Alert tone="info">
            Turning it on keeps SSH (port {st.ssh_port}), this panel (port{" "}
            {st.panel_port}) and, if the web server is installed, websites (80
            and 443) open. You then have 60 seconds to confirm; if the panel
            stops answering, it switches back off by itself.
          </Alert>
        )}
        {added && added.length > 0 && (
          <div className="mt-3">
            <Alert tone="info">
              Opened to keep your access: {added.join(", ")}.
            </Alert>
          </div>
        )}
        {change.isError && (
          <div className="mt-3">
            <Alert>{errorMessage(change.error)}</Alert>
          </div>
        )}
      </Card>

      <Card
        title="Rules"
        description={
          st.active
            ? "These rules are in force now."
            : "These rules apply once the firewall is on."
        }
        padded={false}
      >
        {st.rules.length === 0 ? (
          <p className="px-5 pb-5 text-sm text-ink-muted">
            No rules yet. Turning the firewall on adds the ones you need to keep
            access.
          </p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] text-left text-sm">
              <thead className="bg-surface-sunken text-xs font-medium text-ink-muted">
                <tr>
                  <th className="px-5 py-3 font-medium">Action</th>
                  <th className="px-5 py-3 font-medium">Port</th>
                  <th className="px-5 py-3 font-medium">From</th>
                  <th className="px-5 py-3 font-medium">Note</th>
                  <th className="px-5 py-3" />
                </tr>
              </thead>
              <tbody>
                {st.rules.map((r) => (
                  <tr key={r.id} className="border-t border-line">
                    {r.supported ? (
                      <>
                        <td className="px-5 py-3">
                          <Badge tone={actionTone[r.action] ?? "neutral"}>
                            {r.action === "limit"
                              ? "allow (limited)"
                              : r.action}
                          </Badge>
                          {r.direction === "out" && (
                            <span className="ml-2 text-xs text-ink-faint">
                              outgoing
                            </span>
                          )}
                        </td>
                        <td className="px-5 py-3 font-mono text-xs">
                          {describePort(r)}
                        </td>
                        <td className="px-5 py-3 font-mono text-xs text-ink-muted">
                          {r.from === "any" ? "Anywhere" : r.from}
                        </td>
                      </>
                    ) : (
                      <td colSpan={3} className="px-5 py-3">
                        <span className="font-mono text-xs">ufw {r.id}</span>
                        <span className="ml-2 text-xs text-ink-faint">
                          (set up outside the panel)
                        </span>
                      </td>
                    )}
                    <td className="px-5 py-3 text-ink-muted">
                      {r.comment}
                      {r.protects && (
                        <span className="ml-2">
                          <Badge tone="accent">
                            Keeps {r.protects === "ssh" ? "SSH" : "the panel"}{" "}
                            reachable
                          </Badge>
                        </span>
                      )}
                    </td>
                    <td className="px-5 py-3 text-right">
                      <Button
                        size="sm"
                        variant="ghost"
                        aria-label={`Remove rule ${r.id}`}
                        disabled={change.isPending || !!st.pending}
                        onClick={() => ask(r)}
                      >
                        <Trash2 size={15} aria-hidden />
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      <AddRule onAdded={refresh} locked={!!st.pending} />

      {confirmDelete && (
        <Modal
          title="Remove this rule?"
          onClose={() => setConfirmDelete(undefined)}
        >
          <div className="space-y-4">
            <Alert tone="warning">
              This rule is what keeps{" "}
              {confirmDelete.protects === "ssh"
                ? `SSH (port ${st.ssh_port})`
                : `this panel (port ${st.panel_port})`}{" "}
              reachable. Without it you may be locked out. If the panel stops
              answering after you remove it, the rule comes back by itself after
              60 seconds.
            </Alert>
            <div className="flex justify-end gap-2">
              <Button
                variant="secondary"
                onClick={() => setConfirmDelete(undefined)}
              >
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
    </div>
  );
}
