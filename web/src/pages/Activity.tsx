import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, AuditEntry, errorMessage } from "../api";
import { Alert, Badge, Button, Card } from "../components/ui";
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
  "update.check": "Checked for updates",
  "update.policy": "Changed update settings",
  "update.apply": "Started an update",
  "alert.rule_update": "Changed an alert rule",
  "alert.channel_add": "Added a notification channel",
  "alert.channel_delete": "Deleted a notification channel",
  "alert.channel_test": "Sent a test notification",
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
    <Card
      title="Every sign-in and change made through the panel"
      info="Each entry is chained to the one before it, so edits or deletions are detected."
      actions={
        verify.data &&
        (verify.data.ok ? (
          <Badge tone="good">Log intact · {verify.data.entries} entries checked</Badge>
        ) : (
          <Badge tone="bad">Tampering detected at entry #{verify.data.broken_at}</Badge>
        ))
      }
    >
      {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
      <div className="overflow-x-auto rounded-control border border-line">
        <table className="w-full text-left text-sm">
          <thead className="bg-surface-sunken text-xs font-medium text-ink-muted">
            <tr>
              <th className="px-4 py-3 font-medium">When</th>
              <th className="px-4 py-3 font-medium">What</th>
              <th className="px-4 py-3 font-medium">Who</th>
              <th className="px-4 py-3 font-medium">From</th>
            </tr>
          </thead>
          <tbody>
            {entries.map((e) => (
              <tr key={e.id} className="border-t border-line">
                <td className="whitespace-nowrap px-4 py-3 text-ink-muted">{formatDateTime(e.time)}</td>
                <td className="px-4 py-3">
                  <span className={e.result === "failed" ? "text-bad" : ""}>{describe(e)}</span>
                  {e.result === "failed" && e.details?.reason && (
                    <span className="ml-2 text-xs text-ink-faint">({e.details.reason.replace(/_/g, " ")})</span>
                  )}
                </td>
                <td className="px-4 py-3">{e.actor}</td>
                <td className="px-4 py-3 font-mono text-xs text-ink-muted">{e.ip}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {q.hasNextPage && (
        <Button
          variant="secondary"
          className="mt-4"
          disabled={q.isFetchingNextPage}
          onClick={() => void q.fetchNextPage()}
        >
          {q.isFetchingNextPage ? "Loading…" : "Show older entries"}
        </Button>
      )}
    </Card>
  );
}
