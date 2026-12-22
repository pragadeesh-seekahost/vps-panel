import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ReactElement, ReactNode, useEffect, useState } from "react";
import { AlertTriangle, CheckCircle2, MinusCircle, XCircle } from "lucide-react";
import { api, CheckStatus, errorMessage, FirewallPending, Job } from "../../api";
import JobProgress from "../../components/JobProgress";
import { securitySections } from "./sections";
import { Alert, Button, Card, PageHeader, Row, SegmentBar } from "../../components/ui";

export function statusIcon(s: CheckStatus, size = 18) {
  switch (s) {
    case "pass":
      return <CheckCircle2 size={size} className="shrink-0 text-green" aria-label="passed" />;
    case "warn":
      return <AlertTriangle size={size} className="shrink-0 text-amber" aria-label="warning" />;
    case "fail":
      return <XCircle size={size} className="shrink-0 text-red" aria-label="failed" />;
    default:
      return <MinusCircle size={size} className="shrink-0 text-ink-faint" aria-label="does not apply" />;
  }
}

function secondsLeft(expires: number): number {
  return Math.max(0, Math.round(expires - Date.now() / 1000));
}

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
    <div
      className="mt-6 rounded-card border-card border-amber/30 bg-gradient-to-br from-amber-soft via-surface to-surface p-5"
      role="alert"
    >
      <div className="flex flex-wrap items-center justify-between gap-4">
        <div className="flex min-w-0 items-start gap-3">
          <span className="w-[3px] shrink-0 self-stretch rounded-full bg-amber" aria-hidden />
          <div>
            <div className="font-medium text-ink">{pending.summary}. Keep this change?</div>
            <p className="mt-1 text-sm text-ink-muted">
              If you can still use the panel, keep it. If the change cut you off, do nothing: it is undone automatically
              in <span className="font-medium tabular-nums text-ink">{left}s</span>.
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

export function ToolInstall({
  tool,
  title,
  children,
  icon,
}: {
  tool: "ufw" | "fail2ban" | "clamav";
  title: string;
  children: ReactNode;
  icon: ReactElement;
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
    <Row>
      <Card title={title} icon={icon} wash="brand">
        <p className="max-w-2xl text-sm text-ink-muted">{children}</p>
        {install.isError && (
          <div className="mt-4">
            <Alert>{errorMessage(install.error)}</Alert>
          </div>
        )}
        {job ? (
          <div className="mt-5">
            <JobProgress jobId={job.id} onFinished={done} />
          </div>
        ) : (
          <Button className="mt-5" disabled={install.isPending} onClick={() => install.mutate()}>
            {install.isPending ? "Starting…" : "Install now"}
          </Button>
        )}
      </Card>
    </Row>
  );
}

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

/** The Security header and its section pills, shared by every Security page. */
export function SecurityTop({
  current,
  actions,
  status,
}: {
  current: string;
  actions?: ReactNode;
  status?: ReactNode;
}) {
  return (
    <>
      <PageHeader title="Security" actions={actions} />
      <SegmentBar label="Security sections" items={securitySections} current={current} trailing={status} />
    </>
  );
}
