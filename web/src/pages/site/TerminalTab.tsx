import { useQuery } from "@tanstack/react-query";
import { lazy, Suspense, useState } from "react";
import { SquareTerminal, UserRound } from "lucide-react";
import { api, Site } from "../../api";
import { Card, Detail, Details, Row } from "../../components/ui";
import { useCanEdit, useIsAdmin, useMe } from "../../session";

const TerminalView = lazy(() => import("../../components/TerminalView"));

export default function TerminalTab({ site }: { site: Site }) {
  const canEdit = useCanEdit();
  const isAdmin = useIsAdmin();
  const me = useMe();
  // Only the owner and admins may read server details; site managers see the user alone.
  const info = useQuery({ queryKey: ["system-info"], queryFn: api.systemInfo, enabled: canEdit && isAdmin });
  const sessions = useQuery({ queryKey: ["sessions"], queryFn: api.sessions, enabled: canEdit });
  const [opened] = useState(() => new Date());
  const myIP = sessions.data?.sessions.find((s) => s.id === sessions.data.current)?.ip;
  const who = info.data ? `${site.system_user}@${info.data.hostname}` : site.system_user;

  if (!canEdit) {
    return (
      <Row>
        <Card title="Terminal" icon={<SquareTerminal />}>
          <p className="text-sm text-ink-muted">
            Your account can view this site but not change it, so it cannot open a terminal.
          </p>
        </Card>
      </Row>
    );
  }
  return (
    <Row className="xl:grid-cols-12">
      <Card className="xl:col-span-9" title={who} icon={<SquareTerminal />}>
        <Suspense fallback={<p className="text-sm text-ink-muted">Loading the terminal…</p>}>
          <TerminalView path={`/api/v1/sites/${site.id}/terminal`} label={site.system_user} />
        </Suspense>
        <p className="mt-3 text-xs text-ink-faint">
          Type <code className="font-mono">exit</code> to close it. It closes by itself after 30 minutes without typing.
        </p>
      </Card>
      <div className="flex flex-col gap-6 xl:col-span-3">
        <Card wash="brand" title="Only this website" icon={<UserRound />}>
          <p className="text-sm text-ink-muted">
            Runs as {site.system_user}, the website&apos;s own user, starting in its home folder. Your files are in
            public. It cannot see other websites.
          </p>
        </Card>
        <Card className="xl:flex-1" title="This session">
          <Details>
            <Detail k="Opened">{opened.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}</Detail>
            {myIP && <Detail k="From">{myIP}</Detail>}
            <Detail k="By">{me.user.email}</Detail>
          </Details>
          <p className="mt-3 text-xs text-ink-faint">Opening a terminal is written to the activity log.</p>
        </Card>
      </div>
    </Row>
  );
}
