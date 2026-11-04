import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, AuditEntry, errorMessage } from "../api";
import { Alert, Button } from "../components/ui";
import { formatDateTime } from "../format";

const actionLabels: Record<string, string> = {
  "panel.claim": "Claimed the server",
  "panel.claim_code": "Entered a claim code",
  "auth.login": "Signed in",
  "auth.logout": "Signed out",
  "auth.session_revoke": "Signed out a device",
  "auth.password_change": "Changed password",
  "auth.password_reset": "Reset password from the server",
  "auth.totp_enable": "Turned on two-step login",
  "auth.totp_disable": "Turned off two-step login from the server",
  "auth.recovery_codes_regenerate": "Created new recovery codes",
};

function describe(e: AuditEntry): string {
  if (e.action.startsWith("service.")) return `${e.action.slice(8)[0]!.toUpperCase()}${e.action.slice(9)} ${e.target}`;
  const base = actionLabels[e.action] ?? e.action;
  if (e.action === "auth.login" && e.result === "failed") return `Failed sign-in${e.target ? ` as ${e.target}` : ""}`;
  if (e.action === "panel.claim_code" && e.result === "failed") return "Wrong claim code entered";
  return base;
}

export default function Activity() {
  const verify = useQuery({ queryKey: ["audit-verify"], queryFn: api.auditVerify });
  const q = useInfiniteQuery({
    queryKey: ["audit"],
    queryFn: ({ pageParam }) => api.audit(pageParam),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.entries.length === 50 ? last.entries[last.entries.length - 1]!.id : undefined),
  });
  const entries = q.data?.pages.flatMap((p) => p.entries) ?? [];

  return (
    <div className="space-y-6">
      <header className="flex flex-wrap items-end justify-between gap-3">
        <div>
          <h1 className="text-2xl font-semibold">Activity log</h1>
          <p className="text-sm text-slate-500 dark:text-slate-400">Every sign-in and change made through the panel.</p>
        </div>
        {verify.data &&
          (verify.data.ok ? (
            <span className="rounded-full bg-emerald-100 px-3 py-1 text-xs font-medium text-emerald-800 dark:bg-emerald-900/40 dark:text-emerald-300">
              Log intact · {verify.data.entries} entries checked
            </span>
          ) : (
            <span className="rounded-full bg-red-100 px-3 py-1 text-xs font-medium text-red-800 dark:bg-red-900/40 dark:text-red-300">
              Tampering detected at entry #{verify.data.broken_at}
            </span>
          ))}
      </header>
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      <div className="overflow-x-auto rounded-lg border border-slate-200 bg-white dark:border-slate-800 dark:bg-slate-900">
        <table className="w-full text-left text-sm">
          <thead className="border-b border-slate-200 text-slate-500 dark:border-slate-800 dark:text-slate-400">
            <tr>
              <th className="px-4 py-2 font-medium">When</th>
              <th className="px-4 py-2 font-medium">What</th>
              <th className="px-4 py-2 font-medium">Who</th>
              <th className="px-4 py-2 font-medium">From</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((e) => (
              <tr key={e.id} className="border-b border-slate-100 last:border-0 dark:border-slate-800">
                <td className="whitespace-nowrap px-4 py-2 text-slate-500 dark:text-slate-400">{formatDateTime(e.time)}</td>
                <td className="px-4 py-2">
                  <span className={e.result === "failed" ? "text-red-700 dark:text-red-400" : ""}>{describe(e)}</span>
                  {e.result === "failed" && e.details?.reason && <span className="ml-2 text-xs text-slate-500">({e.details.reason.replace(/_/g, " ")})</span>}
                </td>
                <td className="px-4 py-2">{e.actor}</td>
                <td className="px-4 py-2 font-mono text-xs">{e.ip}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {q.hasNextPage && (
        <Button variant="secondary" disabled={q.isFetchingNextPage} onClick={() => void q.fetchNextPage()}>
          {q.isFetchingNextPage ? "Loading…" : "Show older entries"}
        </Button>
      )}
    </div>
  );
}
