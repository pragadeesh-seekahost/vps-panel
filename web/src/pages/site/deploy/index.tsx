import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ReactNode, useState } from "react";
import { GitBranch, KeyRound } from "lucide-react";
import { api, Deploy, DeployStatus, errorMessage, Site } from "../../../api";
import { Alert, Badge, Button, Card, CopyButton, Modal, Row } from "../../../components/ui";
import { timeAgo } from "../../../format";
import { useCanEdit } from "../../../session";
import { AutoRow, DeploySteps, KeyText } from "./common";
import Connect from "./Connect";
import History, { Version } from "./History";

function stateBadge(st: DeployStatus, live?: Deploy) {
  const latest = st.deploys[0];
  if (latest?.state === "running")
    return (
      <Badge tone="brand" dot>
        Deploying
      </Badge>
    );
  if (latest && latest.state !== "succeeded")
    return (
      <Badge tone="red" dot>
        Last deploy failed
      </Badge>
    );
  if (st.check_error)
    return (
      <Badge tone="amber" dot>
        Can't check for new code
      </Badge>
    );
  if (st.auto && live)
    return (
      <Badge tone="green" dot>
        Up to date
      </Badge>
    );
  return null;
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="min-w-0">
      <dt className="text-sm text-ink-muted">{label}</dt>
      <dd className="mt-1 truncate text-sm font-medium">{children}</dd>
    </div>
  );
}

/** What is connected and live, with deploy now and automatic deploys. */
function StatusCard({
  site,
  st,
  live,
  onJob,
  onChange,
}: {
  site: Site;
  st: DeployStatus;
  live?: Deploy;
  onJob: (id: string) => void;
  onChange: () => void;
}) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const [disconnecting, setDisconnecting] = useState(false);
  const refresh = () => void qc.invalidateQueries({ queryKey: ["deploy", site.id] });
  const auto = useMutation({
    mutationFn: (on: boolean) => api.deployConnect(site.id, { repo: st.repo ?? "", branch: st.branch ?? "", auto: on }),
    onSuccess: refresh,
  });
  const now = useMutation({ mutationFn: () => api.deployNow(site.id), onSuccess: (r) => onJob(r.job.id) });
  const err = auto.error ?? now.error;
  return (
    <Card className="xl:col-span-8" title="Deploy" icon={<GitBranch />} actions={stateBadge(st, live)}>
      <dl className="grid grid-cols-1 gap-6 sm:grid-cols-3">
        <Fact label="Repository">
          <span title={st.repo}>{st.name}</span>
        </Fact>
        <Fact label="Branch">{st.branch}</Fact>
        <Fact label="Live version">{live ? <Version d={live} /> : "Not deployed yet"}</Fact>
      </dl>
      {st.check_error && (
        <div className="mt-5">
          <Alert tone="warning">
            Checking for new code failed{st.checked_at ? ` ${timeAgo(st.checked_at)}` : ""}: {st.check_error}
          </Alert>
        </div>
      )}
      <div className="mt-6 border-t border-line pt-5">
        <AutoRow
          branch={st.branch ?? ""}
          checked={auto.isPending ? auto.variables : st.auto}
          onChange={(v) => auto.mutate(v)}
          disabled={!canEdit || auto.isPending}
        />
      </div>
      {err && (
        <div className="mt-5">
          <Alert>{errorMessage(err)}</Alert>
        </div>
      )}
      {canEdit && (
        <div className="mt-6 flex flex-wrap gap-3">
          <Button disabled={site.busy || now.isPending} onClick={() => now.mutate()}>
            Deploy now
          </Button>
          <Button variant="secondary" onClick={onChange}>
            Change repository
          </Button>
          <Button variant="danger" onClick={() => setDisconnecting(true)}>
            Disconnect
          </Button>
        </div>
      )}
      {disconnecting && <Disconnect site={site} onClose={() => setDisconnecting(false)} />}
    </Card>
  );
}

function Disconnect({ site, onClose }: { site: Site; onClose: () => void }) {
  const qc = useQueryClient();
  const del = useMutation({
    mutationFn: () => api.deployDisconnect(site.id),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["deploy", site.id] });
      onClose();
    },
  });
  return (
    <Modal
      title="Disconnect the repository?"
      description="The website keeps its code and the list of deploys. Its deploy key is deleted, so remove it from the Git host too."
      onClose={onClose}
    >
      {del.isError && <Alert>{errorMessage(del.error)}</Alert>}
      <div className="mt-4 flex justify-end gap-2">
        <Button variant="secondary" onClick={onClose}>
          Cancel
        </Button>
        <Button variant="danger" disabled={del.isPending || site.busy} onClick={() => del.mutate()}>
          Disconnect
        </Button>
      </div>
    </Modal>
  );
}

function KeyCard({ st }: { st: DeployStatus }) {
  return (
    <Card className="xl:col-span-4" title="Deploy key" icon={<KeyRound />}>
      <p className="text-sm text-ink-muted">
        Git signs in to the repository with this key. On GitHub it is under the repository's Settings, then Deploy keys.
        Read access is enough.
      </p>
      <KeyText text={st.public_key} />
      <div className="mt-4">
        <CopyButton text={st.public_key} />
      </div>
    </Card>
  );
}

/** The Deploy tab: connect a Git repository, then deploy it by hand or on every push. */
export default function DeployTab({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const canEdit = useCanEdit();
  const [changing, setChanging] = useState(false);
  const q = useQuery({
    queryKey: ["deploy", site.id],
    queryFn: () => api.deploy(site.id),
    refetchInterval: (query) => (query.state.data?.deploys[0]?.state === "running" ? 3000 : false),
  });
  const st = q.data;
  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!st) return <p className="text-sm text-ink-muted">Loading…</p>;
  if (!st.connected && !canEdit) return <Alert tone="info">No Git repository is connected to this website.</Alert>;
  if (!st.connected || changing)
    return <Connect site={site} status={st} onJob={onJob} onCancel={changing ? () => setChanging(false) : undefined} />;
  const live = st.deploys.find((d) => d.state === "succeeded");
  return (
    <>
      <Row className="xl:grid-cols-12">
        <StatusCard site={site} st={st} live={live} onJob={onJob} onChange={() => setChanging(true)} />
        {st.ssh ? <KeyCard st={st} /> : <DeploySteps className="xl:col-span-4" site={site} folder={st.folder} />}
      </Row>
      <Row>
        <History deploys={st.deploys} live={live} />
      </Row>
    </>
  );
}
