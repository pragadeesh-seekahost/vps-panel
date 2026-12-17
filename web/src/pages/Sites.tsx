import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { ChevronRight, Globe, Plus } from "lucide-react";
import { api, errorMessage } from "../api";
import { formatBytes } from "../format";
import { Alert, Badge, Button, Card, EmptyState } from "../components/ui";
import { navigate } from "../router";
import { useIsAdmin } from "../session";
import { siteKindLabel, siteStateBadge, sslBadge } from "./site/common";
import { StackSetup, StackSummary } from "./sites/Stack";
import { RepairAll } from "./sites/RepairAll";
import { AddSite } from "./sites/AddSite";

export default function Sites() {
  const stackQ = useQuery({
    queryKey: ["stack"],
    queryFn: api.stack,
    refetchInterval: (q) => (q.state.data?.busy ? 5000 : false),
  });
  const sitesQ = useQuery({
    queryKey: ["sites"],
    queryFn: api.sites,
    refetchInterval: (q) => (q.state.data?.sites.some((s) => s.busy) ? 3000 : false),
  });
  const [adding, setAdding] = useState(false);
  const admin = useIsAdmin();

  if (stackQ.isError) return <Alert>{errorMessage(stackQ.error)}</Alert>;
  if (!stackQ.data) return <p className="text-sm text-ink-muted">Loading…</p>;
  const { stack, busy } = stackQ.data;
  if (!stack.nginx.installed || !stack.configured) {
    return admin ? (
      <StackSetup stack={stack} busy={busy} />
    ) : (
      <Card>
        <EmptyState icon={<Globe size={22} aria-hidden />} title="No sites yet" />
      </Card>
    );
  }

  const list = sitesQ.data?.sites ?? [];
  const sizes = sitesQ.data?.usage ?? {};
  const measured = list.filter((s) => sizes[s.id]);
  const allSpace = measured.reduce((a, s) => a + sizes[s.id]!.total, 0);
  return (
    <div className="space-y-6">
      {adding && (
        <AddSite
          stack={stack}
          nodeVersions={stackQ.data.node_versions}
          defaultNode={stackQ.data.default_node}
          pythonVersions={stackQ.data.python_versions}
          defaultPython={stackQ.data.default_python}
          onClose={() => setAdding(false)}
        />
      )}
      <Card
        title="Sites"
        description={
          list.length
            ? `${list.length} site${list.length === 1 ? "" : "s"} on this server${measured.length ? ` · ${formatBytes(allSpace)} of disk` : ""}`
            : undefined
        }
        actions={
          admin &&
          !adding && (
            <Button onClick={() => setAdding(true)}>
              <Plus size={16} aria-hidden /> Add site
            </Button>
          )
        }
      >
        {sitesQ.isError && <Alert>{errorMessage(sitesQ.error)}</Alert>}
        {sitesQ.data && list.length === 0 && (
          <div className="flex flex-col items-center gap-3 py-10 text-center">
            <span className="flex h-12 w-12 items-center justify-center rounded-card bg-accent/15 text-accent-strong">
              <Globe size={22} aria-hidden />
            </span>
            <div className="text-sm font-medium">No sites yet</div>
            <p className="max-w-sm text-sm text-ink-muted">
              {admin
                ? "Add your first site. You can install WordPress on it or upload your own files."
                : "No sites have been shared with your account yet. Ask the server's owner."}
            </p>
          </div>
        )}
        <ul className="divide-y divide-line">
          {list.map((s) => (
            <li key={s.id}>
              <button
                type="button"
                onClick={() => navigate(`/sites/${s.id}`)}
                className="flex w-full flex-wrap items-center justify-between gap-3 rounded-control px-2 py-3.5 text-left hover:bg-surface-raised/50"
              >
                <div className="flex min-w-0 items-center gap-3">
                  <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-control bg-surface-raised text-ink-muted">
                    <Globe size={17} aria-hidden />
                  </span>
                  <div className="min-w-0">
                    <div className="truncate text-sm font-medium">{s.display_domain}</div>
                    <div className="truncate text-xs text-ink-muted">
                      {siteKindLabel(s)}
                      {s.aliases.length > 0 && ` · +${s.aliases.length} domain${s.aliases.length === 1 ? "" : "s"}`}
                    </div>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  {sizes[s.id] && (
                    <span
                      className="mr-1 text-xs tabular-nums text-ink-muted"
                      title="Disk space on this server: files, databases and backups kept here"
                    >
                      {formatBytes(sizes[s.id]!.total)}
                    </span>
                  )}
                  {sslBadge(s)}
                  {s.staging_of ? <Badge tone="warn">Staging</Badge> : null}
                  {siteStateBadge(s)}
                  <ChevronRight size={16} className="text-ink-faint" aria-hidden />
                </div>
              </button>
            </li>
          ))}
        </ul>
      </Card>
      {admin && <StackSummary stack={stack} busy={busy} />}
      {admin && <RepairAll />}
    </div>
  );
}
