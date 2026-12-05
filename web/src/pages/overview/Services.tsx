import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, Me, ServiceStatus } from "../../api";
import { Alert, Button, Modal } from "../../components/ui";

export function stateTone(s: ServiceStatus) {
  if (s.active_state === "active") return "good" as const;
  if (s.active_state === "failed") return "bad" as const;
  if (s.stopped_by) return "warn" as const;
  return "neutral" as const;
}

/** stateLabel says what a service is doing in plain words. */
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

/**
 * stopImpact says what stops working with a service, so a stop is never a
 * surprise. Units are the distribution's names (Ubuntu today).
 */
export function stopImpact(unit: string): string {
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
      <div className="flex items-center justify-end gap-2">
        <span className="text-xs text-ink-muted">
          {confirming} {s.unit}?
        </span>
        <Button
          size="sm"
          variant={confirming === "stop" ? "danger" : "primary"}
          disabled={m.isPending}
          onClick={() => m.mutate(confirming)}
        >
          {m.isPending ? "Working…" : "Yes"}
        </Button>
        <Button size="sm" variant="ghost" disabled={m.isPending} onClick={() => setConfirming(null)}>
          Cancel
        </Button>
      </div>
    );
  }
  function Buttons() {
    return (
      <div className="flex flex-col items-end gap-1">
        <div className="flex justify-end gap-1.5">
          {actions.map((a) => (
            <Button
              key={a}
              size="sm"
              variant="secondary"
              className="capitalize"
              onClick={() => (a === "stop" ? setStopping(true) : setConfirming(a))}
            >
              {a}
            </Button>
          ))}
        </div>
        {m.isError && <span className="text-xs text-bad">{errorMessage(m.error)}</span>}
      </div>
    );
  }
  return <Buttons />;
}

/** StopDialog asks before a stop and says plainly what goes down with it. */
export function StopDialog({ s, onClose }: { s: ServiceStatus; onClose: () => void }) {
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
          <strong className="font-semibold">{stopImpact(s.unit)}</strong>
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
