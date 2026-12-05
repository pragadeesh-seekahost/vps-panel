import { useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { ArchiveRestore, LifeBuoy, ShieldCheck } from "lucide-react";
import { api, errorMessage } from "../../api";
import { Alert, Badge, Button, Card } from "../../components/ui";
import { timeAgo } from "../../format";
import { navigate } from "../../router";

/** ProtectionCard sums up the security score and the latest backup. */
export function ProtectionCard() {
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
  const scoreTone =
    score === undefined ? "neutral" : score >= 90 ? "good" : score >= 75 ? "accent" : score >= 50 ? "warn" : "bad";
  const last = bk.data?.runs.find((r) => r.origin !== "pre_restore");
  const plans = bk.data?.plans.filter((p) => p.enabled).length ?? 0;
  let backup: {
    tone: "good" | "warn" | "bad" | "neutral" | "accent";
    text: string;
  } = { tone: "neutral", text: "Checking…" };
  if (bk.data) {
    if (bk.data.destinations.length === 0 || plans === 0) backup = { tone: "bad", text: "No backup plan" };
    else if (!last) backup = { tone: "warn", text: "No backup yet" };
    else if (last.state === "running") backup = { tone: "accent", text: "Backing up now" };
    else if (last.state === "done")
      backup = {
        tone: "good",
        text: `Last backup ${timeAgo(last.started_at)}`,
      };
    else
      backup = {
        tone: "bad",
        text: last.state === "partial" ? "Last backup partly failed" : "Last backup failed",
      };
  }
  return (
    <Card title="Protection">
      <div className="space-y-3">
        <button
          type="button"
          onClick={() => navigate("/security")}
          className="flex w-full items-center justify-between gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3 text-left hover:border-line-strong"
        >
          <span className="flex items-center gap-2 text-sm">
            <ShieldCheck size={16} className="text-ink-faint" aria-hidden /> Security score
          </span>
          <Badge tone={scoreTone}>
            {score === undefined ? (sec.isError ? "Unavailable" : "Checking…") : `${score} / 100`}
          </Badge>
        </button>
        <button
          type="button"
          onClick={() => navigate("/backups")}
          className="flex w-full items-center justify-between gap-3 rounded-control border border-line bg-surface-sunken px-4 py-3 text-left hover:border-line-strong"
        >
          <span className="flex items-center gap-2 text-sm">
            <ArchiveRestore size={16} className="text-ink-faint" aria-hidden /> Backups
          </span>
          <Badge tone={backup.tone}>{bk.isError ? "Unavailable" : backup.text}</Badge>
        </button>
      </div>
    </Card>
  );
}

/** SupportCard downloads a support file for SeekaHost support. */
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
      info="The support file holds health checks, service states, versions and recent logs, for SeekaHost support. Passwords, keys and tokens are removed; your website files, databases and backups are never included."
    >
      <div className="flex flex-wrap items-center justify-between gap-4">
        <p className="max-w-xl text-sm text-ink">
          Send SeekaHost support a file that shows what is going on with this server.
        </p>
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
