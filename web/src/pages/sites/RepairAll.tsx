import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { RefreshCw } from "lucide-react";
import { api, errorMessage } from "../../api";
import { formatDateTime } from "../../format";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card } from "../../components/ui";
import { navigate } from "../../router";

/** RepairAll writes the server-wide settings and every site's
 * configuration again from the panel's settings. It also runs by itself
 * once after each panel update. */
export function RepairAll() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["repair-status"], queryFn: api.repairStatus });
  const [jobId, setJobId] = useState<string>();
  const run = useMutation({ mutationFn: api.repairAll, onSuccess: (r) => setJobId(r.job.id) });
  const last = q.data?.last;
  const drifted = q.data?.sites ?? [];
  const running = jobId ?? (q.data?.busy && last?.state === "running" ? last.id : undefined);
  return (
    <Card
      title="Repair"
      info="Writes the server-wide settings and every site's configuration, cron jobs and SSH access again from the panel's settings. It runs by itself after each panel update."
      actions={
        q.data &&
        (drifted.length > 0 ? (
          <Badge tone="bad">{drifted.length} need repair</Badge>
        ) : (
          <Badge tone="good">In order</Badge>
        ))
      }
    >
      <div className="space-y-4">
        {drifted.length > 0 && (
          <ul className="space-y-1.5 text-sm">
            {drifted.map((d) => (
              <li key={d.id}>
                <button className="text-accent-strong hover:underline" onClick={() => navigate(`/sites/${d.id}`)}>
                  {d.domain}
                </button>
                : {d.problems.map((p) => p.text).join("; ")}
              </li>
            ))}
          </ul>
        )}
        {running ? (
          <JobProgress
            key={running}
            jobId={running}
            onFinished={() => {
              setJobId(undefined);
              void qc.invalidateQueries({ queryKey: ["repair-status"] });
              void qc.invalidateQueries({ queryKey: ["sites"] });
            }}
          />
        ) : (
          last && (
            <p className="text-sm text-ink-muted">
              Last run {formatDateTime(last.created_at)}: {last.title},{" "}
              {last.state === "succeeded" ? "everything in order" : last.state}
              {last.error ? ` (${last.error})` : ""}.
            </p>
          )
        )}
        {run.isError && <Alert>{errorMessage(run.error)}</Alert>}
        <Button
          variant={drifted.length > 0 ? "primary" : "secondary"}
          disabled={!!running || run.isPending}
          onClick={() => run.mutate()}
        >
          <RefreshCw size={16} aria-hidden /> Repair everything
        </Button>
      </div>
    </Card>
  );
}
