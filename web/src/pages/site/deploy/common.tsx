import { Copy, KeyRound } from "lucide-react";
import { ReactNode } from "react";
import { DeployStatus, Site } from "../../../api";
import { Button, Card, copyText, Steps, Toggle } from "../../../components/ui";

const deploySteps: Record<Site["kind"], [string, string][]> = {
  node: [
    ["Install and build", "npm install, then npm run build when package.json has one."],
    ["Restart the app", "The new version goes live."],
  ],
  python: [
    ["Install packages", "pip install, when the code has a requirements.txt."],
    ["Restart the app", "The new version goes live."],
  ],
  php: [["Install packages", "composer install, when the code has a composer.json."]],
  static: [],
};

/** What a deploy does on this website, step by step. */
export function DeploySteps({ site, folder, className = "" }: { site: Site; folder: string; className?: string }) {
  const steps: [string, string][] = [
    ["Get the code", `The branch's latest code goes into the ${folder} folder.`],
    ...deploySteps[site.kind],
  ];
  return (
    <Card className={className} wash="brand" title="What a deploy does">
      <Steps
        items={steps.map(([k, v]) => (
          <>
            <div className="font-medium">{k}</div>
            <div className="mt-0.5 text-ink-muted">{v}</div>
          </>
        ))}
      />
      <p className="mt-5 text-sm text-ink-muted">Files that aren't in the repository, like uploads, are not touched.</p>
    </Card>
  );
}

/** The website's deploy key, for the Git host. */
export function KeyText({ text, inset = false }: { text: string; inset?: boolean }) {
  return (
    <code
      className={`mt-3 block break-all rounded-lg px-3 py-2 font-mono text-[12px] text-ink-muted ${inset ? "bg-surface" : "bg-surface-muted"}`}
    >
      {text}
    </code>
  );
}

export function CopyKey({ text }: { text: string }) {
  return (
    <Button size="sm" variant="secondary" onClick={() => void copyText(text)}>
      <Copy size={14} aria-hidden /> Copy
    </Button>
  );
}

/** The deploy key box inside the connect form. */
export function DeployKeyBox({ status }: { status: DeployStatus }) {
  return (
    <div className="rounded-xl border-card border-edge bg-surface-muted p-4">
      <div className="flex items-center justify-between gap-3">
        <span className="flex items-center gap-2 text-sm font-medium">
          <KeyRound size={16} className="text-ink-muted" aria-hidden /> Deploy key
        </span>
        <CopyKey text={status.public_key} />
      </div>
      <p className="mt-1.5 text-sm text-ink-muted">
        For a private repository, use its SSH address and add this key to it: on GitHub, the repository's Settings, then
        Deploy keys. Read access is enough.
      </p>
      <KeyText text={status.public_key} inset />
    </div>
  );
}

/** The automatic deploys switch, with what it does. */
export function AutoRow({
  branch,
  checked,
  onChange,
  disabled,
  children,
}: {
  branch: string;
  checked: boolean;
  onChange: (v: boolean) => void;
  disabled?: boolean;
  children?: ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-4">
      <div>
        <div className="text-sm font-medium">Deploy automatically</div>
        <div className="mt-0.5 text-sm text-ink-muted">
          When new code is pushed to {branch || "the branch"}. Checked every 2 minutes.
        </div>
        {children}
      </div>
      <Toggle label="Deploy automatically" checked={checked} onChange={onChange} disabled={disabled} />
    </div>
  );
}
