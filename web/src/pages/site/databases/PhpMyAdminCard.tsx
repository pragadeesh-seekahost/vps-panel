import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { Table2 } from "lucide-react";
import { api, errorMessage, Job, Site } from "../../../api";
import JobProgress from "../../../components/JobProgress";
import { Alert, Badge, Button, Card } from "../../../components/ui";
import { useIsAdmin } from "../../../session";

// The tab opens at once: browsers block tabs opened after a network request.
export function usePhpMyAdmin(site: Site) {
  const [error, setError] = useState<string>();
  const [opening, setOpening] = useState(false);
  const open = async (db?: string) => {
    setError(undefined);
    setOpening(true);
    const tab = window.open("", "_blank");
    try {
      const r = await api.openPhpMyAdmin(site.id, db);
      if (tab) {
        tab.opener = null;
        tab.location.href = r.url;
      } else {
        window.location.href = r.url;
      }
    } catch (e) {
      tab?.close();
      setError(errorMessage(e));
    } finally {
      setOpening(false);
    }
  };
  return { open, error, opening };
}

export function PhpMyAdminCard({ pma }: { pma: ReturnType<typeof usePhpMyAdmin> }) {
  const qc = useQueryClient();
  const isAdmin = useIsAdmin();
  const q = useQuery({ queryKey: ["phpmyadmin"], queryFn: api.phpMyAdmin });
  const [job, setJob] = useState<string>();
  const [setupError, setSetupError] = useState<string>();
  const install = useMutation({
    mutationFn: api.phpMyAdminInstall,
    onSuccess: (r) => setJob(r.job.id),
    onError: (e) => setSetupError(errorMessage(e)),
  });
  const finished = (j: Job) => {
    void qc.invalidateQueries({ queryKey: ["phpmyadmin"] });
    if (j.state === "succeeded") setJob(undefined);
  };
  const st = q.data;

  let body;
  let action = null;
  if (q.isError) {
    body = <Alert>{errorMessage(q.error)}</Alert>;
  } else if (!st) {
    body = <p className="text-sm text-ink-muted">Loading…</p>;
  } else if (job) {
    body = <JobProgress jobId={job} onFinished={finished} compact />;
  } else if (st.ready) {
    body = (
      <p className="text-sm text-ink-muted">
        Browse tables, run SQL and edit rows in your browser, signed in with a temporary login for this site&apos;s
        databases only.
      </p>
    );
    action = (
      <Button disabled={pma.opening} onClick={() => void pma.open()}>
        {pma.opening ? "Opening…" : "Open phpMyAdmin"}
      </Button>
    );
  } else if (st.blocked && !st.installed) {
    body = <p className="text-sm text-ink-muted">{st.blocked}.</p>;
  } else if (st.busy) {
    body = <p className="text-sm text-ink-muted">phpMyAdmin is being set up. This takes about a minute.</p>;
  } else if (isAdmin) {
    body = (
      <p className="text-sm text-ink-muted">
        {st.installed
          ? `phpMyAdmin needs a repair: ${st.problem}.`
          : `phpMyAdmin ${st.latest} is not set up yet. The panel downloads the official release, checks its fingerprint and runs it in its own locked-down PHP pool.`}
      </p>
    );
    action = (
      <Button
        disabled={install.isPending}
        onClick={() => {
          setSetupError(undefined);
          install.mutate();
        }}
      >
        {st.installed ? "Repair phpMyAdmin" : "Set up phpMyAdmin"}
      </Button>
    );
  } else {
    body = (
      <p className="text-sm text-ink-muted">
        phpMyAdmin is not set up on this server yet. Ask the server&apos;s owner or an admin to set it up.
      </p>
    );
  }

  return (
    <Card
      className="xl:col-span-4"
      follow
      wash="brand"
      bodyClass="flex flex-col"
      title="phpMyAdmin"
      icon={<Table2 />}
      actions={st?.ready && <Badge tone="green">Ready</Badge>}
    >
      {(setupError || pma.error) && (
        <div className="mb-4 space-y-3">
          {setupError && <Alert>{setupError}</Alert>}
          {pma.error && <Alert>{pma.error}</Alert>}
        </div>
      )}
      {body}
      {action && <div className="mt-auto pt-5">{action}</div>}
    </Card>
  );
}
