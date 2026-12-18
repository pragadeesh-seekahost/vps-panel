import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { ArchiveRestore, LifeBuoy, ShieldCheck } from "lucide-react";
import { api, errorMessage } from "../../api";
import { Alert, Badge, Button, Card } from "../../components/ui";
import { timeAgo } from "../../format";
import { navigate } from "../../router";

type Tone = "good" | "warn" | "bad" | "neutral" | "accent";

/** The security score and the last backup, in a few words each. */
export function useProtection(): { security: { tone: Tone; text: string }; backup: { tone: Tone; text: string } } {
  const sec = useQuery({
    queryKey: ["security"],
    queryFn: api.security,
    staleTime: 5 * 60_000,
  });
  const bk = useQuery({
    queryKey: ["backups"],
    queryFn: api.backups,
    staleTime: 60_000,
  });
  const score = sec.data?.score;
  const security: { tone: Tone; text: string } = {
    tone:
      score === undefined ? "neutral" : score >= 90 ? "good" : score >= 75 ? "accent" : score >= 50 ? "warn" : "bad",
    text: score === undefined ? (sec.isError ? "Unavailable" : "Checking…") : `${score} / 100`,
  };

  const last = bk.data?.runs.find((r) => r.origin !== "pre_restore");
  const plans = bk.data?.plans.filter((p) => p.enabled).length ?? 0;
  let backup: { tone: Tone; text: string } = { tone: "neutral", text: bk.isError ? "Unavailable" : "Checking…" };
  if (bk.data) {
    if (bk.data.destinations.length === 0 || plans === 0) backup = { tone: "bad", text: "No backup plan" };
    else if (!last) backup = { tone: "warn", text: "No backup yet" };
    else if (last.state === "running") backup = { tone: "accent", text: "Backing up now" };
    else if (last.state === "done") backup = { tone: "good", text: `Last one ${timeAgo(last.started_at)}` };
    else backup = { tone: "bad", text: last.state === "partial" ? "Last one partly failed" : "Last one failed" };
  }
  return { security, backup };
}

/** Security score and backups as two small links, for the dashboard's opening banner. */
export function ProtectionLinks() {
  const { security, backup } = useProtection();
  return (
    <div className="flex flex-wrap gap-2">
      {[
        { to: "/security", icon: <ShieldCheck size={16} aria-hidden />, label: "Security", ...security },
        { to: "/backups", icon: <ArchiveRestore size={16} aria-hidden />, label: "Backups", ...backup },
      ].map((l) => (
        <button
          key={l.to}
          type="button"
          onClick={() => navigate(l.to)}
          className="flex items-center gap-2.5 rounded-tile border border-line bg-surface py-2 pl-3 pr-2 text-left text-sm transition-colors hover:border-line-strong"
        >
          <span className="text-ink-muted">{l.icon}</span>
          <span className="text-ink">{l.label}</span>
          <Badge tone={l.tone}>{l.text}</Badge>
        </button>
      ))}
    </div>
  );
}

export function SupportCard() {
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const download = async () => {
    setError(undefined);
    setBusy(true);
    try {
      await api.supportBundle();
    } catch (e) {
      setError(errorMessage(e));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Card
      title="Need help?"
      icon={<LifeBuoy />}
      tone="coral"
      info="The support file holds health checks, service states, versions and recent logs, for SeekaHost support. Passwords, keys and tokens are removed; your website files, databases and backups are never included."
    >
      <div className="space-y-4">
        <p className="text-sm text-ink">Send SeekaHost support a file that shows what is going on with this server.</p>
        <Button variant="secondary" disabled={busy} onClick={() => void download()}>
          <LifeBuoy size={16} aria-hidden /> {busy ? "Collecting… (up to a minute)" : "Download support file"}
        </Button>
      </div>
      {error && (
        <div className="mt-3">
          <Alert>{error}</Alert>
        </div>
      )}
    </Card>
  );
}
