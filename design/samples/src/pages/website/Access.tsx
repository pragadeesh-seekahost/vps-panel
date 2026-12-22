import { KeyRound, LogIn, PlugZap } from "lucide-react";
import { Badge, Button, Card, Row, Toggle } from "../../ui";
import { SiteTop } from "./common";

const modes = [
  { title: "No access", text: "Nobody can log in as this site." },
  {
    title: "SFTP only",
    text: "Upload and edit files with FileZilla or WinSCP. Locked to the site's own folder.",
    recommended: true,
  },
  { title: "SSH shell", text: "Command line as the site user, for git, Composer or WP-CLI. Can't read other sites." },
];

const keys = [
  {
    label: "Priya's laptop",
    type: "ed25519",
    fingerprint: "SHA256:q3Vb7xK2mPn9rT4wLs8dYh1cZf6uJe0aGo5iNk",
    added: "8 Oct 2026",
  },
  {
    label: "Agency deploy",
    type: "ed25519",
    fingerprint: "SHA256:Hk4tWm2sXq8vBn6pRz1yLc9dFj3gAe7uTo0iMw",
    added: "2 Dec 2026",
  },
];

export default function Access() {
  return (
    <>
      <SiteTop current="SSH & SFTP" />

      <Row>
        <Card title="Login access" icon={<LogIn />}>
          <ul className="grid grid-cols-1 gap-3 md:grid-cols-3" role="radiogroup" aria-label="Login access">
            {modes.map((m) => (
              <li
                key={m.title}
                role="radio"
                aria-checked={m.title === "SSH shell"}
                className={`rounded-xl bg-surface p-4 ${m.title === "SSH shell" ? "ring-2 ring-brand" : "ring-1 ring-inset ring-line"}`}
              >
                <div className="flex items-center gap-2 text-sm font-medium">
                  {m.title}
                  {m.recommended && <Badge tone="brand">Recommended</Badge>}
                </div>
                <div className="mt-1 text-sm text-ink-muted">{m.text}</div>
              </li>
            ))}
          </ul>
          <div className="mt-5 flex flex-wrap items-center justify-between gap-4">
            <label className="flex items-center gap-3 text-sm">
              <Toggle on={false} />
              Also allow logging in with a password
            </label>
            <Button>Save access</Button>
          </div>
        </Card>
      </Row>

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-7"
          title="SSH keys"
          icon={<KeyRound />}
          actions={
            <Button size="sm" variant="secondary">
              Add an SSH key
            </Button>
          }
        >
          <ul className="divide-y divide-line">
            {keys.map((k) => (
              <li key={k.label} className="flex items-center justify-between gap-4 py-4">
                <div className="min-w-0">
                  <div className="flex items-center gap-2 text-sm font-medium">
                    {k.label} <Badge>{k.type}</Badge>
                  </div>
                  <div className="mt-1 truncate font-mono text-xs text-ink-muted">{k.fingerprint}</div>
                  <div className="mt-0.5 text-xs text-ink-faint">Added {k.added}</div>
                </div>
                <button className="shrink-0 text-xs font-medium text-red hover:underline">Remove</button>
              </li>
            ))}
          </ul>
        </Card>
        <Card
          className="xl:col-span-5"
          follow
          wash="brand"
          bodyClass="flex flex-col"
          title="Connection details"
          icon={<PlugZap />}
        >
          <dl className="grid grid-cols-2 gap-x-6 gap-y-4">
            {[
              ["Protocol", "SSH / SFTP"],
              ["Port", "22"],
              ["Host", "203.0.113.10"],
              ["Username", "s_seekahost_demo"],
            ].map(([k, v]) => (
              <div key={k} className="min-w-0">
                <dt className="text-sm text-ink-muted">{k}</dt>
                <dd className="mt-1 truncate font-mono text-[13px]">{v}</dd>
              </div>
            ))}
          </dl>
          <div className="mt-auto pt-5">
            <div className="rounded-xl bg-surface-muted px-4 py-3 font-mono text-[13px] ring-1 ring-inset ring-line">
              ssh s_seekahost_demo@203.0.113.10
            </div>
          </div>
        </Card>
      </Row>
    </>
  );
}
