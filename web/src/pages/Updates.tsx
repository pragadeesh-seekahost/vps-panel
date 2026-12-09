import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useEffect, useState } from "react";
import { CheckCircle2, Download, RefreshCw, RotateCcw, ShieldCheck, XCircle } from "lucide-react";
import { api, errorMessage, UpdateInfo, UpdatePolicy } from "../api";
import { Alert, Badge, Button, Card, Checkbox, Field, Segmented, Tile } from "../components/ui";
import { formatDateTime, timeAgo } from "../format";

const stateLabel: Record<string, { text: string; tone: "neutral" | "accent" | "good" | "warn" | "bad" }> = {
  idle: { text: "Idle", tone: "neutral" },
  applying: { text: "Installing…", tone: "accent" },
  updated: { text: "Updated", tone: "good" },
  rolled_back: { text: "Rolled back", tone: "warn" },
  failed: { text: "Failed", tone: "bad" },
};

function Summary({ info }: { info: UpdateInfo }) {
  const qc = useQueryClient();
  const st = info.status;
  const set = (d: UpdateInfo) => qc.setQueryData(["updates"], d);
  const check = useMutation({ mutationFn: api.updateCheck, onSuccess: set });
  const apply = useMutation({ mutationFn: api.updateApply, onSuccess: set });
  const state = stateLabel[st.state] ?? stateLabel.idle!;

  return (
    <Card
      title="Panel version"
      actions={
        <Button variant="secondary" size="sm" disabled={check.isPending} onClick={() => check.mutate()}>
          <RefreshCw size={14} className={check.isPending ? "animate-spin" : ""} aria-hidden />{" "}
          {check.isPending ? "Checking…" : "Check now"}
        </Button>
      }
    >
      <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
        <Tile>
          <div className="text-xs text-ink-faint">Running</div>
          <div className="mt-2 text-2xl font-semibold tabular-nums">{info.version}</div>
        </Tile>
        <Tile>
          <div className="text-xs text-ink-faint">Latest on {st.channel || info.policy.channel}</div>
          <div className="mt-2 text-2xl font-semibold tabular-nums">{st.latest ?? "–"}</div>
        </Tile>
        <Tile>
          <div className="text-xs text-ink-faint">State</div>
          <div className="mt-2.5">
            <Badge tone={state.tone}>{state.text}</Badge>
          </div>
        </Tile>
      </div>

      <div className="mt-4 space-y-3">
        {st.last_error && <Alert>{st.last_error}</Alert>}
        {check.isError && <Alert>{errorMessage(check.error)}</Alert>}
        {apply.isError && <Alert>{errorMessage(apply.error)}</Alert>}
        {st.available ? (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-control border border-accent/30 bg-accent/10 px-4 py-3">
            <div className="text-sm">
              <span className="font-medium">Version {st.latest} is ready to install.</span>{" "}
              {st.forced ? (
                <span className="text-warn-ink">Required: {st.reason}.</span>
              ) : (
                <span className="text-ink-muted">
                  The panel restarts for a few seconds; if anything goes wrong it rolls back by itself.
                </span>
              )}
            </div>
            <Button disabled={apply.isPending || st.state === "applying"} onClick={() => apply.mutate()}>
              <Download size={15} aria-hidden /> {st.state === "applying" ? "Installing…" : "Install now"}
            </Button>
          </div>
        ) : (
          <p className="flex items-center gap-2 text-sm text-ink-muted">
            <CheckCircle2 size={16} className="text-good" aria-hidden />
            {st.last_check
              ? `You're up to date (${st.reason ?? "no newer release"}). Last checked ${timeAgo(st.last_check)}.`
              : "Not checked yet. Updates are checked every hour."}
          </p>
        )}
        <p className="flex items-center gap-2 text-xs text-ink-faint">
          <ShieldCheck size={14} aria-hidden /> Every update is signed and verified on this server before it is
          installed.
        </p>
      </div>
    </Card>
  );
}

function PolicyCard({ policy }: { policy: UpdatePolicy }) {
  const qc = useQueryClient();
  const [p, setP] = useState(policy);
  useEffect(() => setP(policy), [policy]);
  const save = useMutation({
    mutationFn: () => api.updatePolicy(p),
    onSuccess: (d) => qc.setQueryData(["updates"], d),
  });
  const [start, end] = (p.window || "-").split("-");
  const dirty = JSON.stringify(p) !== JSON.stringify(policy);
  const submit = (e: FormEvent) => {
    e.preventDefault();
    save.mutate();
  };
  return (
    <Card title="Update settings" info="Required security updates always install, whatever these settings say.">
      <form onSubmit={submit} className="space-y-5">
        <Checkbox label="Install updates automatically" checked={p.auto} onChange={(auto) => setP({ ...p, auto })} />
        <div className="space-y-1.5">
          <div className="text-sm font-medium">Channel</div>
          <Segmented
            label="Channel"
            value={p.channel === "beta" ? "beta" : "stable"}
            onChange={(channel) => setP({ ...p, channel })}
            options={[
              { value: "stable", label: "Stable" },
              { value: "beta", label: "Beta" },
            ]}
          />
          <p className="text-xs text-ink-faint">Beta gets new features first and may be less polished.</p>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <Field
            label="Window starts"
            type="time"
            value={start ?? ""}
            onChange={(e) => setP({ ...p, window: e.target.value && end ? `${e.target.value}-${end}` : "" })}
          />
          <Field
            label="Window ends"
            type="time"
            value={end ?? ""}
            onChange={(e) => setP({ ...p, window: start && e.target.value ? `${start}-${e.target.value}` : "" })}
          />
        </div>
        <p className="-mt-2 text-xs text-ink-faint">Server time. Leave empty to allow updates at any time.</p>
        {save.isError && <Alert>{errorMessage(save.error)}</Alert>}
        {save.isSuccess && !dirty && <Alert tone="success">Settings saved.</Alert>}
        <Button type="submit" disabled={!dirty || save.isPending}>
          {save.isPending ? "Saving…" : "Save settings"}
        </Button>
      </form>
    </Card>
  );
}

function History({ info }: { info: UpdateInfo }) {
  const events = info.status.history ?? [];
  return (
    <Card
      title="History"
      description={
        info.status.bad_versions?.length
          ? `Never retried after failing here: ${info.status.bad_versions.join(", ")}`
          : undefined
      }
    >
      {events.length === 0 ? (
        <p className="text-sm text-ink-muted">No updates installed yet.</p>
      ) : (
        <ul className="space-y-2">
          {events.map((e) => (
            <li
              key={e.time + e.to}
              className="flex items-start gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3"
            >
              {e.result === "updated" ? (
                <CheckCircle2 size={18} className="mt-0.5 shrink-0 text-good" aria-hidden />
              ) : e.result === "rolled_back" ? (
                <RotateCcw size={18} className="mt-0.5 shrink-0 text-warn" aria-hidden />
              ) : (
                <XCircle size={18} className="mt-0.5 shrink-0 text-bad" aria-hidden />
              )}
              <div className="min-w-0 text-sm">
                <div className="font-medium">
                  {e.from} → {e.to} ·{" "}
                  {e.result === "updated" ? "updated" : e.result === "rolled_back" ? "rolled back" : "failed"}
                </div>
                <div className="text-xs text-ink-muted">{formatDateTime(e.time)}</div>
                {e.detail && <div className="mt-1 text-xs text-ink-muted">{e.detail}</div>}
              </div>
            </li>
          ))}
        </ul>
      )}
    </Card>
  );
}

export default function Updates() {
  const q = useQuery({
    queryKey: ["updates"],
    queryFn: api.updates,
    refetchInterval: (query) => (query.state.data?.status.state === "applying" ? 3000 : 60_000),
  });
  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!q.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  return (
    <div className="grid grid-cols-1 gap-5 xl:grid-cols-3">
      <div className="space-y-5 xl:col-span-2">
        <Summary info={q.data} />
        <History info={q.data} />
      </div>
      <PolicyCard policy={q.data.policy} />
    </div>
  );
}
