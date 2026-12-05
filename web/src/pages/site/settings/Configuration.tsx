import { useMutation, useQuery } from "@tanstack/react-query";
import { RefreshCw } from "lucide-react";
import { api, errorMessage, Job, Site } from "../../../api";
import { Alert, Badge, Button, Card } from "../../../components/ui";
import { timeAgo } from "../../../format";

/** Configuration: the site's files on the server, compared with its
 * settings, and a repair that writes them again. */
export function Configuration({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const q = useQuery({
    queryKey: ["site-check", site.id, site.busy],
    queryFn: () => api.siteCheck(site.id),
    enabled: !site.busy,
  });
  const repair = useMutation({ mutationFn: () => api.repairSite(site.id), onSuccess: (r) => onJob(r.job.id) });
  const problems = q.data?.problems ?? [];
  const broken = problems.length > 0 || site.state === "error";
  return (
    <Card
      title="Configuration"
      info="This site's files on the server (web server, PHP or app, cron jobs, SSH access), compared with its settings in the panel."
      actions={q.data && (broken ? <Badge tone="bad">Needs repair</Badge> : <Badge tone="good">In order</Badge>)}
    >
      <div className="space-y-4">
        {q.isLoading || site.busy ? (
          <p className="text-sm text-ink-muted">Checking…</p>
        ) : q.isError ? (
          <Alert>{errorMessage(q.error)}</Alert>
        ) : problems.length > 0 ? (
          <ul className="space-y-1.5 text-sm">
            {problems.map((p) => (
              <li key={p.path + p.problem} className="break-words">
                {p.text}
              </li>
            ))}
          </ul>
        ) : site.state === "error" ? (
          <p className="text-sm">The files match, but the last change did not complete. A repair finishes it.</p>
        ) : (
          <p className="text-sm text-ink-muted">Everything matches the panel's settings.</p>
        )}
        <p className="text-xs text-ink-muted">
          Repair writes the configuration, cron jobs and SSH access again from the panel's settings and reloads only
          what changed. Edits made by hand to these files are replaced. Your website's own files and databases are not
          touched.
        </p>
        {repair.isError && <Alert>{errorMessage(repair.error)}</Alert>}
        <Button
          variant={broken ? "primary" : "secondary"}
          disabled={site.busy || repair.isPending}
          onClick={() => repair.mutate()}
        >
          <RefreshCw size={16} aria-hidden /> Repair
        </Button>
      </div>
    </Card>
  );
}

export function History({ jobs }: { jobs: Job[] }) {
  if (jobs.length === 0) return null;
  return (
    <Card title="Recent changes">
      <ul className="space-y-2 text-sm">
        {jobs.slice(0, 8).map((j) => (
          <li key={j.id} className="flex flex-wrap items-center justify-between gap-2">
            <span>{j.title}</span>
            <span className="flex items-center gap-2 text-xs text-ink-muted">
              {timeAgo(j.created_at)}
              <Badge tone={j.state === "succeeded" ? "good" : j.state === "running" ? "accent" : "bad"}>
                {j.state}
              </Badge>
            </span>
          </li>
        ))}
      </ul>
    </Card>
  );
}
