import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ReactNode, useState } from "react";
import { Bug, ChevronRight, Flame, Lock, RefreshCw, ShieldCheck } from "lucide-react";
import { api, errorMessage, FixResult, SecurityCheck } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Alert, Button, Card } from "../../components/ui";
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
  const r = 58;
  const c = 2 * Math.PI * r;
  const { color } = scoreLabel(score);
  return (
    <svg
      viewBox="0 0 144 144"
      className="h-36 w-36 shrink-0"
      role="img"
      aria-label={`Security score ${score} out of 100`}
    >
      <circle cx="72" cy="72" r={r} fill="none" stroke="rgb(var(--surface-sunken))" strokeWidth="14" />
      <circle
        cx="72"
        cy="72"
        r={r}
        fill="none"
        stroke={color}
        strokeWidth="14"
        strokeLinecap="round"
        strokeDasharray={`${(c * score) / 100} ${c}`}
        transform="rotate(-90 72 72)"
        style={{ transition: "stroke-dasharray 700ms cubic-bezier(0.2, 0.8, 0.2, 1)" }}
      />
      <text
        x="72"
        y="78"
        textAnchor="middle"
        className="fill-ink"
        style={{ fontSize: 44, fontWeight: 300, letterSpacing: "-0.03em" }}
      >
        {score}
      </text>
      <text x="72" y="100" textAnchor="middle" className="fill-ink-faint" style={{ fontSize: 12 }}>
        out of 100
      </text>
    </svg>
  );
}

type Tone = "good" | "warn" | "bad" | "neutral";
const toneIcon: Record<Tone, string> = {
  good: "bg-good/[0.12] text-good-ink",
  warn: "bg-warn/[0.13] text-warn-ink",
  bad: "bg-bad/[0.10] text-bad",
  neutral: "bg-surface-sunken text-ink-faint",
};
const toneChip: Record<Tone, string> = {
  good: "bg-good/[0.12] text-good-ink",
  warn: "bg-warn/[0.13] text-warn-ink",
  bad: "bg-bad/[0.10] text-bad-ink",
  neutral: "bg-surface-sunken text-ink-muted",
};

/** ProtectionTile is one layer of protection: its state at a glance, and a way in. */
function ProtectionTile({
  icon,
  label,
  state,
  value,
  tone,
  to,
  action,
}: {
  icon: ReactNode;
  label: string;
  state: string;
  value: string;
  tone: Tone;
  to?: string;
  /** action replaces the page link: what the tile says and does when clicked. */
  action?: { label: string; run: () => void };
}) {
  const go = to ? () => navigate(to) : action?.run;
  const goLabel = to ? `Open ${label.toLowerCase()}` : action?.label;
  const body = (
    <>
      <div className="flex items-start justify-between gap-3">
        <span className={`flex h-11 w-11 items-center justify-center rounded-pill ${toneIcon[tone]}`}>{icon}</span>
        <span className={`rounded-pill px-2.5 py-1 text-xs font-medium ${toneChip[tone]}`}>{state}</span>
      </div>
      <div className="mt-5">
        <div className="text-sm text-ink-muted">{label}</div>
        <div className="mt-0.5 text-lg font-medium tracking-[-0.01em] text-ink">{value}</div>
      </div>
      {go && (
        <span className="mt-auto inline-flex items-center gap-1 pt-4 text-xs font-medium text-ink-muted transition-colors group-hover:text-ink">
          {goLabel} <ChevronRight size={14} className="transition-transform group-hover:translate-x-0.5" aria-hidden />
        </span>
      )}
    </>
  );
  const cls = "glass flex flex-col rounded-tile p-5 text-left";
  return go ? (
    <button
      type="button"
      onClick={go}
      className={`group ${cls} transition-transform duration-200 hover:-translate-y-0.5`}
    >
      {body}
    </button>
  ) : (
    <div className={cls}>{body}</div>
  );
}

function CheckRow({ check, onFix, busy }: { check: SecurityCheck; onFix: (id: string) => void; busy: boolean }) {
  const title = check.link ? (
    <button
      type="button"
      onClick={() => navigate(check.link!)}
      className="group inline-flex items-center gap-1 text-left text-sm font-medium text-ink hover:text-accent-strong"
    >
      {check.title}
      <ChevronRight
        size={14}
        className="shrink-0 text-ink-faint transition-transform group-hover:translate-x-0.5 group-hover:text-accent-strong"
        aria-hidden
      />
    </button>
  ) : (
    <div className={`text-sm font-medium ${check.status === "na" ? "text-ink-muted" : "text-ink"}`}>{check.title}</div>
  );
  return (
    <li className="grid grid-cols-[auto_1fr] items-center gap-x-4 gap-y-3 border-t border-line px-6 py-4 first:border-t-0 sm:grid-cols-[auto_1fr_auto]">
      <span className="self-start pt-0.5">{statusIcon(check.status)}</span>
      <div className="min-w-0">
        {title}
        <p className="mt-0.5 text-sm text-ink-muted">{check.detail}</p>
      </div>
      {check.fix && (
        <div className="col-start-2 sm:col-start-3">
          <Button
            size="sm"
            variant={check.status === "pass" ? "secondary" : "primary"}
            disabled={busy}
            onClick={() => onFix(check.fix!)}
          >
            {check.fix_label}
          </Button>
        </div>
      )}
    </li>
  );
}

export default function SecurityOverview() {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: ["security"], queryFn: api.security, staleTime: 30_000 });
  const fw = useQuery({
    queryKey: ["firewall"],
    queryFn: api.firewall,
    refetchInterval: (s) => (s.state.data?.pending ? 2000 : false),
  });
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
      <div className="grid grid-cols-1 gap-5 xl:grid-cols-[minmax(0,440px)_1fr]">
        <section className="glass flex flex-col rounded-card p-6">
          <div className="flex flex-wrap items-center gap-6">
            <ScoreRing score={score} />
            <div className="min-w-[170px] flex-1">
              <div className="text-sm text-ink-muted">Security score</div>
              <div className="mt-0.5 text-3xl font-light" style={{ color: label.color }}>
                {label.text}
              </div>
              <p className="mt-2 text-sm text-ink-muted">
                {counts.fail === 0 && counts.warn === 0
                  ? "Every check passes."
                  : "Fix the red checks below to raise it."}
              </p>
            </div>
          </div>
          {/* What the score is made of: one segment per kind of result. */}
          <div className="mt-6 flex h-2 gap-1" aria-hidden>
            {(["fail", "warn", "pass"] as const).map(
              (k) =>
                counts[k] > 0 && (
                  <span
                    key={k}
                    className={`rounded-pill ${k === "fail" ? "bg-bad" : k === "warn" ? "bg-warn" : "bg-good"}`}
                    style={{ flexGrow: counts[k] }}
                  />
                ),
            )}
          </div>
          <ul className="mb-6 mt-3 flex flex-wrap gap-x-5 gap-y-1 text-xs text-ink-muted">
            <li className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-pill bg-bad" aria-hidden /> {counts.fail} to fix
            </li>
            <li className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-pill bg-warn" aria-hidden /> {counts.warn} to look at
            </li>
            <li className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-pill bg-good" aria-hidden /> {counts.pass} passing
            </li>
          </ul>
          <div className="mt-auto flex items-center justify-between gap-3 border-t border-line pt-4">
            <span className="text-xs text-ink-faint">Checked {timeAgo(q.data.checked)}</span>
            <Button variant="secondary" size="sm" disabled={q.isFetching} onClick={refresh}>
              <RefreshCw size={14} className={q.isFetching ? "animate-spin" : ""} aria-hidden />{" "}
              {q.isFetching ? "Checking…" : "Check again"}
            </Button>
          </div>
        </section>
        <div className="grid gap-5 sm:grid-cols-2">
          <ProtectionTile
            icon={<Flame size={20} aria-hidden />}
            label="Firewall"
            to="/security/firewall"
            tone={audit.firewall_active ? "good" : "bad"}
            state={audit.firewall_active ? "On" : audit.firewall_installed ? "Off" : "Missing"}
            value={
              audit.firewall_active
                ? "Only allowed ports are open"
                : audit.firewall_installed
                  ? "Turned off"
                  : "Not installed"
            }
          />
          <ProtectionTile
            icon={<ShieldCheck size={20} aria-hidden />}
            label="Fail2ban"
            to="/security/fail2ban"
            tone={audit.fail2ban_running ? "good" : "bad"}
            state={audit.fail2ban_running ? "On" : audit.fail2ban_installed ? "Stopped" : "Missing"}
            value={
              audit.fail2ban_running ? "Blocking attackers" : audit.fail2ban_installed ? "Not running" : "Not installed"
            }
          />
          <ProtectionTile
            icon={<Lock size={20} aria-hidden />}
            label="System updates"
            action={
              audit.pending_updates > 0
                ? {
                    label: "See the check",
                    run: () =>
                      document
                        .getElementById("security-checks")
                        ?.scrollIntoView({ behavior: "smooth", block: "start" }),
                  }
                : undefined
            }
            tone={audit.pending_updates === 0 ? "good" : audit.security_updates > 0 ? "warn" : "neutral"}
            state={audit.pending_updates === 0 ? "Current" : "Waiting"}
            value={
              audit.pending_updates === 0
                ? "Up to date"
                : `${audit.pending_updates} waiting, ${audit.security_updates} for security`
            }
          />
          <ProtectionTile
            icon={<Bug size={20} aria-hidden />}
            label="Malware"
            to="/security/malware"
            tone={!audit.clamav_installed ? "warn" : malware.open > 0 ? "bad" : malware.last_scan ? "good" : "neutral"}
            state={
              !audit.clamav_installed
                ? "Missing"
                : malware.open > 0
                  ? "Found"
                  : malware.last_scan
                    ? "Clean"
                    : "Not scanned"
            }
            value={
              !audit.clamav_installed
                ? "Scanner not installed"
                : malware.open > 0
                  ? `${malware.open} suspicious file${malware.open === 1 ? "" : "s"}`
                  : malware.last_scan
                    ? `Scanned ${timeAgo(malware.last_scan)}`
                    : "No scan yet"
            }
          />
        </div>
      </div>

      {fix.isError && <Alert>{errorMessage(fix.error)}</Alert>}
      {result?.added && result.added.length > 0 && (
        <Alert tone="info">
          Before turning the firewall on, these ports were opened so you keep access: {result.added.join(", ")}.
        </Alert>
      )}
      {result?.job && (
        <Card
          title={result.job.title}
          actions={
            <Button variant="ghost" size="sm" onClick={() => setResult(undefined)}>
              Close
            </Button>
          }
        >
          <JobProgress jobId={result.job.id} onFinished={refresh} />
        </Card>
      )}

      <div id="security-checks" className="scroll-mt-6" />
      <Card title="Checks" info="Fix the red ones first; they are ordered by how much they matter." padded={false}>
        <ul>
          {sorted.map((c) => (
            <CheckRow key={c.id} check={c} busy={fix.isPending} onFix={(id) => fix.mutate(id)} />
          ))}
        </ul>
      </Card>
    </div>
  );
}
