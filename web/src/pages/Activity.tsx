import { useInfiniteQuery, useQuery } from "@tanstack/react-query";
import { History, ShieldAlert, ShieldCheck, UsersRound } from "lucide-react";
import { api, errorMessage } from "../api";
import { Alert, Badge, Button, Card, Meter, PageHeader, Row, TableScroll, Td, Th } from "../components/ui";
import { describeAudit, formatDateTime } from "../format";

export default function Activity() {
  const verify = useQuery({ queryKey: ["audit-verify"], queryFn: api.auditVerify });
  const q = useInfiniteQuery({
    queryKey: ["audit"],
    queryFn: ({ pageParam }) => api.audit(pageParam),
    initialPageParam: 0,
    getNextPageParam: (last) => (last.entries.length === 50 ? last.entries[last.entries.length - 1]!.id : undefined),
  });
  const entries = q.data?.pages.flatMap((p) => p.entries) ?? [];
  const counts = new Map<string, number>();
  for (const e of entries) counts.set(e.actor || "unknown", (counts.get(e.actor || "unknown") ?? 0) + 1);
  const people = [...counts.entries()].sort((a, b) => b[1] - a[1]).slice(0, 10);
  const most = people[0]?.[1] ?? 1;
  const v = verify.data;

  return (
    <>
      <PageHeader title="Activity log" />
      <Row>
        <Card
          title="Every sign-in and change"
          icon={<History />}
          actions={entries.length > 0 && <span className="text-sm text-ink-faint">Newest first</span>}
        >
          {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
          {q.data && entries.length === 0 && <p className="text-sm text-ink-muted">Nothing has happened yet.</p>}
          {entries.length > 0 && (
            <TableScroll label="Activity log">
              <table className="w-full">
                <thead className="border-b border-line">
                  <tr>
                    <Th>When</Th>
                    <Th>Who</Th>
                    <Th>What</Th>
                    <Th right>From</Th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-line">
                  {entries.map((e) => (
                    <tr key={e.id}>
                      <Td className="whitespace-nowrap">{formatDateTime(e.time)}</Td>
                      <Td className="text-ink-muted [overflow-wrap:anywhere]">{e.actor}</Td>
                      <Td>
                        <span className="inline-flex flex-wrap items-center gap-2">
                          {describeAudit(e)}
                          {e.result === "failed" && (
                            <Badge tone="red">
                              Failed{e.details?.reason ? `: ${e.details.reason.replace(/_/g, " ")}` : ""}
                            </Badge>
                          )}
                        </span>
                      </Td>
                      <Td right className="whitespace-nowrap tabular-nums text-ink-muted">
                        {e.ip}
                      </Td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </TableScroll>
          )}
          {q.hasNextPage && (
            <div className="mt-4">
              <Button
                variant="secondary"
                size="sm"
                disabled={q.isFetchingNextPage}
                onClick={() => void q.fetchNextPage()}
              >
                {q.isFetchingNextPage ? "Loading…" : "Show older entries"}
              </Button>
            </div>
          )}
        </Card>
      </Row>
      <Row className="xl:grid-cols-12">
        {v && v.ok ? (
          <Card
            className="xl:col-span-5"
            follow
            wash="brand"
            title="Nothing changed or deleted"
            icon={<ShieldCheck />}
            bodyClass="flex flex-col"
          >
            <div className="text-xl font-medium tabular-nums">
              {v.entries.toLocaleString()} entr{v.entries === 1 ? "y" : "ies"}
            </div>
            <p className="mt-1 text-sm text-ink-muted">
              Each entry is chained to the one before it, so edits or deletions are detected.
            </p>
            <div className="mt-auto pt-4">
              <Badge tone="green" dot>
                Chain intact
              </Badge>
            </div>
          </Card>
        ) : (
          <Card
            className="xl:col-span-5"
            follow
            wash={v ? "warm" : undefined}
            title={v ? "The log was changed" : "Checking the log"}
            icon={<ShieldAlert />}
            bodyClass="flex flex-col"
          >
            {verify.isError && <Alert>{errorMessage(verify.error)}</Alert>}
            {v && (
              <>
                <div className="text-xl font-medium tabular-nums">Entry #{v.broken_at}</div>
                <p className="mt-1 text-sm text-ink-muted">
                  The chain breaks here: an entry was edited or deleted outside the panel.
                </p>
                <div className="mt-auto pt-4">
                  <Badge tone="red" dot>
                    Chain broken
                  </Badge>
                </div>
              </>
            )}
          </Card>
        )}
        <Card className="xl:col-span-7" title="Who did what" icon={<UsersRound />}>
          {people.length === 0 ? (
            <p className="text-sm text-ink-muted">Nothing yet.</p>
          ) : (
            <ul className="grid grid-cols-1 gap-x-8 gap-y-4 md:grid-cols-2">
              {people.map(([who, n]) => (
                <li key={who}>
                  <div className="mb-1.5 flex items-center justify-between gap-3 text-sm">
                    <span className="truncate">{who}</span>
                    <span className="tabular-nums text-ink-muted">{n}</span>
                  </div>
                  <Meter value={(n / most) * 100} tone={who === "unknown" ? "red" : "brand"} label={`${who} entries`} />
                </li>
              ))}
            </ul>
          )}
          {q.hasNextPage && <p className="mt-4 text-xs text-ink-faint">Counted over the entries shown above.</p>}
        </Card>
      </Row>
    </>
  );
}
