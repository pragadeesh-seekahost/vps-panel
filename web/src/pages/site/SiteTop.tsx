import { useMutation, useQuery } from "@tanstack/react-query";
import { api, errorMessage, Site } from "../../api";
import { Alert, Badge, BackLink, Button, SegmentBar } from "../../components/ui";
import { useCanEdit } from "../../session";
import { canonical, siteKindLabel, siteStateBadge, SiteTile } from "./common";
import { siteSections } from "./sections";

const created = (iso: string) =>
  new Date(iso).toLocaleDateString(undefined, { day: "numeric", month: "long", year: "numeric" });

/** The top of every website page: the way back, the site's header card and its sections. */
export function SiteTop({ site, tab, onJob }: { site: Site; tab: string; onJob: (id: string) => void }) {
  const canEdit = useCanEdit();
  const ready = site.state === "active" || site.state === "error";
  const wp = useQuery({
    queryKey: ["wordpress", site.id],
    queryFn: () => api.wordpress(site.id),
    enabled: site.kind === "php" && ready,
    staleTime: 30_000,
  });
  const dests = useQuery({
    queryKey: ["site-backup-destinations", site.id],
    queryFn: () => api.siteBackupDestinations(site.id),
    enabled: canEdit && ready,
  });
  const first = dests.data?.destinations[0];
  const backup = useMutation({
    mutationFn: () => api.siteBackupNow(site.id, first!.id),
    onSuccess: (r) => onJob(r.job.id),
  });
  const login = useMutation({
    mutationFn: async () => {
      // Open the tab inside the click so pop-up blockers allow it.
      const win = window.open("about:blank", "_blank");
      try {
        const r = await api.wordpressLogin(site.id);
        if (win) {
          win.opener = null;
          win.location.href = r.url;
        } else {
          window.location.href = r.url;
        }
      } catch (e) {
        win?.close();
        throw e;
      }
    },
  });
  const scheme = site.ssl_state === "active" ? "https" : "http";

  return (
    <>
      <BackLink label="Websites" path="/sites" />
      <section className="rounded-card border-card border-edge bg-surface">
        <div className="flex flex-wrap items-center justify-between gap-6 p-6">
          <div className="flex min-w-0 items-center gap-4">
            <SiteTile site={site} large />
            <div className="min-w-0">
              <div className="flex flex-wrap items-center gap-3">
                <h1 className="text-xl font-medium [overflow-wrap:anywhere]">{site.display_domain}</h1>
                {siteStateBadge(site)}
                {site.staging_of ? <Badge tone="amber">Staging copy</Badge> : null}
              </div>
              <p className="mt-1 text-sm text-ink-muted">
                {siteKindLabel(site)}, created {created(site.created_at)}
              </p>
            </div>
          </div>
          <div className="flex flex-wrap gap-3">
            <a
              href={`${scheme}://${canonical(site)}/`}
              target="_blank"
              rel="noreferrer noopener"
              className="inline-flex h-10 items-center rounded-full border border-line-strong bg-surface px-4 text-sm font-medium text-ink hover:bg-surface-muted"
            >
              Visit website
            </a>
            {canEdit && wp.data?.installed && (
              <Button variant="secondary" disabled={login.isPending} onClick={() => login.mutate()}>
                WordPress admin
              </Button>
            )}
            {first && site.state === "active" && (
              <Button disabled={site.busy || backup.isPending} onClick={() => backup.mutate()}>
                Back up now
              </Button>
            )}
          </div>
        </div>
      </section>
      {(backup.isError || login.isError) && (
        <div className="mt-4">
          <Alert>{errorMessage(backup.error ?? login.error)}</Alert>
        </div>
      )}
      {site.state !== "deleting" && (
        <SegmentBar className="mt-6" label="Website sections" items={siteSections(site)} current={tab} />
      )}
    </>
  );
}
