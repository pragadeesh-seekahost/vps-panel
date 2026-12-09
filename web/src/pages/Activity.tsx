import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { api, AuditEntry, errorMessage } from "../api";
import { Alert, Badge, Button, Card, TableScroll } from "../components/ui";
import { formatDateTime } from "../format";

function describe(e: AuditEntry): string {
  if (e.action.startsWith("service.")) return `${e.action.slice(8)[0]!.toUpperCase()}${e.action.slice(9)} ${e.target}`;
  if (e.action === "auth.login" && e.result === "failed") return `Failed sign-in${e.target ? ` as ${e.target}` : ""}`;
  if (e.action === "panel.claim_code" && e.result === "failed") return "Wrong claim code entered";
  return e.label ?? e.action;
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
      <TableScroll label="Activity log" className="rounded-control border border-line">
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
                  <span className={e.result === "failed" ? "text-bad-ink" : ""}>{describe(e)}</span>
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
      </TableScroll>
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
