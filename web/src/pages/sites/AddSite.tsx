import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useState } from "react";
import { Globe, Route } from "lucide-react";
import { api, errorMessage, SiteKind, StackStatus, WWWMode } from "../../api";
import {
  Alert,
  Button,
  Card,
  Choice,
  Field,
  OptionBoxes,
  PageHeader,
  Row,
  Select,
  TableScroll,
  Td,
  Th,
} from "../../components/ui";
import { navigate } from "../../router";
import { parseAliases, wwwOptions } from "../site/common";

/** The address the browser reached the panel on, when it is an IP address: the one a domain points to. */
function serverAddress(): string | undefined {
  const h = window.location.hostname;
  return /^\d{1,3}(\.\d{1,3}){3}$/.test(h) ? h : undefined;
}

export default function AddSitePage() {
  const stackQ = useQuery({ queryKey: ["stack"], queryFn: api.stack });
  return (
    <>
      <PageHeader title="Add a website" back={{ label: "Websites", path: "/sites" }} />
      {stackQ.isError && <Alert>{errorMessage(stackQ.error)}</Alert>}
      {stackQ.data && (
        <AddSite
          stack={stackQ.data.stack}
          nodeVersions={stackQ.data.node_versions}
          defaultNode={stackQ.data.default_node}
          pythonVersions={stackQ.data.python_versions}
          defaultPython={stackQ.data.default_python}
        />
      )}
    </>
  );
}

function AddSite({
  stack,
  nodeVersions,
  defaultNode,
  pythonVersions,
  defaultPython,
}: {
  stack: StackStatus;
  nodeVersions: string[];
  defaultNode: string;
  pythonVersions: string[];
  defaultPython: string;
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
      void qc.invalidateQueries({ queryKey: ["sites"] });
      navigate(`/sites/${r.site!.id}`);
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  const ip = serverAddress();
  const name = domain.trim().replace(/^www\./, "");

  return (
    <>
      <Row>
        <Card title="New website" icon={<Globe />}>
          <form onSubmit={submit}>
            <div className="grid grid-cols-1 gap-4 md:grid-cols-2">
              <Field
                label="Domain"
                placeholder="example.com"
                value={domain}
                onChange={(e) => setDomain(e.target.value)}
                required
                autoFocus
              />
              <Select
                label="www address"
                value={www}
                onChange={(v) => setWWW(v as WWWMode)}
                options={wwwOptions(domain)}
              />
            </div>

            <div className="mb-1.5 mt-5 text-sm text-ink-muted">Site type</div>
            <OptionBoxes
              label="Site type"
              value={kind}
              onChange={setKind}
              className="grid-cols-1 sm:grid-cols-2 xl:grid-cols-4"
              options={[
                {
                  value: "php",
                  label: "PHP",
                  about: "WordPress, Laravel and other PHP sites.",
                  disabled: installed.length === 0,
                },
                { value: "static", label: "Static HTML", about: "Plain files, served as they are." },
                { value: "node", label: "Node.js app", about: "Your app runs on its own port." },
                { value: "python", label: "Python app", about: "Django, FastAPI or Flask." },
              ]}
            />

            <div className="mt-5 grid grid-cols-1 gap-4 md:grid-cols-2">
              {kind === "php" && (
                <Choice
                  showLabel
                  label="PHP version"
                  value={php}
                  onChange={setPHP}
                  options={installed.map((p) => ({ value: p.version, label: p.version }))}
                />
              )}
              {kind === "node" && (
                <Choice
                  showLabel
                  label="Node.js version"
                  value={node}
                  onChange={setNode}
                  options={nodeVersions.map((v) => ({ value: v, label: `${v} LTS` }))}
                />
              )}
              {kind === "python" && (
                <Choice
                  showLabel
                  label="Python version"
                  value={python}
                  onChange={setPython}
                  options={pythonVersions.map((v) => ({ value: v, label: v }))}
                />
              )}
              <Field
                label="Extra domains (optional)"
                placeholder="shop.example.net"
                value={aliases}
                onChange={(e) => setAliases(e.target.value)}
                hint="Other names that show this same site, separated by spaces or commas."
              />
            </div>
            {(kind === "node" || kind === "python") && (
              <p className="mt-4 max-w-2xl text-sm text-ink-muted">
                The site starts with a small starter app in its <code className="font-mono text-xs">app</code> folder.
                Upload your own code there, then set the start command on the site's App tab.
              </p>
            )}

            {create.isError && (
              <div className="mt-5">
                <Alert>{errorMessage(create.error)}</Alert>
              </div>
            )}
            <div className="mt-6 flex flex-wrap items-center gap-3">
              <Button type="submit" disabled={create.isPending || !domain || (kind === "php" && !php)}>
                {create.isPending ? "Creating…" : "Create site"}
              </Button>
              <Button variant="secondary" onClick={() => navigate("/sites")}>
                Cancel
              </Button>
              <span className="ml-1 text-sm text-ink-muted">
                Each site gets its own system user, folder and PHP process or app, so sites can't read each other's
                files.
              </span>
            </div>
          </form>
        </Card>
      </Row>

      <Row>
        <Card wash="brand" title="Point the domain here" icon={<Route />}>
          <TableScroll label="DNS records">
            <table className="w-full">
              <thead>
                <tr className="border-b border-line">
                  <Th>Type</Th>
                  <Th>Name</Th>
                  <Th right>Value</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {["@", "www", ...parseAliases(aliases)].map((n) => (
                  <tr key={n}>
                    <Td className="py-3.5">A</Td>
                    <Td className="py-3.5 font-mono text-[13px] [overflow-wrap:anywhere]">
                      {n === "@" ? name || "@" : n === "www" ? (name ? `www.${name}` : "www") : n}
                    </Td>
                    <Td right className="whitespace-nowrap py-3.5 font-mono text-[13px]">
                      {ip ?? <span className="font-sans text-sm text-ink-muted">This server's IP address</span>}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableScroll>
        </Card>
      </Row>
    </>
  );
}
