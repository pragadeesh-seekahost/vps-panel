import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { api, errorMessage, Job } from "../api";
import JobProgress from "../components/JobProgress";
import { Alert, Card, Row } from "../components/ui";
import { navigate } from "../router";
import Access from "./site/Access";
import AppTab from "./site/App";
import SiteBackups from "./site/Backups";
import { useSiteJobs } from "./site/common";
import Cron from "./site/Cron";
import Databases from "./site/Databases";
import DeployTab from "./site/deploy";
import Files from "./site/Files";
import Overview from "./site/Overview";
import Redirects from "./site/Redirects";
import SettingsTab from "./site/settings";
import { SiteTop } from "./site/SiteTop";
import Stats from "./site/Stats";
import TerminalTab from "./site/TerminalTab";
import Usage from "./site/Usage";
import WordPress from "./site/WordPress";

export default function SiteDetail({ id, tab }: { id: number; tab: string }) {
  const qc = useQueryClient();
  const q = useQuery({
    queryKey: ["site", id],
    queryFn: () => api.site(id),
    refetchInterval: (query) => (query.state.data?.site.busy ? 3000 : false),
  });
  const site = q.data?.site;
  const jobs = useSiteJobs(site);
  const [jobId, setJobId] = useState<string>();
  const running = jobId ?? jobs.data?.find((j) => j.state === "running")?.id;
  const last = jobs.data?.[0];

  const refresh = (j: Job) => {
    void qc.invalidateQueries({ queryKey: ["site", id] });
    void qc.invalidateQueries({ queryKey: ["sites"] });
    void qc.invalidateQueries({ queryKey: ["jobs"] });
    void qc.invalidateQueries({ queryKey: ["site-backups", id] });
    void qc.invalidateQueries({ queryKey: ["deploy", id] });
    if (j.kind === "site.delete" && j.state === "succeeded") navigate("/sites");
  };

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!site) return <p className="text-sm text-ink-muted">Loading…</p>;
  const ready = site.state === "active" || site.state === "error";

  let content = null;
  if (site.state === "deleting") content = null;
  else if (tab === "settings") content = <SettingsTab site={site} jobs={jobs.data ?? []} onJob={setJobId} />;
  else if (!ready) content = <Alert tone="info">The site is still being set up.</Alert>;
  else if (tab === "overview") content = <Overview site={site} />;
  else if (tab === "app" && site.app) content = <AppTab site={site} onJob={setJobId} />;
  else if (tab === "wordpress" && site.kind === "php") content = <WordPress site={site} />;
  else if (tab === "deploy") content = <DeployTab site={site} onJob={setJobId} />;
  else if (tab === "stats") content = <Stats site={site} />;
  else if (tab === "usage") content = <Usage site={site} />;
  else if (tab === "files") content = <Files site={site} />;
  else if (tab === "databases") content = <Databases site={site} />;
  else if (tab === "redirects")
    content = <Redirects key={JSON.stringify(site.redirects)} site={site} onJob={setJobId} />;
  else if (tab === "cron") content = <Cron site={site} />;
  else if (tab === "access") content = <Access site={site} />;
  else if (tab === "terminal") content = <TerminalTab site={site} />;
  else if (tab === "backups") content = <SiteBackups site={site} />;

  return (
    <>
      <SiteTop site={site} tab={tab} onJob={setJobId} />
      {running && (
        <Row>
          <Card title={jobs.data?.find((j) => j.id === running)?.title ?? "Working…"}>
            <JobProgress
              key={running}
              jobId={running}
              onFinished={(j) => {
                setJobId(undefined);
                refresh(j);
              }}
            />
          </Card>
        </Row>
      )}
      {!running && site.state === "error" && last && last.state !== "succeeded" && (
        <Row>
          <Card title="The last change did not complete">
            <JobProgress key={last.id} jobId={last.id} />
          </Card>
        </Row>
      )}
      {content && <div className="mt-6">{content}</div>}
    </>
  );
}
