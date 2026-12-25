import { useMutation, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { GitBranch } from "lucide-react";
import { api, DeployStatus, errorMessage, Site } from "../../../api";
import { Alert, Button, Card, Field, Row } from "../../../components/ui";
import { AutoRow, DeployKeyBox, DeploySteps } from "./common";

/** Connects a repository, or changes the connected one, and deploys it. */
export default function Connect({
  site,
  status,
  onJob,
  onCancel,
}: {
  site: Site;
  status: DeployStatus;
  onJob: (id: string) => void;
  onCancel?: () => void;
}) {
  const qc = useQueryClient();
  const [repo, setRepo] = useState(status.repo ?? "");
  const [branch, setBranch] = useState(status.branch ?? "main");
  const [auto, setAuto] = useState(status.connected ? status.auto : true);
  const connect = useMutation({
    mutationFn: () => api.deployConnect(site.id, { repo: repo.trim(), branch: branch.trim(), auto }),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["deploy", site.id] });
      if (r) onJob(r.job.id);
      onCancel?.();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    connect.mutate();
  };

  return (
    <Row className="xl:grid-cols-12">
      <Card
        className="xl:col-span-7"
        title={status.connected ? "Change the repository" : "Connect a Git repository"}
        icon={<GitBranch />}
      >
        <form onSubmit={submit} className="space-y-5">
          <div className="grid grid-cols-1 gap-4 md:grid-cols-[1fr_180px]">
            <Field
              label="Repository"
              value={repo}
              onChange={(e) => setRepo(e.target.value)}
              placeholder="git@github.com:you/shop.git"
              hint="Its https or SSH address."
              autoComplete="off"
              spellCheck={false}
              required
            />
            <Field
              label="Branch"
              value={branch}
              onChange={(e) => setBranch(e.target.value)}
              autoComplete="off"
              spellCheck={false}
              required
            />
          </div>
          <DeployKeyBox status={status} />
          <AutoRow branch={branch.trim()} checked={auto} onChange={setAuto} />
          {connect.isError && <Alert>{errorMessage(connect.error)}</Alert>}
          <div className="flex flex-wrap gap-3">
            <Button type="submit" disabled={connect.isPending || site.busy}>
              {connect.isPending ? "Checking the repository…" : "Connect and deploy"}
            </Button>
            {onCancel && (
              <Button type="button" variant="secondary" onClick={onCancel}>
                Cancel
              </Button>
            )}
          </div>
        </form>
      </Card>
      <DeploySteps className="xl:col-span-5" site={site} folder={status.folder} />
    </Row>
  );
}
