import { Copy, GitBranch, History, KeyRound } from "lucide-react";
import { Badge, Button, Card, Input, Row, Td, Th, Toggle } from "../../ui";
import { SiteTop } from "./common";

const key = "ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIM4s9yQe0Wk2bF7tXo1rP8nLzV3cJdHq6uYaG5mBvT2e deploy@shop.example";

const steps = [
  ["Get the code", "The latest version of the branch, from GitHub or any Git host."],
  ["Install and build", "npm install, then npm run build if package.json has a build script."],
  ["Restart the app", "Only after every step worked. A failed deploy leaves the app running and not restarted."],
];

/** A deploy key box: the key to paste into the Git host, with a copy button. */
function DeployKey() {
  return (
    <div className="mt-5 rounded-xl border-card border-edge bg-surface-muted p-4">
      <div className="flex items-center justify-between gap-3">
        <span className="flex items-center gap-2 text-sm font-medium">
          <KeyRound size={16} className="text-ink-muted" /> Deploy key
        </span>
        <Button size="sm" variant="secondary" icon={<Copy size={14} />}>
          Copy
        </Button>
      </div>
      <p className="mt-1.5 text-sm text-ink-muted">
        For a private repository: on GitHub open the repository's Settings, then Deploy keys, and add this key. Read
        access is enough.
      </p>
      <code className="mt-3 block break-all rounded-lg bg-surface px-3 py-2 font-mono text-[12px] text-ink-muted">
        {key}
      </code>
    </div>
  );
}

/** The Deploy tab before a repository is connected. */
export default function DeployConnect() {
  return (
    <>
      <SiteTop site="shop" current="Deploy" />
      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-7" title="Connect a Git repository" icon={<GitBranch />}>
          <div className="grid grid-cols-1 gap-4 md:grid-cols-[1fr_180px]">
            <Input label="Repository" value="git@github.com:priya/shop.git" />
            <Input label="Branch" value="main" />
          </div>
          <DeployKey />
          <div className="mt-5 flex items-center justify-between gap-4">
            <div>
              <div className="text-sm font-medium">Deploy automatically</div>
              <div className="mt-0.5 text-sm text-ink-muted">
                When new code is pushed to main. Checked every 2 minutes.
              </div>
            </div>
            <Toggle on label="Deploy automatically" />
          </div>
          <div className="mt-6">
            <Button>Connect and deploy</Button>
          </div>
        </Card>
        <Card className="xl:col-span-5" follow wash="brand" title="What a deploy does">
          <ol className="space-y-4">
            {steps.map(([k, v], i) => (
              <li key={k} className="flex gap-3">
                <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-brand text-xs font-medium text-white">
                  {i + 1}
                </span>
                <div>
                  <div className="text-sm font-medium">{k}</div>
                  <div className="mt-0.5 text-sm text-ink-muted">{v}</div>
                </div>
              </li>
            ))}
          </ol>
          <p className="mt-5 text-sm text-ink-muted">
            Files that aren't in the repository, like uploads, stay as they are. One click rolls back to any earlier
            version.
          </p>
        </Card>
      </Row>
    </>
  );
}

type Status = "Live" | "Succeeded" | "Failed";
const tone = { Live: "green", Succeeded: "grey", Failed: "red" } as const;

const history: {
  commit: string;
  message: string;
  by: string;
  when: string;
  took: string;
  status: Status;
  note?: string;
}[] = [
  {
    commit: "a3f9c21",
    message: "Fix the checkout total",
    by: "Automatic",
    when: "Today 12:14",
    took: "48 s",
    status: "Live",
  },
  {
    commit: "51c7e02",
    message: "Update packages",
    by: "Automatic",
    when: "Today 11:05",
    took: "39 s",
    status: "Failed",
    note: "npm run build failed. The app was not restarted.",
  },
  {
    commit: "9be0d14",
    message: "Add gift cards",
    by: "Priya",
    when: "Yesterday 16:20",
    took: "1 min 12 s",
    status: "Succeeded",
  },
  {
    commit: "e01b7aa",
    message: "New product pages",
    by: "Automatic",
    when: "22 Dec 10:41",
    took: "55 s",
    status: "Succeeded",
  },
];

/** The Deploy tab once connected: what is live, deploy now, automatic deploys, and every deploy so far. */
export function Deploy() {
  return (
    <>
      <SiteTop site="shop" current="Deploy" />
      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-8"
          title="Deploy"
          icon={<GitBranch />}
          actions={
            <Badge tone="green" dot>
              Up to date
            </Badge>
          }
        >
          <dl className="grid grid-cols-1 gap-6 sm:grid-cols-3">
            <div>
              <dt className="text-sm text-ink-muted">Repository</dt>
              <dd className="mt-1 truncate text-sm font-medium">priya/shop</dd>
            </div>
            <div>
              <dt className="text-sm text-ink-muted">Branch</dt>
              <dd className="mt-1 text-sm font-medium">main</dd>
            </div>
            <div>
              <dt className="text-sm text-ink-muted">Live version</dt>
              <dd className="mt-1 text-sm font-medium">
                <span className="font-mono">a3f9c21</span> Fix the checkout total
              </dd>
            </div>
          </dl>
          <div className="mt-6 flex items-center justify-between gap-4 border-t border-line pt-5">
            <div>
              <div className="text-sm font-medium">Deploy automatically</div>
              <div className="mt-0.5 text-sm text-ink-muted">
                When new code is pushed to main. Checked every 2 minutes.
              </div>
            </div>
            <Toggle on label="Deploy automatically" />
          </div>
          <div className="mt-6 flex flex-wrap gap-3">
            <Button>Deploy now</Button>
            <Button variant="secondary">Change repository</Button>
          </div>
        </Card>
        <Card className="xl:col-span-4" follow title="After each deploy">
          <Input label="Command (optional)" value="npm run migrate" />
          <p className="mt-1.5 text-sm text-ink-muted">
            Runs as the website's user after the build and before the restart. A failure stops the deploy.
          </p>
          <div className="mt-4">
            <Button size="sm" variant="secondary">
              Save
            </Button>
          </div>
        </Card>
      </Row>
      <Row>
        <Card title="Deploys" icon={<History />}>
          <div className="-mx-3.5 overflow-x-auto">
            <table className="w-full">
              <thead>
                <tr>
                  <Th>Version</Th>
                  <Th>Started by</Th>
                  <Th>When</Th>
                  <Th>Took</Th>
                  <Th>Status</Th>
                  <Th />
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {history.map((d) => (
                  <tr key={d.commit + d.when} className="align-top">
                    <Td>
                      <span className="font-mono text-ink-muted">{d.commit}</span>{" "}
                      <span className="font-medium">{d.message}</span>
                    </Td>
                    <Td className="text-ink-muted">{d.by}</Td>
                    <Td className="tabular-nums text-ink-muted">{d.when}</Td>
                    <Td className="tabular-nums text-ink-muted">{d.took}</Td>
                    <Td>
                      <Badge tone={tone[d.status]}>{d.status}</Badge>
                      {d.note && <div className="mt-1.5 whitespace-normal text-xs text-ink-muted">{d.note}</div>}
                    </Td>
                    <Td right>
                      {d.status === "Failed" && (
                        <button className="text-xs font-medium text-brand hover:underline">View log</button>
                      )}
                      {d.status === "Succeeded" && (
                        <button className="text-xs font-medium text-brand hover:underline">Roll back to this</button>
                      )}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      </Row>
    </>
  );
}
