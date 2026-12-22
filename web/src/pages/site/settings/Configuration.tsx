import { useMutation, useQuery } from "@tanstack/react-query";
import { FileCheck2, History as HistoryIcon } from "lucide-react";
import { api, errorMessage, Job, Site } from "../../../api";
import { Alert, Badge, Button, Card, TableScroll, Td, Th } from "../../../components/ui";
import { formatDateTime } from "../../../format";

export function Configuration({
  site,
  onJob,
  highlight,
}: {
  site: Site;
  onJob: (id: string) => void;
  highlight: boolean;
}) {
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
      follow
      title="Configuration"
      icon={<FileCheck2 />}
      wash={highlight && broken ? "warm" : undefined}
      bodyClass="flex flex-col"
      actions={q.data && (broken ? <Badge tone="red">Needs repair</Badge> : <Badge tone="green">In order</Badge>)}
    >
      {q.isLoading || site.busy ? (
        <p className="text-sm text-ink-muted">Checking…</p>
      ) : q.isError ? (
        <Alert>{errorMessage(q.error)}</Alert>
      ) : problems.length > 0 ? (
        <ul className="space-y-1.5 text-sm">
          {problems.map((p) => (
            <li key={p.path + p.problem} className="[overflow-wrap:anywhere]">
              {p.text}
            </li>
          ))}
        </ul>
      ) : site.state === "error" ? (
        <p className="text-sm">The files match, but the last change did not complete. A repair finishes it.</p>
      ) : (
        <p className="text-sm text-ink-muted">Everything matches the panel&apos;s settings.</p>
      )}
      {repair.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(repair.error)}</Alert>
        </div>
      )}
      <div className="mt-auto flex flex-wrap items-center gap-4 pt-5">
        <Button
          variant={broken ? "primary" : "secondary"}
          disabled={site.busy || repair.isPending}
          onClick={() => repair.mutate()}
        >
          Repair
        </Button>
        <span className="text-xs text-ink-faint">
          Writes the web server, PHP or app, cron and SSH files again. Your files and databases are not touched.
        </span>
      </div>
    </Card>
  );
}

const result: Record<Job["state"], { tone: "green" | "brand" | "red" | "amber"; text: string }> = {
  succeeded: { tone: "green", text: "Done" },
  running: { tone: "brand", text: "Running" },
  failed: { tone: "red", text: "Failed" },
  interrupted: { tone: "amber", text: "Interrupted" },
};

export function History({ jobs }: { jobs: Job[] }) {
  return (
    <Card title="Recent changes" icon={<HistoryIcon />}>
      {jobs.length === 0 ? (
        <p className="text-sm text-ink-muted">No changes yet.</p>
      ) : (
        <TableScroll label="Recent changes">
          <table className="w-full">
            <thead className="border-b border-line">
              <tr>
                <Th>Change</Th>
                <Th>When</Th>
                <Th right>Result</Th>
              </tr>
            </thead>
            <tbody className="divide-y divide-line">
              {jobs.slice(0, 8).map((j) => {
                const r = result[j.state];
                return (
                  <tr key={j.id}>
                    <Td>{j.title}</Td>
                    <Td className="whitespace-nowrap text-ink-muted">{formatDateTime(j.created_at)}</Td>
                    <Td right>
                      <Badge tone={r.tone}>{r.text}</Badge>
                    </Td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </TableScroll>
      )}
    </Card>
  );
}
