import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ExternalLink, FolderOpen } from "lucide-react";
import { api, errorMessage, Job } from "../api";
import JobProgress from "../components/JobProgress";
import { Alert, Badge, Card, Tabs, Tile } from "../components/ui";
import { formatDateTime } from "../format";
import { navigate } from "../router";
import Access from "./site/Access";
import SiteBackups from "./site/Backups";
import Cron from "./site/Cron";
import Files from "./site/Files";
import WordPress from "./site/WordPress";
import Databases from "./site/Databases";
import TerminalTab from "./site/TerminalTab";
import AppTab from "./site/App";
import Staging from "./site/Staging";
import Redirects from "./site/Redirects";
import Stats from "./site/Stats";
import Usage from "./site/Usage";
import { siteTabs } from "./site/tabs";
import { useCanEdit, useIsAdmin } from "../session";
import { canonical, siteKindLabel, siteStateBadge, sslBadge, useSiteJobs } from "./site/common";
import { PHPLimits } from "./site/settings/PHPLimits";
import { Settings } from "./site/settings/Settings";
import { HTTPS } from "./site/settings/HTTPS";
import { DeleteSite } from "./site/settings/DeleteSite";
import { Configuration, History } from "./site/settings/Configuration";

export default function SiteDetail({ id, tab }: { id: number; tab: string }) {
  const qc = useQueryClient();
  const admin = useIsAdmin();
  const canEdit = useCanEdit();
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
    if (j.kind === "site.delete" && j.state === "succeeded") navigate("/sites");
  };

  // The way back to the list is on the title line (App.tsx).
  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!site) return <p className="text-sm text-ink-muted">Loading…</p>;
  const scheme = site.ssl_state === "active" ? "https" : "http";

  return (
    <div className="space-y-6">
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="min-w-0">
            <div className="flex flex-wrap items-center gap-2">
              <h2 className="truncate text-xl font-semibold">{site.display_domain}</h2>
              {siteStateBadge(site)}
              {sslBadge(site)}
              {site.staging_of ? <Badge tone="warn">Staging copy</Badge> : null}
            </div>
            <div className="mt-1 text-sm text-ink-muted">
              {siteKindLabel(site)} · created {formatDateTime(site.created_at)}
            </div>
          </div>
          <a
            href={`${scheme}://${canonical(site)}/`}
            target="_blank"
            rel="noreferrer noopener"
            className="inline-flex h-10 items-center gap-2 rounded-control border border-line bg-surface-raised px-4 text-sm font-medium hover:border-line-strong"
          >
            Visit site <ExternalLink size={14} aria-hidden />
          </a>
        </div>
        <div className="mt-5 grid gap-3 md:grid-cols-2">
          <Tile>
            <div className="flex items-center gap-2 text-xs text-ink-muted">
              <FolderOpen size={14} aria-hidden /> {site.app ? "App folder" : "Files folder"}
            </div>
            <div className="mt-1 break-all font-mono text-sm">
              {site.app ? site.doc_root.replace(/\/public$/, "/app") : site.doc_root}
            </div>
          </Tile>
          <Tile>
            <div className="text-xs text-ink-muted">System user</div>
            <div className="mt-1 font-mono text-sm">{site.system_user}</div>
          </Tile>
        </div>
      </Card>

      {running && (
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
      )}
      {!running && site.state === "error" && last && last.state !== "succeeded" && (
        <Card title="The last change did not complete">
          <JobProgress key={last.id} jobId={last.id} />
        </Card>
      )}

      {site.state !== "deleting" && (
        <>
          <Tabs
            label="Site sections"
            tabs={siteTabs.filter((t) => (t.id !== "app" || site.app) && (t.id !== "wordpress" || site.kind === "php"))}
            current={tab}
            onSelect={(t) => navigate(t === "overview" ? `/sites/${site.id}` : `/sites/${site.id}/${t}`)}
          />
          {tab === "overview" && (
            <>
              <HTTPS site={site} onJob={setJobId} readOnly={!canEdit} />
              {canEdit && (
                <Settings key={`${site.php}-${site.www}-${site.aliases.join()}`} site={site} onJob={setJobId} />
              )}
              {canEdit && site.kind === "php" && site.php_settings && (
                <PHPLimits key={JSON.stringify(site.php_settings)} site={site} onJob={setJobId} />
              )}
              {canEdit && <Configuration site={site} onJob={setJobId} />}
              {admin && (site.state === "active" || site.state === "error") && <Staging site={site} onJob={setJobId} />}
              <History jobs={jobs.data ?? []} />
              {admin && <DeleteSite site={site} onJob={setJobId} />}
            </>
          )}
          {tab !== "overview" && site.state !== "active" && site.state !== "error" && (
            <Alert tone="info">The site is still being set up.</Alert>
          )}
          {tab === "app" && site.app && (site.state === "active" || site.state === "error") && (
            <AppTab site={site} onJob={setJobId} />
          )}
          {tab === "wordpress" && site.kind === "php" && (site.state === "active" || site.state === "error") && (
            <WordPress site={site} />
          )}
          {tab === "stats" && (site.state === "active" || site.state === "error") && <Stats site={site} />}
          {tab === "usage" && (site.state === "active" || site.state === "error") && <Usage site={site} />}
          {tab === "files" && (site.state === "active" || site.state === "error") && <Files site={site} />}
          {tab === "databases" && (site.state === "active" || site.state === "error") && <Databases site={site} />}
          {tab === "redirects" && (site.state === "active" || site.state === "error") && (
            <Redirects key={JSON.stringify(site.redirects)} site={site} onJob={setJobId} />
          )}
          {tab === "cron" && (site.state === "active" || site.state === "error") && <Cron site={site} />}
          {tab === "access" && (site.state === "active" || site.state === "error") && <Access site={site} />}
          {tab === "terminal" && (site.state === "active" || site.state === "error") && <TerminalTab site={site} />}
          {tab === "backups" && (site.state === "active" || site.state === "error") && <SiteBackups site={site} />}
        </>
      )}
    </div>
  );
}
