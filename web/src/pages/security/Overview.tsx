import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ArrowRight, Bug, Flame, Lock, RefreshCw, ShieldCheck } from "lucide-react";
import { api, errorMessage, FixResult, SecurityCheck } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Badge, Button, Card, Tile } from "../../components/ui";
import { timeAgo } from "../../format";
import { navigate } from "../../router";
import { PendingChange, statusIcon } from "./common";

const order = { fail: 0, warn: 1, pass: 2, na: 3 };

function scoreLabel(score: number): { text: string; tone: "good" | "accent" | "warn" | "bad"; color: string } {
  if (score >= 90) return { text: "Excellent", tone: "good", color: "rgb(var(--good))" };
  if (score >= 75) return { text: "Good", tone: "accent", color: "rgb(var(--accent))" };
  if (score >= 50) return { text: "Needs work", tone: "warn", color: "rgb(var(--warn))" };
  return { text: "At risk", tone: "bad", color: "rgb(var(--bad))" };
}

/** ScoreRing draws the score as a ring that fills clockwise. */
function ScoreRing({ score }: { score: number }) {
  const r = 52;
  const c = 2 * Math.PI * r;
  const { color } = scoreLabel(score);
  return (
    <svg viewBox="0 0 128 128" className="h-36 w-36 shrink-0" role="img" aria-label={`Security score ${score} out of 100`}>
      <circle cx="64" cy="64" r={r} fill="none" stroke="rgb(var(--surface-raised))" strokeWidth="12" />
      <circle
        cx="64"
        cy="64"
        r={r}
        fill="none"
        stroke={color}
        strokeWidth="12"
        strokeLinecap="round"
        strokeDasharray={`${(c * score) / 100} ${c}`}
        transform="rotate(-90 64 64)"
        style={{ transition: "stroke-dasharray 600ms ease" }}
      />
      <text x="64" y="62" textAnchor="middle" className="fill-ink" style={{ fontSize: 34, fontWeight: 600 }}>
        {score}
      </text>
      <text x="64" y="84" textAnchor="middle" className="fill-ink-faint" style={{ fontSize: 11, letterSpacing: "0.12em" }}>
        OF 100
      </text>
    </svg>
  );
}

function CheckRow({ check, onFix, busy }: { check: SecurityCheck; onFix: (id: string) => void; busy: boolean }) {
  return (
    <li className="flex flex-wrap items-start gap-3 border-t border-line px-5 py-4 first:border-t-0">
      <span className="mt-0.5">{statusIcon(check.status)}</span>
      <div className="min-w-0 flex-1">
        <div className={`text-sm font-medium ${check.status === "na" ? "text-ink-muted" : "text-ink"}`}>{check.title}</div>
        <p className="mt-0.5 text-sm text-ink-muted">{check.detail}</p>
      </div>
      <div className="flex shrink-0 items-center justify-end gap-2 sm:min-w-[230px]">
        {check.fix && (
          <Button size="sm" variant={check.status === "pass" ? "secondary" : "primary"} disabled={busy} onClick={() => onFix(check.fix!)}>
            {check.fix_label}
          </Button>
        )}
        {check.link ? (
          <Button size="sm" variant="ghost" onClick={() => navigate(check.link!)} aria-label={`Open ${check.title}`}>
            Open <ArrowRight size={14} aria-hidden />
          </Button>
        ) : (
          <span className="hidden w-[68px] sm:block" aria-hidden />
        )}
      </div>
    </li>
  );
}

export default function SecurityOverview() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["security"], queryFn: api.security, staleTime: 30_000 });
  const fw = useQuery({ queryKey: ["firewall"], queryFn: api.firewall, refetchInterval: (s) => (s.state.data?.pending ? 2000 : false) });
  const [result, setResult] = useState<FixResult>();
  const refresh = () => {
    void qc.invalidateQueries({ queryKey: ["security"] });
    void qc.invalidateQueries({ queryKey: ["firewall"] });
  };
  const fix = useMutation({
    mutationFn: api.securityFix,
    onSuccess: (r) => {
      setResult(r);
      if (!r.job) refresh();
    },
  });

  if (q.isError) return <Alert>{errorMessage(q.error)}</Alert>;
  if (!q.data) {
    return (
      <Card>
        <p className="text-sm text-ink-muted">Checking the server… this takes a few seconds.</p>
      </Card>
    );
  }
  const { score, checks, audit, malware } = q.data;
  const label = scoreLabel(score);
  const sorted = [...checks].sort((a, b) => order[a.status] - order[b.status] || b.weight - a.weight);
  const counts = { pass: 0, warn: 0, fail: 0 };
  for (const c of checks) if (c.status !== "na") counts[c.status]++;

  return (
    <div className="space-y-6">
      {fw.data?.pending && <PendingChange pending={fw.data.pending} />}
      <div className="grid grid-cols-1 gap-6 xl:grid-cols-[minmax(0,420px)_1fr]">
        <Card>
          <div className="flex flex-wrap items-center gap-6">
            <ScoreRing score={score} />
            <div className="min-w-0 space-y-3">
              <Badge tone={label.tone}>{label.text}</Badge>
              <p className="text-sm text-ink-muted">
                {counts.fail === 0 && counts.warn === 0
                  ? "Every check passes."
                  : `${counts.fail} to fix, ${counts.warn} to look at, ${counts.pass} passing.`}
              </p>
              <Button variant="secondary" size="sm" disabled={q.isFetching} onClick={refresh}>
                <RefreshCw size={14} className={q.isFetching ? "animate-spin" : ""} aria-hidden /> {q.isFetching ? "Checking…" : "Check again"}
              </Button>
              <p className="text-xs text-ink-faint">Checked {timeAgo(q.data.checked)}</p>
            </div>
          </div>
        </Card>
        <div className="grid gap-4 sm:grid-cols-2">
          <Tile className="flex items-center gap-3">
            <Flame size={20} className={audit.firewall_active ? "text-good" : "text-bad"} aria-hidden />
            <div>
              <div className="text-xs uppercase tracking-[0.12em] text-ink-faint">Firewall</div>
              <div className="text-sm font-medium">{audit.firewall_active ? "On" : audit.firewall_installed ? "Off" : "Not installed"}</div>
            </div>
          </Tile>
          <Tile className="flex items-center gap-3">
            <ShieldCheck size={20} className={audit.fail2ban_running ? "text-good" : "text-bad"} aria-hidden />
            <div>
              <div className="text-xs uppercase tracking-[0.12em] text-ink-faint">Fail2ban</div>
              <div className="text-sm font-medium">{audit.fail2ban_running ? "Blocking attackers" : audit.fail2ban_installed ? "Stopped" : "Not installed"}</div>
            </div>
          </Tile>
          <Tile className="flex items-center gap-3">
            <Lock size={20} className={audit.security_updates === 0 ? "text-good" : "text-warn"} aria-hidden />
            <div>
              <div className="text-xs uppercase tracking-[0.12em] text-ink-faint">Updates</div>
              <div className="text-sm font-medium">
                {audit.pending_updates === 0 ? "Up to date" : `${audit.pending_updates} waiting (${audit.security_updates} security)`}
              </div>
            </div>
          </Tile>
          <Tile className="flex items-center gap-3">
            <Bug size={20} className={malware.open > 0 ? "text-bad" : audit.clamav_installed ? "text-good" : "text-ink-faint"} aria-hidden />
            <div>
              <div className="text-xs uppercase tracking-[0.12em] text-ink-faint">Malware</div>
              <div className="text-sm font-medium">
                {!audit.clamav_installed
                  ? "Scanner not installed"
                  : malware.open > 0
                    ? `${malware.open} suspicious file${malware.open === 1 ? "" : "s"}`
                    : malware.last_scan
                      ? `Clean · scanned ${timeAgo(malware.last_scan)}`
                      : "Not scanned yet"}
              </div>
            </div>
          </Tile>
        </div>
      </div>

      {fix.isError && <Alert>{errorMessage(fix.error)}</Alert>}
      {result?.added && result.added.length > 0 && (
        <Alert tone="info">Before turning the firewall on, these ports were opened so you keep access: {result.added.join(", ")}.</Alert>
      )}
      {result?.job && (
        <Card title={result.job.title} actions={<Button variant="ghost" size="sm" onClick={() => setResult(undefined)}>Close</Button>}>
          <JobProgress jobId={result.job.id} onFinished={refresh} />
        </Card>
      )}

      <Card title="Checks" description="Fix the red ones first; they are ordered by how much they matter." padded={false}>
        <ul>
          {sorted.map((c) => (
            <CheckRow key={c.id} check={c} busy={fix.isPending} onFix={(id) => fix.mutate(id)} />
          ))}
        </ul>
      </Card>
    </div>
  );
}
