import { useQuery } from "@tanstack/react-query";
import { useEffect, useRef } from "react";
import { CheckCircle2, Circle, Loader2, XCircle } from "lucide-react";
import { api, errorMessage, Job } from "../api";
import { Alert } from "./ui";

/** Follows a background job: its steps, live log and outcome. */
export default function JobProgress({
  jobId,
  onFinished,
  compact = false,
}: {
  jobId: string;
  onFinished?: (job: Job) => void;
  compact?: boolean;
}) {
  const q = useQuery({
    queryKey: ["job", jobId],
    queryFn: () => api.job(jobId),
    refetchInterval: (query) => (query.state.data?.job.state === "running" ? 1500 : false),
  });
  const job = q.data?.job;
  const reported = useRef(false);
  const logRef = useRef<HTMLPreElement>(null);

  useEffect(() => {
    if (job && job.state !== "running" && !reported.current) {
      reported.current = true;
      onFinished?.(job);
    }
  }, [job, onFinished]);

  useEffect(() => {
    const el = logRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [job?.log]);

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!job) return <p className="text-sm text-ink-muted">Starting…</p>;

  return (
    <div className="space-y-3" aria-live="polite">
      <ol className="space-y-1.5">
        {job.steps.map((name, i) => {
          const done = i < job.step || (i === job.step && job.state === "succeeded");
          const failed = i === job.step && (job.state === "failed" || job.state === "interrupted");
          const active = i === job.step && job.state === "running";
          return (
            <li key={name} className="flex items-center gap-2 text-sm">
              {done && <CheckCircle2 size={16} className="text-good" aria-label="done" />}
              {failed && <XCircle size={16} className="text-bad" aria-label="failed" />}
              {active && <Loader2 size={16} className="animate-spin text-accent-strong" aria-label="in progress" />}
              {!done && !failed && !active && <Circle size={16} className="text-ink-faint" aria-label="waiting" />}
              <span className={done || active ? "text-ink" : failed ? "text-bad" : "text-ink-muted"}>{name}</span>
            </li>
          );
        })}
      </ol>
      {job.state === "failed" && job.error && <Alert>{job.error}</Alert>}
      {job.state === "interrupted" && <Alert tone="warning">{job.error || "This was interrupted."} Try again.</Alert>}
      {job.state === "succeeded" && !compact && <Alert tone="success">Done.</Alert>}
      {!compact && job.log && (
        <details open={job.state !== "succeeded"}>
          <summary className="cursor-pointer text-xs text-ink-muted hover:text-ink">Details</summary>
          <pre
            ref={logRef}
            className="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words rounded-control border border-line bg-surface-sunken p-3 font-mono text-xs leading-relaxed text-ink-muted"
          >
            {job.log}
          </pre>
        </details>
      )}
    </div>
  );
}
