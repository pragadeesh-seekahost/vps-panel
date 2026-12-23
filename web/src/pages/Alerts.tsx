import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { BellRing, CheckCircle2, ListChecks, Plus, Siren } from "lucide-react";
import { AlertChannel, AlertEvent, AlertRule, api, ChannelConfig, ChannelKind, errorMessage } from "../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  Choice,
  Field,
  LinkButton,
  Modal,
  PageHeader,
  Row,
  Select,
  TableScroll,
  Td,
  Th,
  Toggle,
} from "../components/ui";
import { formatDateTime, formatDuration, timeAgo } from "../format";

const severityTone = (s: AlertEvent["severity"]) => (s === "critical" ? "red" : "amber");
const severityName = (s: AlertEvent["severity"]) => (s === "critical" ? "Critical" : "Warning");

function ActiveAlerts() {
  const q = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, refetchInterval: 30_000 });
  const active = q.data?.active ?? [];
  return (
    <Card
      title="Active alerts"
      icon={<Siren />}
      actions={
        q.data && (
          <Badge tone={active.length ? (active.some((e) => e.severity === "critical") ? "red" : "amber") : "green"}>
            {active.length || "None"}
          </Badge>
        )
      }
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && active.length === 0 && <p className="text-sm text-ink-muted">Nothing needs attention.</p>}
      {active.length > 0 && (
        <ul className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {active.map((e) => {
            const red = e.severity === "critical";
            return (
              <li
                key={e.id}
                className={`flex gap-4 rounded-xl border-card bg-gradient-to-br via-surface to-surface p-4 ${red ? "border-red/25 from-red-soft/70" : "border-amber/25 from-amber-soft/70"}`}
              >
                <span className={`w-[3px] shrink-0 rounded-full ${red ? "bg-red" : "bg-amber"}`} aria-hidden />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-md font-medium">{e.rule}</span>
                    <Badge tone={severityTone(e.severity)}>{severityName(e.severity)}</Badge>
                  </div>
                  <p className="mt-1 text-sm text-ink-muted [overflow-wrap:anywhere]">{e.message || e.subject}</p>
                  <p className="mt-2 text-xs text-ink-faint" title={formatDateTime(e.started_at)}>
                    Started {timeAgo(e.started_at)}
                  </p>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </Card>
  );
}

function Resolved() {
  const q = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, refetchInterval: 30_000 });
  const recent = (q.data?.recent ?? []).filter((e) => e.state === "resolved").slice(0, 12);
  return (
    <Card className="xl:flex-1" follow title="Recently resolved" icon={<CheckCircle2 />}>
      {q.data && recent.length === 0 && <p className="text-sm text-ink-muted">No alerts yet.</p>}
      <ul className="divide-y divide-line">
        {recent.map((e) => (
          <li key={e.id} className="flex items-start justify-between gap-4 py-3 first:pt-0">
            <div className="min-w-0">
              <div className="text-sm font-medium">{e.rule}</div>
              {e.subject && <div className="truncate text-sm text-ink-muted">{e.subject}</div>}
            </div>
            <div className="shrink-0 text-right">
              <div className="text-sm text-ink-muted">{e.resolved_at ? timeAgo(e.resolved_at) : ""}</div>
              {e.resolved_at && (
                <div className="text-xs text-ink-faint">
                  lasted{" "}
                  {formatDuration(
                    Math.max(
                      1,
                      Math.round((new Date(e.resolved_at).getTime() - new Date(e.started_at).getTime()) / 1000),
                    ),
                  )}
                </div>
              )}
            </div>
          </li>
        ))}
      </ul>
    </Card>
  );
}

/** A small bordered number box with its unit. */
function Num({
  label,
  value,
  unit,
  onChange,
  max,
  step,
}: {
  label: string;
  value: string;
  unit: string;
  onChange: (v: string) => void;
  max: number;
  step?: string;
}) {
  return (
    <span className="inline-flex h-8 items-center gap-1.5 rounded-control border-card border-edge px-2.5 text-sm tabular-nums focus-within:border-brand">
      <input
        aria-label={label}
        type="number"
        min={0}
        max={max}
        step={step}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="w-10 bg-transparent text-ink focus:outline-none [appearance:textfield] [&::-webkit-inner-spin-button]:appearance-none"
      />
      <span className="text-ink-faint">{unit}</span>
    </span>
  );
}

function RuleRow({ rule }: { rule: AlertRule }) {
  const qc = useQueryClient();
  const [threshold, setThreshold] = useState(String(rule.threshold));
  const [minutes, setMinutes] = useState(String(rule.for_seconds / 60));
  const save = useMutation({
    mutationFn: (enabled: boolean) =>
      api.updateAlertRule(rule.id, {
        enabled,
        threshold: Number(threshold),
        for_seconds: Math.round(Number(minutes) * 60),
      }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["alert-rules"] }),
  });
  const dirty = Number(threshold) !== rule.threshold || Math.round(Number(minutes) * 60) !== rule.for_seconds;
  return (
    <tr className="align-middle">
      <Td className="font-medium">{rule.name}</Td>
      <Td className="py-3">
        <span className="inline-flex items-center gap-2 whitespace-nowrap text-ink-muted">
          {rule.kind === "metric" ? (
            <>
              <span>Above</span>
              <Num label={`${rule.name} threshold`} value={threshold} unit="%" onChange={setThreshold} max={100} />
            </>
          ) : (
            <span>A service stops</span>
          )}
          <span>for</span>
          <Num
            label={`${rule.name} duration in minutes`}
            value={minutes}
            unit="min"
            onChange={setMinutes}
            max={1440}
            step="0.5"
          />
          {dirty && (
            <LinkButton disabled={save.isPending} onClick={() => save.mutate(rule.enabled)}>
              Save
            </LinkButton>
          )}
        </span>
        {save.isError && <div className="mt-2 text-xs text-red">{errorMessage(save.error)}</div>}
      </Td>
      <Td>
        <Badge tone={severityTone(rule.severity)}>{severityName(rule.severity)}</Badge>
      </Td>
      <Td right>
        <span className="inline-flex">
          <Toggle label={`${rule.name} on`} checked={rule.enabled} onChange={(v) => save.mutate(v)} />
        </span>
      </Td>
    </tr>
  );
}

function Rules() {
  const q = useQuery({ queryKey: ["alert-rules"], queryFn: api.alertRules });
  return (
    <Card className="xl:col-span-8" title="Alert rules" icon={<ListChecks />}>
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && (
        <TableScroll label="Alert rules">
          <table className="w-full">
            <thead className="border-b border-line">
              <tr>
                <Th>Rule</Th>
                <Th>Alert when</Th>
                <Th>Severity</Th>
                <Th right>On</Th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {q.data.rules.map((r) => (
                <RuleRow key={`${r.id}-${r.threshold}-${r.for_seconds}-${r.enabled}`} rule={r} />
              ))}
            </tbody>
          </table>
        </TableScroll>
      )}
    </Card>
  );
}

const KINDS: { value: ChannelKind; label: string }[] = [
  { value: "email", label: "Email" },
  { value: "telegram", label: "Telegram" },
  { value: "slack", label: "Slack" },
  { value: "discord", label: "Discord" },
  { value: "webhook", label: "Webhook" },
];

function AddChannel({ onDone }: { onDone: () => void }) {
  const qc = useQueryClient();
  const [kind, setKind] = useState<ChannelKind>("email");
  const [name, setName] = useState("");
  const [c, setC] = useState<ChannelConfig & { toText?: string }>({ port: 587, security: "starttls" });
  const set = (patch: Partial<typeof c>) => setC({ ...c, ...patch });
  const add = useMutation({
    mutationFn: () => {
      const { toText, ...config } = c;
      if (kind === "email") config.to = (toText ?? "").split(/[,\s]+/).filter(Boolean);
      return api.addAlertChannel({ kind, name: name || KINDS.find((k) => k.value === kind)!.label, config });
    },
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["alert-channels"] });
      onDone();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    add.mutate();
  };
  return (
    <form onSubmit={submit} className="space-y-4">
      <Choice label="Channel type" value={kind} onChange={setKind} options={KINDS} />
      <Field label="Name" placeholder="e.g. My email" value={name} onChange={(e) => setName(e.target.value)} />
      {kind === "email" && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            label="SMTP server"
            placeholder="smtp.gmail.com"
            required
            value={c.host ?? ""}
            onChange={(e) => set({ host: e.target.value })}
          />
          <div className="grid grid-cols-2 gap-3">
            <Field
              label="Port"
              type="number"
              required
              value={c.port ?? 587}
              onChange={(e) => set({ port: Number(e.target.value) })}
            />
            <Select
              label="Security"
              value={c.security ?? "starttls"}
              onChange={(v) => set({ security: v })}
              options={[
                { value: "starttls", label: "STARTTLS (587)" },
                { value: "tls", label: "TLS (465)" },
                { value: "none", label: "None" },
              ]}
            />
          </div>
          <Field
            label="Username"
            autoComplete="off"
            value={c.username ?? ""}
            onChange={(e) => set({ username: e.target.value })}
          />
          <Field
            label="Password"
            type="password"
            autoComplete="new-password"
            hint="For Gmail, use an app password."
            value={c.password ?? ""}
            onChange={(e) => set({ password: e.target.value })}
          />
          <Field
            label="From address"
            type="email"
            required
            value={c.from ?? ""}
            onChange={(e) => set({ from: e.target.value })}
          />
          <Field
            label="Send to"
            placeholder="you@example.com, team@example.com"
            required
            value={c.toText ?? ""}
            onChange={(e) => set({ toText: e.target.value })}
          />
        </div>
      )}
      {(kind === "slack" || kind === "discord" || kind === "webhook") && (
        <Field
          label="Webhook URL"
          required
          placeholder={
            kind === "slack"
              ? "https://hooks.slack.com/services/…"
              : kind === "discord"
                ? "https://discord.com/api/webhooks/…"
                : "https://example.com/alerts"
          }
          hint={
            kind === "webhook"
              ? "The panel POSTs a JSON body with the rule, subject, severity, state, value and message."
              : undefined
          }
          value={c.url ?? ""}
          onChange={(e) => set({ url: e.target.value })}
        />
      )}
      {kind === "telegram" && (
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
          <Field
            label="Bot token"
            required
            hint="Create a bot with @BotFather in Telegram."
            value={c.bot_token ?? ""}
            onChange={(e) => set({ bot_token: e.target.value })}
          />
          <Field
            label="Chat ID"
            required
            hint="Send your bot a message, then get the ID from @userinfobot."
            value={c.chat_id ?? ""}
            onChange={(e) => set({ chat_id: e.target.value })}
          />
        </div>
      )}
      {add.isError && <Alert>{errorMessage(add.error)}</Alert>}
      <div className="flex gap-2 pt-1">
        <Button type="submit" disabled={add.isPending}>
          {add.isPending ? "Saving…" : "Add channel"}
        </Button>
        <Button variant="secondary" onClick={onDone}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

function ChannelRow({ ch }: { ch: AlertChannel }) {
  const qc = useQueryClient();
  const test = useMutation({
    mutationFn: () => api.testAlertChannel(ch.id),
    onSettled: () => qc.invalidateQueries({ queryKey: ["alert-channels"] }),
  });
  const del = useMutation({
    mutationFn: () => api.deleteAlertChannel(ch.id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["alert-channels"] }),
  });
  const turn = useMutation({
    mutationFn: (on: boolean) => api.setAlertChannel(ch.id, on),
    onSettled: () => qc.invalidateQueries({ queryKey: ["alert-channels"] }),
  });
  const target =
    ch.kind === "email"
      ? ch.config.to?.join(", ")
      : ch.kind === "telegram"
        ? `Chat ${ch.config.chat_id}`
        : ch.config.url;
  const kind = KINDS.find((k) => k.value === ch.kind)?.label ?? ch.kind;
  return (
    <li className="py-3.5 first:pt-0 last:pb-0">
      <div className="flex items-start gap-3">
        <div className="min-w-0 flex-1">
          <div className={`truncate text-sm font-medium ${ch.enabled ? "" : "text-ink-muted"}`}>{ch.name}</div>
          <div className="truncate text-xs text-ink-faint">
            {ch.enabled ? kind : `${kind}, switched off`}
            {target && target !== ch.name ? `, ${target}` : ""}
          </div>
        </div>
        <Toggle
          label={`Send alerts to ${ch.name}`}
          checked={ch.enabled}
          disabled={turn.isPending}
          onChange={(v) => turn.mutate(v)}
        />
      </div>
      <div className="mt-2 flex gap-4">
        <LinkButton disabled={test.isPending} onClick={() => test.mutate()}>
          {test.isPending ? "Sending…" : "Send test"}
        </LinkButton>
        <LinkButton
          tone="red"
          disabled={del.isPending}
          onClick={() => confirm(`Delete "${ch.name}"?`) && del.mutate()}
          aria-label={`Delete ${ch.name}`}
        >
          Delete
        </LinkButton>
      </div>
      {test.isSuccess && <div className="mt-2 text-xs text-green">Test sent. Check that it arrived.</div>}
      {test.isError && <div className="mt-2 text-xs text-red">{errorMessage(test.error)}</div>}
      {turn.isError && <div className="mt-2 text-xs text-red">{errorMessage(turn.error)}</div>}
      {!test.isError && ch.last_error && (
        <div className="mt-2 text-xs text-red [overflow-wrap:anywhere]">Last delivery failed: {ch.last_error}</div>
      )}
    </li>
  );
}

function Channels() {
  const q = useQuery({ queryKey: ["alert-channels"], queryFn: api.alertChannels });
  return (
    <Card title="Send alerts to" icon={<BellRing />}>
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && q.data.notifiers.length === 0 && (
        <p className="text-sm text-ink-muted">
          No channels yet. Alerts still show here and in the menu, but nobody is told.
        </p>
      )}
      <ul className="divide-y divide-line">
        {q.data?.notifiers.map((ch) => (
          <ChannelRow key={ch.id} ch={ch} />
        ))}
      </ul>
    </Card>
  );
}

export default function Alerts() {
  const [adding, setAdding] = useState(false);
  return (
    <>
      <PageHeader
        title="Alerts"
        subtitle="Checked every 30 seconds"
        actions={
          <Button onClick={() => setAdding(true)}>
            <Plus size={16} aria-hidden /> Add channel
          </Button>
        }
      />
      {adding && (
        <Modal
          title="Add a channel"
          description="Passwords and tokens are stored encrypted."
          onClose={() => setAdding(false)}
          wide
        >
          <AddChannel onDone={() => setAdding(false)} />
        </Modal>
      )}
      <ActiveAlerts />
      <Row className="xl:grid-cols-12">
        <Rules />
        <div className="flex flex-col gap-6 xl:col-span-4">
          <Channels />
          <Resolved />
        </div>
      </Row>
    </>
  );
}
