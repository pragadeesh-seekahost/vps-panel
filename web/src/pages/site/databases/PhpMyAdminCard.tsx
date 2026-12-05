import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ExternalLink } from "lucide-react";
import { api, errorMessage, Job, Site } from "../../../api";
import JobProgress from "../../../components/JobProgress";
import { Alert, Button, Card } from "../../../components/ui";
import { useIsAdmin } from "../../../session";

/**
 * usePhpMyAdmin opens phpMyAdmin in a new tab, signed in with a temporary
 * login for this site. The tab is opened at once (browsers block tabs opened
 * after a network request) and sent to phpMyAdmin when the login is ready.
 */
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

/** PhpMyAdminCard offers phpMyAdmin, or setting it up when it is missing. */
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
  if (q.isError) {
    body = <Alert>{errorMessage(q.error)}</Alert>;
  } else if (!st) {
    body = <p className="text-sm text-ink-muted">Loading…</p>;
  } else if (job) {
    body = <JobProgress jobId={job} onFinished={finished} compact />;
  } else if (st.ready) {
    body = (
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-xl text-sm text-ink">Browse tables, run SQL and edit rows in your browser.</p>
        <Button disabled={pma.opening} onClick={() => void pma.open()}>
          <ExternalLink size={16} aria-hidden /> {pma.opening ? "Opening…" : "Open phpMyAdmin"}
        </Button>
      </div>
    );
  } else if (st.busy) {
    body = <p className="text-sm text-ink-muted">phpMyAdmin is being set up. This takes about a minute.</p>;
  } else if (isAdmin) {
    body = (
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-xl text-sm text-ink-muted">
          {st.installed
            ? `phpMyAdmin needs a repair: ${st.problem}.`
            : `phpMyAdmin ${st.latest} is not set up yet. The panel downloads the official release, checks its fingerprint and runs it in its own locked-down PHP pool. Your websites are not touched.`}
        </p>
        <Button
          variant="secondary"
          disabled={install.isPending}
          onClick={() => {
            setSetupError(undefined);
            install.mutate();
          }}
        >
          {st.installed ? "Repair phpMyAdmin" : "Set up phpMyAdmin"}
        </Button>
      </div>
    );
  } else {
    body = (
      <p className="text-sm text-ink-muted">
        phpMyAdmin is not set up on this server yet. Ask the server's owner or an admin to set it up.
      </p>
    );
  }

  return (
    <Card
      title="phpMyAdmin"
      info="A full database manager, one click away. You are signed in automatically with a temporary login that can reach only this site's databases; it is removed when you sign out."
    >
      <div className="space-y-3">
        {setupError && <Alert>{setupError}</Alert>}
        {pma.error && <Alert>{pma.error}</Alert>}
        {body}
      </div>
    </Card>
  );
}
