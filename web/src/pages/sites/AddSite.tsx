import { useMutation, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { api, errorMessage, SiteKind, StackStatus, WWWMode } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Button, Card, Field, Segmented, Select, TextArea } from "../../components/ui";
import { navigate } from "../../router";
import { parseAliases, wwwOptions } from "../site/common";

export function AddSite({
  stack,
  nodeVersions,
  defaultNode,
  pythonVersions,
  defaultPython,
  onClose,
}: {
  stack: StackStatus;
  nodeVersions: string[];
  defaultNode: string;
  pythonVersions: string[];
  defaultPython: string;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const installed = stack.php.filter((p) => p.installed);
  const [domain, setDomain] = useState("");
  const [kind, setKind] = useState<SiteKind>(installed.length ? "php" : "static");
  const [node, setNode] = useState(defaultNode);
  const [python, setPython] = useState(defaultPython);
  const [php, setPHP] = useState(
    installed.find((p) => p.native)?.version ?? installed[installed.length - 1]?.version ?? "",
  );
  const [www, setWWW] = useState<WWWMode>("apex");
  const [aliases, setAliases] = useState("");
  const [started, setStarted] = useState<{ job: string; site: number }>();
  const create = useMutation({
    mutationFn: () =>
      api.createSite({
        domain,
        kind,
        php: kind === "php" ? php : "",
        node: kind === "node" ? node : undefined,
        python: kind === "python" ? python : undefined,
        www,
        aliases: parseAliases(aliases),
      }),
    onSuccess: (r) => {
      setStarted({ job: r.job.id, site: r.site!.id });
      void qc.invalidateQueries({ queryKey: ["sites"] });
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };

  if (started) {
    return (
      <Card title={`Creating ${domain}`}>
        <JobProgress
          jobId={started.job}
          onFinished={(j) => {
            void qc.invalidateQueries({ queryKey: ["sites"] });
            if (j.state === "succeeded") navigate(`/sites/${started.site}`);
          }}
        />
        <div className="mt-4">
          <Button variant="secondary" onClick={() => navigate(`/sites/${started.site}`)}>
            Open site
          </Button>
        </div>
      </Card>
    );
  }

  return (
    <Card
      title="Add a site"
      info="Each site gets its own system user, folder and PHP process or app, so sites can't read each other's files."
    >
      <form onSubmit={submit} className="space-y-5">
        <div className="grid gap-5 md:grid-cols-2">
          <Field
            label="Domain"
            placeholder="example.com"
            value={domain}
            onChange={(e) => setDomain(e.target.value)}
            required
            autoFocus
            hint="Point the domain's A record to this server's IP address."
          />
          <Select label="www address" value={www} onChange={(v) => setWWW(v as WWWMode)} options={wwwOptions(domain)} />
        </div>
        <div className="space-y-2">
          <div className="text-sm font-medium">Site type</div>
          <Segmented
            label="Site type"
            value={kind}
            onChange={setKind}
            options={[
              { value: "php", label: "PHP (WordPress, Laravel…)" },
              { value: "static", label: "Static HTML" },
              { value: "node", label: "Node.js app" },
              { value: "python", label: "Python app" },
            ]}
          />
        </div>
        {kind === "node" && (
          <div className="max-w-xs">
            <Select
              label="Node.js version"
              value={node}
              onChange={setNode}
              options={nodeVersions.map((v) => ({ value: v, label: `Node.js ${v} LTS` }))}
              hint="Downloaded from nodejs.org and checked the first time it is used."
            />
          </div>
        )}
        {kind === "python" && (
          <div className="max-w-xs">
            <Select
              label="Python version"
              value={python}
              onChange={setPython}
              options={pythonVersions.map((v) => ({ value: v, label: `Python ${v}` }))}
              hint="An official Python build, downloaded and checked the first time it is used."
            />
          </div>
        )}
        {(kind === "node" || kind === "python") && (
          <p className="max-w-2xl text-sm text-ink-muted">
            The site starts with a small starter app in its <code className="font-mono text-xs">app</code> folder.
            Upload your own code there, then set the start command and install its dependencies on the site's App tab.
          </p>
        )}
        {kind === "php" && (
          <div className="max-w-xs">
            <Select
              label="PHP version"
              value={php}
              onChange={setPHP}
              options={installed.map((p) => ({ value: p.version, label: `PHP ${p.version}` }))}
              hint={installed.length === 0 ? "Install a PHP version first." : undefined}
            />
          </div>
        )}
        <TextArea
          label="Extra domains (optional)"
          value={aliases}
          onChange={setAliases}
          placeholder="shop.example.net"
          hint="Other names that show this same site, one per line."
          rows={2}
        />
        {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
        <div className="flex gap-2">
          <Button type="submit" disabled={create.isPending || !domain || (kind === "php" && !php)}>
            Create site
          </Button>
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
        </div>
      </form>
    </Card>
  );
}
