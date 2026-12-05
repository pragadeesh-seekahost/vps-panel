import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { BellRing, CheckCircle2, Mail, MessageSquare, Plus, Send, Trash2, Webhook } from "lucide-react";
import { AlertChannel, AlertRule, api, ChannelConfig, ChannelKind, errorMessage } from "../api";
import { Alert, Badge, Button, Card, Checkbox, Field } from "../components/ui";
import { formatDateTime, formatDuration, timeAgo } from "../format";

function ActiveAlerts() {
  const q = useQuery({ queryKey: ["alerts"], queryFn: api.alerts, refetchInterval: 30_000 });
  const active = q.data?.active ?? [];
  const recent = (q.data?.recent ?? []).filter((e) => e.state === "resolved").slice(0, 10);
  return (
    <Card title="Active alerts" info="Checked every 30 seconds against live data.">
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && active.length === 0 && (
        <p className="flex items-center gap-2 text-sm text-ink-muted">
          <CheckCircle2 size={16} className="text-good" aria-hidden /> Nothing needs attention.
        </p>
      )}
      <ul className="space-y-2">
        {active.map((e) => (
          <li
            key={e.id}
            className={`rounded-control border px-4 py-3 ${e.severity === "critical" ? "border-bad/40 bg-bad/10" : "border-warn/40 bg-warn/10"}`}
          >
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2 text-sm font-medium">
                <BellRing size={16} className={e.severity === "critical" ? "text-bad" : "text-warn"} aria-hidden />
                {e.rule}
                {e.subject && <span className="text-ink-muted">· {e.subject}</span>}
              </div>
              <Badge tone={e.severity === "critical" ? "bad" : "warn"}>{e.severity}</Badge>
            </div>
            <div className="mt-1 text-sm text-ink-muted">{e.message}</div>
            <div className="mt-1 text-xs text-ink-faint">Since {formatDateTime(e.started_at)}</div>
          </li>
        ))}
      </ul>
      {recent.length > 0 && (
        <div className="mt-5">
          <div className="mb-2 text-xs font-medium text-ink-faint">Recently resolved</div>
          <ul className="space-y-1 text-sm">
            {recent.map((e) => (
              <li key={e.id} className="flex flex-wrap justify-between gap-2 text-ink-muted">
                <span>
                  {e.rule}
                  {e.subject && ` · ${e.subject}`}
                </span>
                <span className="text-xs text-ink-faint">resolved {e.resolved_at ? timeAgo(e.resolved_at) : ""}</span>
              </li>
            ))}
          </ul>
        </div>
      )}
    </Card>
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
  const inputClass =
    "h-9 w-20 rounded-control border border-line bg-surface-sunken px-2 text-sm tabular-nums text-ink focus:border-accent focus:outline-none";
  return (
    <li className="rounded-control border border-line bg-surface-sunken px-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <div className="flex items-center gap-2 text-sm font-medium">
            {rule.name} <Badge tone={rule.severity === "critical" ? "bad" : "warn"}>{rule.severity}</Badge>
          </div>
          <div className="text-xs text-ink-muted">
            {rule.kind === "service" ? "A service set to start at boot is not running" : `Above ${rule.threshold}%`} for{" "}
            {formatDuration(rule.for_seconds)}
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          {rule.kind === "metric" && (
            <label className="flex items-center gap-1 text-xs text-ink-muted">
              <input
                aria-label={`${rule.name} threshold`}
                className={inputClass}
                type="number"
                min={1}
                max={100}
                value={threshold}
                onChange={(e) => setThreshold(e.target.value)}
              />
              %
            </label>
          )}
          <label className="flex items-center gap-1 text-xs text-ink-muted">
            for
            <input
              aria-label={`${rule.name} duration in minutes`}
              className={inputClass}
              type="number"
              min={0}
              max={1440}
              step="0.5"
              value={minutes}
              onChange={(e) => setMinutes(e.target.value)}
            />
            min
          </label>
          {dirty && (
            <Button size="sm" disabled={save.isPending} onClick={() => save.mutate(rule.enabled)}>
              Save
            </Button>
          )}
          <Checkbox label="On" checked={rule.enabled} onChange={(v) => save.mutate(v)} />
        </div>
      </div>
      {save.isError && <div className="mt-2 text-xs text-bad">{errorMessage(save.error)}</div>}
    </li>
  );
}

function Rules() {
  const q = useQuery({ queryKey: ["alert-rules"], queryFn: api.alertRules });
  return (
    // As tall as the two cards beside it; the rules scroll inside.
    <Card
      title="Alert rules"
      info="When an alert starts or ends, every notification channel is told."
      fill
      className="xl:min-h-[420px] xl:[contain:size]"
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      <ul className="-mr-2 min-h-0 flex-1 space-y-2 overflow-y-auto pr-2">
        {q.data?.rules.map((r) => (
          <RuleRow key={`${r.id}-${r.threshold}-${r.for_seconds}-${r.enabled}`} rule={r} />
        ))}
      </ul>
    </Card>
  );
}

const KINDS: { value: ChannelKind; label: string; icon: React.ReactNode }[] = [
  { value: "email", label: "Email", icon: <Mail size={16} aria-hidden /> },
  { value: "telegram", label: "Telegram", icon: <Send size={16} aria-hidden /> },
  { value: "slack", label: "Slack", icon: <MessageSquare size={16} aria-hidden /> },
  { value: "discord", label: "Discord", icon: <MessageSquare size={16} aria-hidden /> },
  { value: "webhook", label: "Webhook", icon: <Webhook size={16} aria-hidden /> },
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
    <form onSubmit={submit} className="space-y-4 rounded-control border border-line bg-surface-sunken p-4">
      <div className="flex flex-wrap gap-2">
        {KINDS.map((k) => (
          <Button
            key={k.value}
            size="sm"
            variant={k.value === kind ? "primary" : "secondary"}
            onClick={() => setKind(k.value)}
          >
            {k.icon} {k.label}
          </Button>
        ))}
      </div>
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
            <label className="space-y-1.5">
              <span className="block text-sm font-medium">Security</span>
              <select
                className="h-11 w-full rounded-control border border-line bg-surface-sunken px-3 text-sm"
                value={c.security}
                onChange={(e) => set({ security: e.target.value })}
              >
                <option value="starttls">STARTTLS (587)</option>
                <option value="tls">TLS (465)</option>
                <option value="none">None</option>
              </select>
            </label>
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
      <div className="flex gap-2">
        <Button type="submit" disabled={add.isPending}>
          {add.isPending ? "Saving…" : "Add channel"}
        </Button>
        <Button variant="ghost" onClick={onDone}>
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
  const target =
    ch.kind === "email"
      ? ch.config.to?.join(", ")
      : ch.kind === "telegram"
        ? `chat ${ch.config.chat_id}`
        : ch.config.url;
  return (
    <li className="rounded-control border border-line bg-surface-sunken px-4 py-3">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="min-w-0">
          <div className="text-sm font-medium">
            {ch.name} <span className="text-xs font-normal capitalize text-ink-muted">· {ch.kind}</span>
          </div>
          <div className="truncate text-xs text-ink-muted">{target}</div>
        </div>
        <div className="flex gap-2">
          <Button size="sm" variant="secondary" disabled={test.isPending} onClick={() => test.mutate()}>
            {test.isPending ? "Sending…" : "Send test"}
          </Button>
          <Button
            size="sm"
            variant="ghost"
            aria-label={`Delete ${ch.name}`}
            disabled={del.isPending}
            onClick={() => confirm(`Delete "${ch.name}"?`) && del.mutate()}
          >
            <Trash2 size={15} aria-hidden />
          </Button>
        </div>
      </div>
      {test.isSuccess && <div className="mt-2 text-xs text-good">Test sent. Check that it arrived.</div>}
      {test.isError && <div className="mt-2 text-xs text-bad">{errorMessage(test.error)}</div>}
      {!test.isError && ch.last_error && (
        <div className="mt-2 text-xs text-bad">Last delivery failed: {ch.last_error}</div>
      )}
    </li>
  );
}

function Channels() {
  const q = useQuery({ queryKey: ["alert-channels"], queryFn: api.alertChannels });
  const [adding, setAdding] = useState(false);
  return (
    <Card
      title="Notification channels"
      info="Where alerts are sent. Passwords and tokens are stored encrypted."
      actions={
        !adding && (
          <Button size="sm" onClick={() => setAdding(true)}>
            <Plus size={15} aria-hidden /> Add channel
          </Button>
        )
      }
    >
      <div className="space-y-3">
        {adding && <AddChannel onDone={() => setAdding(false)} />}
        {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
        {q.data && q.data.notifiers.length === 0 && !adding && (
          <p className="text-sm text-ink-muted">
            No channels yet. Alerts still show here and on the bell, but nobody is notified.
          </p>
        )}
        <ul className="space-y-2">
          {q.data?.notifiers.map((ch) => (
            <ChannelRow key={ch.id} ch={ch} />
          ))}
        </ul>
      </div>
    </Card>
  );
}

export default function Alerts() {
  return (
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
      <div className="space-y-5">
        <ActiveAlerts />
        <Channels />
      </div>
      <Rules />
    </div>
  );
}
