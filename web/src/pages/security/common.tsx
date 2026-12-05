import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ReactNode, useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, MinusCircle, ShieldAlert, XCircle } from "lucide-react";
import { api, CheckStatus, errorMessage, FirewallPending, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Button, Card } from "../../components/ui";

export function statusIcon(s: CheckStatus, size = 18) {
  switch (s) {
    case "pass":
      return <CheckCircle2 size={size} className="shrink-0 text-good" aria-label="passed" />;
    case "warn":
      return <AlertTriangle size={size} className="shrink-0 text-warn" aria-label="warning" />;
    case "fail":
      return <XCircle size={size} className="shrink-0 text-bad" aria-label="failed" />;
    default:
      return <MinusCircle size={size} className="shrink-0 text-ink-faint" aria-label="does not apply" />;
  }
}

function secondsLeft(expires: number): number {
  return Math.max(0, Math.round(expires - Date.now() / 1000));
}

/**
 * PendingChange asks the owner to keep a firewall change that could have cut
 * them off. If the page cannot reach the server any more, nobody clicks and
 * the server undoes the change on its own.
 */
export function PendingChange({ pending }: { pending: FirewallPending }) {
  const qc = useQueryClient();
  const [left, setLeft] = useState(() => secondsLeft(pending.expires));
  useEffect(() => {
    const t = setInterval(() => setLeft(secondsLeft(pending.expires)), 1000);
    return () => clearInterval(t);
  }, [pending.expires]);
  useEffect(() => {
    if (left === 0) {
      const t = setTimeout(() => void qc.invalidateQueries({ queryKey: ["firewall"] }), 1500);
      return () => clearTimeout(t);
    }
  }, [left, qc]);
  const keep = useMutation({
    mutationFn: () => api.firewallConfirm(pending.id),
    onSettled: () => {
      void qc.invalidateQueries({ queryKey: ["firewall"] });
      void qc.invalidateQueries({ queryKey: ["security"] });
    },
  });
  return (
    <div className="rounded-card border border-warn/40 bg-warn/10 p-5" role="alert">
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 items-start gap-3">
          <ShieldAlert size={22} className="mt-0.5 shrink-0 text-warn" aria-hidden />
          <div>
            <div className="font-medium text-ink">{pending.summary}. Keep this change?</div>
            <p className="mt-1 text-sm text-ink-muted">
              If you can still use the panel, keep it. If the change cut you off, do nothing: it is undone automatically
              in <span className="font-semibold tabular-nums text-ink">{left}s</span>.
            </p>
          </div>
        </div>
        <Button disabled={keep.isPending || left === 0} onClick={() => keep.mutate()}>
          {keep.isPending ? "Keeping…" : "Keep changes"}
        </Button>
      </div>
      {keep.isError && (
        <div className="mt-3">
          <Alert>{errorMessage(keep.error)}</Alert>
        </div>
      )}
    </div>
  );
}

/** ToolInstall offers to install a missing tool and follows the job. */
export function ToolInstall({
  tool,
  title,
  children,
  icon,
}: {
  tool: "ufw" | "fail2ban" | "clamav";
  title: string;
  children: ReactNode;
  icon: ReactNode;
}) {
  const qc = useQueryClient();
  const [job, setJob] = useState<Job>();
  const install = useMutation({ mutationFn: () => api.securityInstall(tool), onSuccess: (r) => setJob(r.job) });
  const done = () => {
    void qc.invalidateQueries({ queryKey: ["security"] });
    void qc.invalidateQueries({ queryKey: ["firewall"] });
    void qc.invalidateQueries({ queryKey: ["fail2ban"] });
    void qc.invalidateQueries({ queryKey: ["malware"] });
  };
  return (
    <Card>
      <div className="flex flex-col items-center gap-4 py-8 text-center">
        <span className="flex h-12 w-12 items-center justify-center rounded-card bg-accent/15 text-accent-strong">
          {icon}
        </span>
        <div className="text-base font-semibold">{title}</div>
        <div className="max-w-lg text-sm text-ink-muted">{children}</div>
        {!job && (
          <Button disabled={install.isPending} onClick={() => install.mutate()}>
            {install.isPending ? "Starting…" : "Install now"}
          </Button>
        )}
        {install.isError && <Alert>{errorMessage(install.error)}</Alert>}
      </div>
      {job && (
        <div className="mx-auto max-w-2xl pb-4">
          <JobProgress jobId={job.id} onFinished={done} />
        </div>
      )}
    </Card>
  );
}

/** useRunningJob finds a running job for a target (installs, scans). */
export function useRunningJob(target: string, enabled = true) {
  return useQuery({
    queryKey: ["jobs", target],
    queryFn: () => api.jobs(30),
    enabled,
    select: (d) => d.jobs.find((j) => j.target === target && j.state === "running"),
    refetchInterval: 5000,
  });
}

export function durationLabel(seconds: number): string {
  if (seconds % 604800 === 0) return seconds === 604800 ? "1 week" : `${seconds / 604800} weeks`;
  if (seconds % 86400 === 0) return seconds === 86400 ? "1 day" : `${seconds / 86400} days`;
  if (seconds % 3600 === 0) return seconds === 3600 ? "1 hour" : `${seconds / 3600} hours`;
  return `${Math.round(seconds / 60)} minutes`;
}
