import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Server } from "lucide-react";
import { useState } from "react";
import { api, errorMessage, Me, ServiceStatus } from "../../api";
import { Alert, Badge, Button, Card, LinkButton, Modal } from "../../components/ui";
import { timeAgo } from "../../format";

/** The services the panel looks after, each with its state and what can be done with it. */
export function ServiceList({ me }: { me: Me }) {
  const q = useQuery({ queryKey: ["services"], queryFn: api.services, refetchInterval: 15_000 });
  const list = q.data?.services ?? [];
  const running = list.filter((s) => s.active_state === "active").length;
  const canManage = me.user.role === "owner" || me.user.role === "admin";
  return (
    <Card
      title="Services"
      icon={<Server />}
      follow
      actions={
        q.data &&
        list.length > 0 && (
          <Badge tone={running === list.length ? "green" : "amber"} dot>
            {running} of {list.length} running
          </Badge>
        )
      }
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {q.data && list.length === 0 && (
        <p className="text-sm text-ink-muted">No managed services yet. Install the web stack under Websites.</p>
      )}
      <ul className="divide-y divide-line">
        {list.map((s) => (
          <li key={s.unit} className="flex flex-wrap items-center gap-3 py-3">
            <span
              className={`h-2 w-2 shrink-0 rounded-full ${dotFor[stateTone(s)]}`}
              title={s.stopped_at ? `Stopped ${timeAgo(s.stopped_at)}` : `${s.active_state}, ${s.sub_state}`}
              aria-hidden
            />
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-medium">{s.unit}</div>
              <div className="truncate text-xs text-ink-muted">
                {s.active_state === "active" ? s.description : stateLabel(s, me)}
              </div>
            </div>
            <ServiceActions s={s} canManage={canManage} />
          </li>
        ))}
      </ul>
    </Card>
  );
}

const dotFor = {
  green: "bg-green ring-4 ring-green-soft",
  red: "bg-red ring-4 ring-red-soft",
  amber: "bg-amber ring-4 ring-amber-soft",
  grey: "bg-ink-faint ring-4 ring-track",
};

export function stateTone(s: ServiceStatus) {
  if (s.active_state === "active") return "green" as const;
  if (s.active_state === "failed") return "red" as const;
  if (s.stopped_by) return "amber" as const;
  return "grey" as const;
}

export function stateLabel(s: ServiceStatus, me: Me) {
  switch (s.active_state) {
    case "active":
      return "Running";
    case "failed":
      return "Failed";
    case "activating":
      return "Starting…";
    case "deactivating":
      return "Stopping…";
  }
  if (s.stopped_by) {
    return `Stopped by ${s.stopped_by === me.user.email ? "you" : s.stopped_by}`;
  }
  return "Stopped";
}

function stopImpact(unit: string): string {
  const php = /^php(\d+\.\d+)-fpm$/.exec(unit);
  if (php) return `Websites on PHP ${php[1]} stop working and show an error to visitors.`;
  if (unit === "nginx") return "All your websites go offline. Visitors see an error until you start it again.";
  if (unit === "mariadb" || unit === "mysql")
    return "Every website that uses a database stops working, WordPress included.";
  if (unit === "fail2ban") return "Attackers who keep guessing passwords are no longer blocked.";
  if (unit === "cron")
    return "Scheduled tasks stop: every website's cron jobs, and WordPress's scheduled posts and updates.";
  if (unit.startsWith("redis")) return "Apps and caches that use Redis may stop working.";
  if (unit.startsWith("clamav")) return "Malware signatures stop updating, so new threats are missed.";
  return "Anything on the server that depends on it stops working.";
}

export function ServiceActions({ s, canManage }: { s: ServiceStatus; canManage: boolean }) {
  const [stopping, setStopping] = useState(false);
  const qc = useQueryClient();
  const [confirming, setConfirming] = useState<string | null>(null);
  const m = useMutation({
    mutationFn: (action: string) => api.serviceAction(s.unit, action),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["services"] }),
    onSettled: () => setConfirming(null),
  });
  if (!canManage) return null;
  const running = s.active_state === "active";
  const actions = running ? ["restart", ...(s.protected ? [] : ["stop"])] : ["start"];
  if (stopping) {
    return (
      <>
        <Buttons />
        <StopDialog s={s} onClose={() => setStopping(false)} />
      </>
    );
  }
  if (confirming) {
    return (
      <div className="flex items-center justify-end gap-3">
        <span className="text-xs capitalize text-ink-muted">{confirming}?</span>
        <LinkButton disabled={m.isPending} onClick={() => m.mutate(confirming)}>
          {m.isPending ? "Working…" : "Yes"}
        </LinkButton>
        <LinkButton disabled={m.isPending} onClick={() => setConfirming(null)} className="!text-ink-muted">
          Cancel
        </LinkButton>
      </div>
    );
  }
  function Buttons() {
    return (
      <div className="flex flex-col items-end gap-1">
        <div className="flex justify-end gap-3">
          {actions.map((a) => (
            <LinkButton
              key={a}
              tone={a === "stop" ? "red" : "brand"}
              className="capitalize"
              onClick={() => (a === "stop" ? setStopping(true) : setConfirming(a))}
            >
              {a}
            </LinkButton>
          ))}
        </div>
        {m.isError && <span className="text-xs text-red">{errorMessage(m.error)}</span>}
      </div>
    );
  }
  return <Buttons />;
}

function StopDialog({ s, onClose }: { s: ServiceStatus; onClose: () => void }) {
  const qc = useQueryClient();
  const m = useMutation({
    mutationFn: () => api.serviceAction(s.unit, "stop"),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["services"] });
      onClose();
    },
  });
  return (
    <Modal title={`Stop ${s.unit}?`} onClose={() => !m.isPending && onClose()}>
      <div className="space-y-4">
        <Alert tone="warning">
          <strong className="font-medium">{stopImpact(s.unit)}</strong>
        </Alert>
        <p className="text-sm text-ink-muted">
          It stays stopped until you start it again here, or the server restarts. The panel will not start it by itself,
          and shows it as stopped by you, not as a failure.
        </p>
        {m.isError && <Alert>{errorMessage(m.error)}</Alert>}
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="secondary" disabled={m.isPending} onClick={onClose}>
            Keep it running
          </Button>
          <Button variant="danger" disabled={m.isPending} onClick={() => m.mutate()}>
            {m.isPending ? "Stopping…" : `Stop ${s.unit}`}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
