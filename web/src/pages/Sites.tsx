import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { Plus } from "lucide-react";
import { api, errorMessage, Site } from "../api";
import { formatBytes } from "../format";
import {
  Alert,
  Badge,
  Button,
  Card,
  EmptyState,
  PageHeader,
  Row,
  SearchBox,
  SegmentBar,
  TableScroll,
  Td,
  Th,
} from "../components/ui";
import { navigate } from "../router";
import { useIsAdmin } from "../session";
import { canonical, httpsSummary, siteKindLabel, siteStatus, SiteTile } from "./site/common";
import { StackSetup, StackSummary } from "./sites/Stack";
import { RepairAll } from "./sites/RepairAll";

const nf = new Intl.NumberFormat();

type Filter = "all" | "running" | "problem" | "busy";

function filterOf(s: Site): Exclude<Filter, "all"> {
  if (s.state === "error" || s.ssl_state === "error") return "problem";
  if (s.state !== "active" || s.busy) return "busy";
  return "running";
}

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
  const [filter, setFilter] = useState<Filter>("all");
  const [search, setSearch] = useState("");
  const admin = useIsAdmin();

  const list = sitesQ.data?.sites ?? [];
  const sizes = sitesQ.data?.usage ?? {};
  const allSpace = list.reduce((a, s) => a + (sizes[s.id]?.total ?? 0), 0);
  const visitors = sitesQ.data?.visitors ?? {};
  const counts = { running: 0, problem: 0, busy: 0 };
  for (const s of list) counts[filterOf(s)]++;
  const needle = search.trim().toLowerCase();
  const shown = list.filter(
    (s) =>
      (filter === "all" || filterOf(s) === filter) &&
      (!needle || [s.display_domain, ...s.aliases].some((d) => d.toLowerCase().includes(needle))),
  );

  const header = (
    <PageHeader
      title={admin ? "Websites" : "Your websites"}
      subtitle={
        list.length
          ? `${list.length} website${list.length === 1 ? "" : "s"} on this server${allSpace ? `, using ${formatBytes(allSpace)} of disk` : ""}`
          : undefined
      }
      actions={
        admin &&
        stackQ.data?.stack.configured && (
          <Button onClick={() => navigate("/sites/new")}>
            <Plus size={16} aria-hidden /> Add website
          </Button>
        )
      }
    />
  );

  if (stackQ.isError)
    return (
      <>
        {header}
        <Alert>{errorMessage(stackQ.error)}</Alert>
      </>
    );
  if (!stackQ.data) return header;
  const { stack, busy } = stackQ.data;
  if (!stack.nginx.installed || !stack.configured) {
    return (
      <>
        {header}
        {admin ? (
          <StackSetup stack={stack} busy={busy} />
        ) : (
          <Card>
            <EmptyState title="No websites yet" />
          </Card>
        )}
      </>
    );
  }

  return (
    <>
      {header}
      {list.length > 0 && (
        <SegmentBar
          label="Show"
          current={filter}
          onSelect={(id) => setFilter(id as Filter)}
          items={[
            { id: "all", label: "All", count: list.length },
            { id: "running", label: "Running", count: counts.running },
            ...(counts.problem
              ? [{ id: "problem", label: "Has a problem", count: counts.problem, tone: "red" as const }]
              : []),
            ...(counts.busy ? [{ id: "busy", label: "Being changed", count: counts.busy }] : []),
          ]}
          trailing={<SearchBox label="Search websites" value={search} onChange={setSearch} className="w-56" />}
        />
      )}

      <Row>
        <Card>
          {sitesQ.isError && <Alert>{errorMessage(sitesQ.error)}</Alert>}
          {sitesQ.data && list.length === 0 && (
            <EmptyState title="No websites yet">
              {admin
                ? "Add your first website. You can install WordPress on it or upload your own files."
                : "No websites have been shared with your account yet. Ask the server's owner."}
            </EmptyState>
          )}
          {list.length > 0 && shown.length === 0 && <EmptyState title="No website matches" />}
          {shown.length > 0 && (
            <TableScroll label="Websites">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>Website</Th>
                    <Th>Type</Th>
                    <Th>Status</Th>
                    <Th>HTTPS</Th>
                    <Th right>Visitors today</Th>
                    <Th right>Disk</Th>
                    <Th right>
                      <span className="sr-only">Actions</span>
                    </Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {shown.map((s) => {
                    const st = siteStatus(s);
                    const https = httpsSummary(s);
                    return (
                      <tr
                        key={s.id}
                        className={
                          st.tone === "red"
                            ? "bg-gradient-to-r from-red-soft/80 via-red-soft/20 to-transparent"
                            : "hover:bg-surface-muted/60"
                        }
                      >
                        <Td>
                          <div className="flex items-center gap-3">
                            <SiteTile site={s} />
                            <a
                              href={`/sites/${s.id}`}
                              onClick={(e) => {
                                e.preventDefault();
                                navigate(`/sites/${s.id}`);
                              }}
                              className="font-medium text-ink hover:text-brand-strong hover:underline [overflow-wrap:anywhere]"
                            >
                              {s.display_domain}
                            </a>
                            {s.staging_of ? <Badge tone="amber">Staging</Badge> : null}
                          </div>
                        </Td>
                        <Td className="whitespace-nowrap text-ink-muted">{siteKindLabel(s)}</Td>
                        <Td>
                          <Badge tone={st.tone} dot>
                            {st.label}
                          </Badge>
                        </Td>
                        <Td className="whitespace-nowrap">
                          <span
                            className={
                              https.tone === "green"
                                ? "text-ink-muted"
                                : https.tone === "red"
                                  ? "font-medium text-red"
                                  : https.tone === "amber"
                                    ? "font-medium text-amber"
                                    : "text-ink-faint"
                            }
                          >
                            {https.text}
                          </span>
                        </Td>
                        <Td right className="whitespace-nowrap tabular-nums text-ink-muted">
                          {nf.format(visitors[s.id] ?? 0)}
                        </Td>
                        <Td right className="whitespace-nowrap tabular-nums text-ink-muted">
                          {sizes[s.id] ? formatBytes(sizes[s.id]!.total) : "–"}
                        </Td>
                        <Td right>
                          <a
                            href={`${s.ssl_state === "active" ? "https" : "http"}://${canonical(s)}`}
                            target="_blank"
                            rel="noreferrer"
                            className="text-xs font-medium text-brand-strong hover:underline"
                          >
                            Visit
                          </a>
                        </Td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>
      </Row>

      {admin && (
        <Row className="xl:grid-cols-2">
          <StackSummary stack={stack} busy={busy} />
          <RepairAll />
        </Row>
      )}
    </>
  );
}
