import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, Job, Site } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Card, Secrets } from "../../components/ui";
import { Shown } from "./wordpress/common";
import { InstallForm } from "./wordpress/InstallForm";
import { Manage } from "./wordpress/Manage";

export default function WordPress({ site }: { site: Site }) {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["wordpress", site.id], queryFn: () => api.wordpress(site.id), staleTime: 30_000 });
  const jobs = useQuery({
    queryKey: ["jobs", site.slug],
    queryFn: () => api.jobs(100),
    select: (d) => d.jobs.filter((j) => j.target === `site:${site.slug}` && j.kind.startsWith("wordpress.")),
  });
  const [job, setJob] = useState<Job>();
  const [shown, setShown] = useState<Shown>();
  const running = job ?? jobs.data?.find((j) => j.state === "running");

  const done = () => {
    setJob(undefined);
    void qc.invalidateQueries({ queryKey: ["wordpress", site.id] });
    void qc.invalidateQueries({ queryKey: ["jobs"] });
    void qc.invalidateQueries({ queryKey: ["cron", site.id] });
    void qc.invalidateQueries({ queryKey: ["databases", site.id] });
  };

  return (
    <div className="space-y-6">
      {shown && <Secrets title={shown.title} items={shown.items} onDismiss={() => setShown(undefined)} />}
      {running && (
        <Card title={running.title}>
          <JobProgress key={running.id} jobId={running.id} onFinished={done} />
        </Card>
      )}
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      {!q.data && !q.isError && (
        <Card>
          <p className="text-sm text-ink-muted">Checking WordPress…</p>
        </Card>
      )}
      {q.data && !running && !q.data.installed && (
        <InstallForm
          site={site}
          status={q.data}
          onStarted={(j, s) => {
            setJob(j);
            setShown(s);
          }}
        />
      )}
      {q.data && q.data.installed && !running && <Manage site={site} status={q.data} onJob={setJob} />}
    </div>
  );
}
