import { useQuery } from "@tanstack/react-query";
import { ArchiveRestore, Boxes, Cpu, FileCheck2, Lock, Settings2, Users } from "lucide-react";
import { api, Site } from "../../api";
import { Badge, Card, Detail, Details, Kpi, LinkButton, Row } from "../../components/ui";
import { formatBytes, formatDate, formatDateTime, timeAgo } from "../../format";
import { navigate } from "../../router";
import { useCanEdit } from "../../session";
import { httpsSummary, serverAddress } from "./common";
import { Bars } from "./Stats";

const nf = new Intl.NumberFormat();

function wwwText(s: Site): string {
  if (s.www === "off") return "Only this name";
  return s.www === "www" ? "www (main address)" : "www (redirects)";
}

export default function Overview({ site }: { site: Site }) {
  const canEdit = useCanEdit();
  const settings = `/sites/${site.id}/settings`;
  const change = canEdit ? <LinkButton onClick={() => navigate(settings)}>Change</LinkButton> : undefined;
  const today = useQuery({
    queryKey: ["site-stats", site.id, "today"],
    queryFn: () => api.siteStats(site.id, "today"),
    refetchInterval: 60_000,
  });
  const month = useQuery({
    queryKey: ["site-stats", site.id, "30d"],
    queryFn: () => api.siteStats(site.id, "30d"),
  });
  const usage = useQuery({ queryKey: ["site-usage", site.id], queryFn: () => api.siteUsage(site.id) });
  const sites = useQuery({ queryKey: ["sites"], queryFn: api.sites });
  const staging = sites.data?.sites.find((s) => s.staging_of === site.id);
  const live = site.staging_of ? sites.data?.sites.find((s) => s.id === site.staging_of) : undefined;
  const t = today.data?.totals;
  const u = usage.data?.summary;
  const ip = serverAddress();
  const folder = site.app
    ? site.doc_root.replace(/\/public$/, "/app")
    : site.web_folder
      ? `public/${site.web_folder}`
      : "public";

  return (
    <>
      <div className="grid grid-cols-2 gap-6 xl:grid-cols-4">
        <Kpi
          label="Visitors today"
          value={t ? nf.format(t.visitors) : "–"}
          trailing={today.data?.week_ago && <WeekChange {...today.data.week_ago} />}
        />
        <Kpi label="Page views today" value={t ? nf.format(t.page_views) : "–"} />
        <Kpi label="Data sent today" value={t ? formatBytes(t.bytes) : "–"} />
        <Kpi label="Disk used" value={u ? formatBytes(u.files + u.databases) : "–"}>
          {u && (
            <div className="mt-2 text-sm text-ink-muted">
              Files {formatBytes(u.files)}, databases {formatBytes(u.databases)}
            </div>
          )}
        </Kpi>
      </div>

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Visitors"
          icon={<Users />}
          actions={
            <>
              <span className="text-sm text-ink-faint">Last 30 days</span>
              <LinkButton onClick={() => navigate(`/sites/${site.id}/stats`)}>All stats</LinkButton>
            </>
          }
        >
          {month.data && month.data.since === "" ? (
            <p className="text-sm text-ink-muted">
              No visits yet. They appear here a few minutes after the site&apos;s first visitors.
            </p>
          ) : month.data ? (
            <Bars points={month.data.series} metric="visitors" range="30d" h={220} />
          ) : (
            <p className="text-sm text-ink-muted">Loading…</p>
          )}
        </Card>
        <Card className="xl:col-span-4" follow title="Details" icon={<Settings2 />}>
          <Details>
            <Detail k="Also answers to" action={change}>
              {wwwText(site)}
              {site.aliases.length > 0 && `, ${site.aliases.length} more`}
            </Detail>
            <Detail k={site.app ? "App folder" : "Files folder"}>
              <span className="font-mono text-[13px]">{folder}</span>
            </Detail>
            {site.kind === "php" && (
              <Detail k="PHP version" action={change}>
                {site.php}
              </Detail>
            )}
            {site.app?.version && (
              <Detail
                k={site.kind === "node" ? "Node.js" : "Python"}
                action={change && <LinkButton onClick={() => navigate(`/sites/${site.id}/app`)}>Change</LinkButton>}
              >
                {site.app.version}
              </Detail>
            )}
            <Detail k="System user">
              <span className="font-mono text-[13px]">{site.system_user}</span>
            </Detail>
            {ip && <Detail k="Server address">{ip}</Detail>}
            {staging && (
              <Detail
                k="Staging copy"
                action={<LinkButton onClick={() => navigate(`/sites/${staging.id}`)}>Open</LinkButton>}
              >
                {staging.display_domain}
              </Detail>
            )}
            {live && (
              <Detail k="Copy of" action={<LinkButton onClick={() => navigate(`/sites/${live.id}`)}>Open</LinkButton>}>
                {live.display_domain}
              </Detail>
            )}
          </Details>
        </Card>
      </Row>

      <Row className="xl:grid-cols-3">
        <HTTPSCard site={site} />
        {site.kind === "php" ? (
          <WordPressCard site={site} />
        ) : site.app ? (
          <AppCard site={site} />
        ) : (
          <ConfigCard site={site} />
        )}
        <RecentBackups site={site} />
      </Row>
    </>
  );
}

function HTTPSCard({ site }: { site: Site }) {
  const h = httpsSummary(site);
  const has = site.ssl_state === "active" && !!site.ssl_expires;
  return (
    <Card
      follow
      title="HTTPS"
      icon={<Lock />}
      actions={<Badge tone={h.tone}>{h.text}</Badge>}
      bodyClass="flex flex-col"
    >
      <Details>
        <Detail k="Certificate">
          {!has ? "None yet" : site.ssl_source === "custom" ? "Your own" : "Let's Encrypt"}
        </Detail>
        {has && <Detail k="Valid until">{formatDate(site.ssl_expires!)}</Detail>}
        {has && <Detail k="Always use HTTPS">{site.force_https ? "On" : "Off"}</Detail>}
        {has && (
          <Detail k="Covers">
            {site.ssl_hosts.length} name{site.ssl_hosts.length === 1 ? "" : "s"}
          </Detail>
        )}
      </Details>
      {site.ssl_error && <p className="mt-3 text-sm text-red">{site.ssl_error}</p>}
      <div className="mt-auto pt-4">
        <LinkButton onClick={() => navigate(`/sites/${site.id}/settings`)}>
          {has ? "Manage HTTPS" : "Set up HTTPS"}
        </LinkButton>
      </div>
    </Card>
  );
}

function WordPressCard({ site }: { site: Site }) {
  const q = useQuery({
    queryKey: ["wordpress", site.id],
    queryFn: () => api.wordpress(site.id),
    staleTime: 30_000,
  });
  const wp = q.data;
  const open = () => navigate(`/sites/${site.id}/wordpress`);
  if (!wp) {
    return (
      <Card title="WordPress" icon={<Boxes />}>
        <p className="text-sm text-ink-muted">{q.isError ? "Could not read WordPress." : "Checking…"}</p>
      </Card>
    );
  }
  if (!wp.installed) {
    return (
      <Card title="WordPress" icon={<Boxes />} wash="brand" bodyClass="flex flex-col">
        <p className="text-sm text-ink-muted">Not installed on this website.</p>
        <div className="mt-auto pt-4">
          <LinkButton onClick={open}>Install WordPress</LinkButton>
        </div>
      </Card>
    );
  }
  const plugins = wp.plugins.filter((p) => p.update === "available").length;
  const themes = wp.themes.filter((p) => p.update === "available").length;
  const updates = (wp.core_update ? 1 : 0) + plugins + themes;
  const theme = wp.themes.find((t) => t.status === "active");
  return (
    <Card
      title="WordPress"
      icon={<Boxes />}
      wash={updates > 0 ? "warm" : "brand"}
      actions={
        updates > 0 ? (
          <Badge tone="amber">
            {updates} update{updates === 1 ? "" : "s"}
          </Badge>
        ) : (
          <Badge tone="green">Up to date</Badge>
        )
      }
      bodyClass="flex flex-col"
    >
      <Details>
        <Detail k="Version">
          {wp.version}
          {wp.core_update && <span className="text-ink-muted">, {wp.core_update} ready</span>}
        </Detail>
        <Detail k="Plugins">
          {wp.plugins.length}
          {plugins > 0 && <span className="text-ink-muted">, {plugins} need updates</span>}
        </Detail>
        {theme && (
          <Detail k="Theme">
            {theme.title || theme.name} {theme.version}
          </Detail>
        )}
        <Detail k="Maintenance mode">{wp.maintenance ? "On" : "Off"}</Detail>
      </Details>
      <div className="mt-auto pt-4">
        <LinkButton onClick={open}>{updates > 0 ? "Review updates" : "Open WordPress"}</LinkButton>
      </div>
    </Card>
  );
}

function AppCard({ site }: { site: Site }) {
  const q = useQuery({ queryKey: ["app", site.id], queryFn: () => api.app(site.id), refetchInterval: 15_000 });
  const st = q.data?.status;
  const up = st?.active === "active";
  return (
    <Card
      title="App"
      icon={<Cpu />}
      wash={st && !up ? "warm" : "brand"}
      actions={
        st && (
          <Badge tone={up ? "green" : st.active === "activating" ? "brand" : "red"} dot>
            {up ? "Running" : st.active === "activating" ? "Starting" : "Stopped"}
          </Badge>
        )
      }
      bodyClass="flex flex-col"
    >
      {st ? (
        <Details>
          <Detail k="Start command">
            <span className="font-mono text-[13px]">{site.app?.command}</span>
          </Detail>
          {up && st.since && <Detail k="Running since">{timeAgo(st.since)}</Detail>}
          {up && (
            <Detail k="Memory">
              {formatBytes(st.memory_bytes)} of {site.app?.memory_mb} MB
            </Detail>
          )}
          <Detail k="Restarts">{st.restarts}</Detail>
        </Details>
      ) : (
        <p className="text-sm text-ink-muted">Checking…</p>
      )}
      <div className="mt-auto pt-4">
        <LinkButton onClick={() => navigate(`/sites/${site.id}/app`)}>Open app</LinkButton>
      </div>
    </Card>
  );
}

function ConfigCard({ site }: { site: Site }) {
  const q = useQuery({
    queryKey: ["site-check", site.id, site.busy],
    queryFn: () => api.siteCheck(site.id),
    enabled: !site.busy,
  });
  const broken = (q.data?.problems.length ?? 0) > 0 || site.state === "error";
  return (
    <Card
      title="Configuration"
      icon={<FileCheck2 />}
      wash={broken ? "warm" : "brand"}
      actions={q.data && (broken ? <Badge tone="red">Needs repair</Badge> : <Badge tone="green">In order</Badge>)}
      bodyClass="flex flex-col"
    >
      <p className="text-sm text-ink-muted">
        {q.data
          ? broken
            ? "The server's files for this site differ from its settings."
            : "Everything matches the panel's settings."
          : "Checking…"}
      </p>
      <div className="mt-auto pt-4">
        <LinkButton onClick={() => navigate(`/sites/${site.id}/settings`)}>Open settings</LinkButton>
      </div>
    </Card>
  );
}

function RecentBackups({ site }: { site: Site }) {
  const dests = useQuery({
    queryKey: ["site-backup-destinations", site.id],
    queryFn: () => api.siteBackupDestinations(site.id),
  });
  const first = dests.data?.destinations[0];
  const snaps = useQuery({
    queryKey: ["site-backups", site.id, first?.id],
    queryFn: () => api.siteBackups(site.id, first!.id),
    enabled: !!first,
  });
  const list = (snaps.data?.snapshots ?? []).slice(0, 6);
  const open = () => navigate(`/sites/${site.id}/backups`);
  return (
    <Card follow title="Recent backups" icon={<ArchiveRestore />}>
      {dests.data && !first && <p className="text-sm text-ink-muted">No backup destination yet.</p>}
      {snaps.data && list.length === 0 && <p className="text-sm text-ink-muted">No backups of this website yet.</p>}
      {dests.isError && <p className="text-sm text-ink-muted">Backups are not available to your account.</p>}
      <ul className="-my-3 divide-y divide-line">
        {list.map((s) => (
          <li key={s.id} className="flex items-center justify-between gap-3 py-3 text-sm">
            <span className="min-w-0 truncate">{formatDateTime(s.time)}</span>
            <span className="tabular-nums text-ink-muted">{s.bytes ? formatBytes(s.bytes) : "–"}</span>
            <LinkButton onClick={open}>Restore</LinkButton>
          </li>
        ))}
      </ul>
    </Card>
  );
}

/** Today so far against the same time a week ago; nothing when there is no week-old number to compare with. */
function WeekChange({ now, then }: { now: number; then: number }) {
  if (then === 0) return null;
  const pct = Math.round(((now - then) / then) * 100);
  const text = pct === 0 ? "Same as last week" : `${pct > 0 ? "+" : ""}${pct}% vs last week`;
  return (
    <span title={`${nf.format(then)} by this time a week ago`}>
      <Badge tone={pct > 0 ? "green" : pct < 0 ? "amber" : "grey"}>{text}</Badge>
    </span>
  );
}
