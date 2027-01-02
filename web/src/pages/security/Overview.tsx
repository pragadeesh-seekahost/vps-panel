import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { ListChecks, RefreshCw, Wrench } from "lucide-react";
import { api, errorMessage, FixResult, SecurityCheck } from "../../api";
import JobProgress from "../../components/JobProgress";
import { Dial } from "../../components/chart";
import { Alert, Button, Card, Row } from "../../components/ui";
import { timeAgo } from "../../format";
import { navigate } from "../../router";
import { PendingChange, SecurityTop, statusIcon } from "./common";

const order = { fail: 0, warn: 1, pass: 2, na: 3 };

function scoreLabel(score: number): string {
  if (score >= 90) return "Excellent";
  if (score >= 75) return "Good";
  if (score >= 50) return "Needs work";
  return "At risk";
}

function CheckTitle({ check }: { check: SecurityCheck }) {
  const cls = `text-sm font-medium ${check.status === "na" ? "text-ink-muted" : "text-ink"}`;
  return check.link ? (
    <a
      href={check.link}
      onClick={(e) => {
        e.preventDefault();
        navigate(check.link!);
      }}
      className={`${cls} hover:text-brand-strong hover:underline`}
    >
      {check.title}
    </a>
  ) : (
    <div className={cls}>{check.title}</div>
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

  const top = (
    <SecurityTop
      current="overview"
      actions={
        <Button variant="secondary" disabled={!q.data || q.isFetching} onClick={refresh}>
          <RefreshCw size={16} className={q.isFetching ? "animate-spin" : ""} aria-hidden />{" "}
          {q.isFetching ? "Checking…" : "Check again"}
        </Button>
      }
    />
  );
  if (q.isError)
    return (
      <>
        {top}
        <Row>
          <Alert>{errorMessage(q.error)}</Alert>
        </Row>
      </>
    );
  if (!q.data)
    return (
      <>
        {top}
        <p className="mt-6 text-sm text-ink-muted">Checking the server… this takes a few seconds.</p>
      </>
    );

  const { score, checks } = q.data;
  const sorted = [...checks].sort((a, b) => order[a.status] - order[b.status] || b.weight - a.weight);
  const toFix = sorted.filter((c) => c.status === "fail" || c.status === "warn");
  const counts = { pass: 0, warn: 0, fail: 0 };
  for (const c of checks) if (c.status !== "na") counts[c.status]++;

  return (
    <>
      {top}
      {fw.data?.pending && <PendingChange pending={fw.data.pending} />}
      {(fix.isError || (result?.added?.length ?? 0) > 0 || result?.job) && (
        <Row>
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
        </Row>
      )}

      <Row className="xl:grid-cols-12">
        <Card
          className="xl:col-span-4"
          title="Security score"
          icon={<ListChecks />}
          actions={<span className="text-sm text-ink-faint">{timeAgo(q.data.checked)}</span>}
        >
          <div className="pt-2">
            <Dial value={score} label={scoreLabel(score)} />
          </div>
          <div className="mt-6 grid grid-cols-3 gap-3 text-center">
            <div className="rounded-xl bg-green-soft px-2 py-3">
              <div className="text-xl font-medium text-green">{counts.pass}</div>
              <div className="text-xs text-green">Passing</div>
            </div>
            <div className="rounded-xl bg-amber-soft px-2 py-3">
              <div className="text-xl font-medium text-amber">{counts.warn}</div>
              <div className="text-xs text-amber">To improve</div>
            </div>
            <div className="rounded-xl bg-red-soft px-2 py-3">
              <div className="text-xl font-medium text-red">{counts.fail}</div>
              <div className="text-xs text-red">To fix</div>
            </div>
          </div>
        </Card>
        {toFix.length > 0 ? (
          <Card
            className="xl:col-span-8"
            follow
            wash="warm"
            title="Fix these first"
            icon={<Wrench />}
            bodyClass="flex flex-col"
          >
            <ul className="flex flex-1 flex-col justify-between gap-3">
              {toFix.map((c) => (
                <li
                  key={c.id}
                  className="flex flex-wrap items-center gap-4 rounded-xl border-card border-edge bg-surface px-4 py-3"
                >
                  <span className="shrink-0">{statusIcon(c.status)}</span>
                  <div className="min-w-0 flex-1 basis-60">
                    <div className="text-sm font-medium">{c.title}</div>
                    <div className="mt-0.5 text-sm text-ink-muted">{c.detail}</div>
                  </div>
                  {c.fix ? (
                    <Button size="sm" disabled={fix.isPending} onClick={() => fix.mutate(c.fix!)}>
                      {c.fix_label}
                    </Button>
                  ) : (
                    c.link && (
                      <Button size="sm" variant="secondary" onClick={() => navigate(c.link!)}>
                        {c.fix_label ?? "Open"}
                      </Button>
                    )
                  )}
                </li>
              ))}
            </ul>
          </Card>
        ) : (
          <Card className="xl:col-span-8" follow wash="brand" title="Nothing to fix" icon={<Wrench />}>
            <p className="text-sm text-ink-muted">
              Every check passes. The panel checks again whenever you open this page.
            </p>
          </Card>
        )}
      </Row>

      <Row>
        <Card
          title="Every check"
          icon={<ListChecks />}
          actions={<span className="text-sm text-ink-faint">{checks.length} checks</span>}
        >
          <ul className="grid grid-cols-1 gap-x-10 lg:grid-cols-2">
            {sorted.map((c) => (
              <li key={c.id} className="flex gap-3 border-b border-line py-3.5">
                <span className="mt-0.5 shrink-0">{statusIcon(c.status)}</span>
                <div className="min-w-0 flex-1">
                  <CheckTitle check={c} />
                  <div className="mt-0.5 text-sm text-ink-muted">{c.detail}</div>
                </div>
                {c.fix && c.status === "pass" && (
                  <button
                    type="button"
                    disabled={fix.isPending}
                    onClick={() => fix.mutate(c.fix!)}
                    className="shrink-0 self-center text-xs font-medium text-brand-strong hover:underline disabled:opacity-45"
                  >
                    {c.fix_label}
                  </button>
                )}
              </li>
            ))}
          </ul>
        </Card>
      </Row>
    </>
  );
}
