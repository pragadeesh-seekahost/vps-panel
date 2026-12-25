import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { Mail } from "lucide-react";
import { api, errorMessage, MailEmail, MailEmailStatus, MailLog, MailStatus } from "../../api";
import { Alert, Badge, Button, Card, Row, SegmentBar, TableScroll, Td, Th, Tone } from "../../components/ui";
import { navigate } from "../../router";
import { formatDateTime } from "../../format";

const statusLook: Record<MailEmailStatus, { text: string; tone: Tone }> = {
  sent: { text: "Sent", tone: "green" },
  waiting: { text: "Waiting", tone: "amber" },
  failed: { text: "Failed", tone: "red" },
};

const shownRows = 200;

/** The time alone for today, the date and time before that. */
export function when(iso: string): string {
  const d = new Date(iso);
  return d.toDateString() === new Date().toDateString()
    ? d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
    : formatDateTime(iso);
}

function From({ e }: { e: MailEmail }) {
  if (e.source === "site" && e.site_id) {
    return (
      <button type="button" className="text-left hover:underline" onClick={() => navigate(`/sites/${e.site_id}`)}>
        {e.site}
      </button>
    );
  }
  return <span className="text-ink-muted">{e.source === "test" ? "Test email" : "This server"}</span>;
}

export function Today({ status, log }: { status: MailStatus; log?: MailLog }) {
  const day = log?.day;
  const settings = status.settings!;
  return (
    <Row className="xl:grid-cols-12">
      <Card
        className="xl:col-span-8"
        title="Last 24 hours"
        icon={<Mail />}
        actions={
          status.server.running ? (
            <Badge tone="green" dot>
              On
            </Badge>
          ) : (
            <Badge tone="red" dot>
              Not running
            </Badge>
          )
        }
      >
        <dl className="grid grid-cols-1 gap-6 sm:grid-cols-3">
          {(
            [
              ["Sent", day?.sent, ""],
              ["Waiting to retry", day?.waiting, "text-amber"],
              ["Failed", day?.failed, "text-red"],
            ] as const
          ).map(([k, v, c]) => (
            <div key={k}>
              <dt className="text-sm text-ink-muted">{k}</dt>
              <dd className={`mt-1 text-xl font-medium tabular-nums ${v ? c : ""}`}>{v ?? "–"}</dd>
            </div>
          ))}
        </dl>
        <p className="mt-6 text-sm text-ink-muted">
          Sending through <span className="font-medium text-ink">{settings.host}</span> from{" "}
          <span className="font-medium text-ink">{settings.from}</span>.
        </p>
      </Card>
      <Card className="xl:col-span-4" title="By website">
        {log && log.by_site.length === 0 && (
          <p className="text-sm text-ink-muted">No website has sent an email in the last 24 hours.</p>
        )}
        <ul className="divide-y divide-line">
          {log?.by_site.map((s) => (
            <li key={s.site_id} className="flex items-center justify-between gap-4 py-3 text-sm">
              <span className="truncate">{s.site}</span>
              <span className="font-medium tabular-nums">{s.sent + s.waiting + s.failed}</span>
            </li>
          ))}
        </ul>
      </Card>
    </Row>
  );
}

export function Recent({ status, log, onRetried }: { status: MailStatus; log?: MailLog; onRetried: () => void }) {
  const [filter, setFilter] = useState<"all" | MailEmailStatus>("all");
  const retry = useMutation({ mutationFn: api.mailRetry, onSuccess: onRetried });
  const emails = log?.emails ?? [];
  const count = (s: MailEmailStatus) => emails.filter((e) => e.status === s).length;
  const shown = emails.filter((e) => filter === "all" || e.status === filter);
  return (
    <Row>
      <Card
        title="Recent emails"
        actions={
          status.server.waiting > 0 && (
            <Button size="sm" variant="secondary" disabled={retry.isPending} onClick={() => retry.mutate()}>
              Retry waiting emails now
            </Button>
          )
        }
      >
        {retry.isError && <Alert>{errorMessage(retry.error)}</Alert>}
        <SegmentBar
          label="Filter"
          current={filter}
          onSelect={(id) => setFilter(id as typeof filter)}
          items={[
            { id: "all", label: "All", count: emails.length },
            { id: "sent", label: "Sent", count: count("sent") },
            { id: "waiting", label: "Waiting", count: count("waiting"), tone: "amber" },
            { id: "failed", label: "Failed", count: count("failed"), tone: "red" },
          ]}
        />
        {log && shown.length === 0 ? (
          <p className="mt-5 text-sm text-ink-muted">No emails in the last 7 days.</p>
        ) : (
          <TableScroll label="Recent emails" className="mt-5">
            <table className="w-full">
              <thead>
                <tr>
                  <Th>Time</Th>
                  <Th>Website</Th>
                  <Th>To</Th>
                  <Th>Subject</Th>
                  <Th>Status</Th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line">
                {shown.slice(0, shownRows).map((e, i) => (
                  <tr key={`${e.time}-${e.to}-${i}`} className="align-top">
                    <Td className="whitespace-nowrap tabular-nums text-ink-muted">{when(e.time)}</Td>
                    <Td className="whitespace-nowrap">
                      <From e={e} />
                    </Td>
                    <Td className="whitespace-nowrap">{e.to}</Td>
                    <Td className="max-w-[280px] truncate">{e.subject || <span className="text-ink-faint">–</span>}</Td>
                    <Td>
                      <Badge tone={statusLook[e.status].tone}>{statusLook[e.status].text}</Badge>
                      {e.reason && (
                        <div className="mt-1.5 max-w-[320px] whitespace-normal text-xs text-ink-muted" title={e.detail}>
                          {e.reason}
                        </div>
                      )}
                    </Td>
                  </tr>
                ))}
              </tbody>
            </table>
          </TableScroll>
        )}
        {shown.length > shownRows && (
          <p className="mt-4 text-sm text-ink-muted">
            Showing the newest {shownRows} of {shown.length}.
          </p>
        )}
      </Card>
    </Row>
  );
}
