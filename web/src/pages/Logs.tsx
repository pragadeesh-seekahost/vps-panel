import { useQuery } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { CircleAlert, ListFilter, Pause, Play } from "lucide-react";
import { api, errorMessage, LogEntry } from "../api";
import {
  Alert,
  Badge,
  Button,
  Card,
  EmptyState,
  Meter,
  PageHeader,
  Row,
  SearchBox,
  SegmentBar,
  Select,
  TableScroll,
  Tone,
} from "../components/ui";

const PRIORITIES = [
  { id: "3", label: "Errors" },
  { id: "4", label: "Warnings and errors" },
  { id: "6", label: "Info and above" },
  { id: "7", label: "Everything" },
];

const SINCE = [
  { value: "15m", label: "Last 15 minutes" },
  { value: "1h", label: "Last hour" },
  { value: "24h", label: "Last 24 hours" },
  { value: "7d", label: "Last 7 days" },
  { value: "", label: "Any time" },
];

/** journald priorities: 0–3 are errors, 4 warnings, the rest information. */
function level(p: number): { tone: Tone; name: string } {
  if (p <= 3) return { tone: "red", name: "Error" };
  if (p === 4) return { tone: "amber", name: "Warning" };
  if (p === 7) return { tone: "grey", name: "Debug" };
  return { tone: "grey", name: "Info" };
}

const sourceOf = (e: LogEntry) => e.ident || e.unit.replace(/\.service$/, "");

function timeOf(e: LogEntry, withDate: boolean) {
  if (!e.time) return "";
  return new Date(e.time).toLocaleString(undefined, {
    ...(withDate ? { month: "short", day: "2-digit" } : {}),
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}

export default function Logs() {
  const sources = useQuery({ queryKey: ["log-sources"], queryFn: api.logSources });
  const [source, setSource] = useState("");
  const [priority, setPriority] = useState(6);
  const [since, setSince] = useState("1h");
  const [searchInput, setSearchInput] = useState("");
  const [search, setSearch] = useState("");
  const [live, setLive] = useState(false);
  const [entries, setEntries] = useState<LogEntry[]>([]);
  const signIns = source === "panel-auth";

  // Search once typing pauses, not on every key.
  useEffect(() => {
    const id = setTimeout(() => setSearch(searchInput.trim()), 400);
    return () => clearTimeout(id);
  }, [searchInput]);

  const q = useQuery({
    queryKey: ["logs", source, priority, since, search],
    queryFn: () => api.logs({ source, priority, since, search }),
  });

  useEffect(() => {
    if (q.data) setEntries(q.data.entries);
  }, [q.data]);

  useEffect(() => {
    if (!live || signIns) return;
    const id = setInterval(async () => {
      const last = entries[entries.length - 1];
      if (!last?.cursor) return;
      try {
        const res = await api.logs({ source, priority, since: "", search, after: last.cursor, limit: 200 });
        if (res.entries.length) setEntries((prev) => [...prev, ...res.entries].slice(-1000));
      } catch {
        // keep the last view; the next tick retries
      }
    }, 3000);
    return () => clearInterval(id);
  }, [live, entries, source, priority, search, signIns]);

  const newestFirst = useMemo(() => [...entries].reverse(), [entries]);
  const errors = newestFirst.filter((e) => e.priority <= 3);
  const warnings = entries.filter((e) => e.priority === 4).length;
  const bySource = useMemo(() => {
    const m = new Map<string, number>();
    for (const e of entries) m.set(sourceOf(e), (m.get(sourceOf(e)) ?? 0) + 1);
    return [...m.entries()].sort((a, b) => b[1] - a[1]).slice(0, 8);
  }, [entries]);
  const withDate = since !== "15m" && since !== "1h";

  return (
    <>
      <PageHeader
        title="Logs"
        actions={
          <Button variant={live ? "primary" : "secondary"} onClick={() => setLive(!live)} disabled={signIns}>
            {live ? <Pause size={16} aria-hidden /> : <Play size={16} aria-hidden />} {live ? "Live" : "Go live"}
          </Button>
        }
      />
      <SegmentBar
        label="Level"
        current={signIns ? "all" : String(priority)}
        onSelect={(id) => setPriority(Number(id))}
        items={signIns ? [{ id: "all", label: "Every sign-in event" }] : PRIORITIES}
        trailing={
          <SearchBox
            label="Search the logs"
            placeholder="Search, e.g. failed password"
            value={searchInput}
            onChange={setSearchInput}
            className="w-72"
          />
        }
      />

      <Row className="xl:grid-cols-12">
        <Card className="xl:col-span-8">
          <div className="flex flex-wrap items-center justify-between gap-3 pb-4">
            <div className="flex flex-wrap gap-2">
              <Select
                inline
                label="Source"
                value={source}
                onChange={setSource}
                options={(sources.data?.sources ?? [{ id: "", label: "All system logs" }]).map((s) => ({
                  value: s.id,
                  label: s.label,
                }))}
              />
              <Select inline label="Time" value={since} onChange={setSince} options={SINCE} disabled={signIns} />
            </div>
            {entries.length > 0 && (
              <span className="text-sm text-ink-faint">
                Newest first, {entries.length} line{entries.length === 1 ? "" : "s"}
              </span>
            )}
          </div>
          {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
          {q.isLoading && <p className="text-sm text-ink-muted">Loading logs…</p>}
          {q.data && entries.length === 0 && <EmptyState title="No log lines match these filters" />}
          {entries.length > 0 && (
            <TableScroll label="Log lines" bleed className="max-h-[70vh] overflow-y-auto border-t border-line">
              <table className="w-full">
                <tbody className="divide-y divide-line">
                  {newestFirst.map((e, i) => {
                    const lv = level(e.priority);
                    return (
                      <tr key={`${e.cursor}${i}`} className="align-top hover:bg-surface-muted">
                        <td className="whitespace-nowrap py-3 pl-6 pr-4 text-sm tabular-nums text-ink-faint">
                          {timeOf(e, withDate)}
                        </td>
                        <td className="whitespace-nowrap px-2 py-3">
                          <Badge tone={lv.tone}>{lv.name}</Badge>
                        </td>
                        <td className="whitespace-nowrap px-4 py-3 text-sm text-brand-strong">{sourceOf(e)}</td>
                        <td className="w-full whitespace-pre-wrap py-3 pl-2 pr-6 font-mono text-[13px] leading-[22px] text-ink [overflow-wrap:anywhere]">
                          {e.message}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </TableScroll>
          )}
        </Card>

        <div className="flex flex-col gap-6 xl:col-span-4">
          <Card
            wash={errors.length ? "warm" : undefined}
            title="Errors in these lines"
            icon={<CircleAlert />}
            actions={<Badge tone={errors.length ? "red" : "green"}>{errors.length || "None"}</Badge>}
          >
            {errors.length > 0 ? (
              <ul className="space-y-4">
                {errors.slice(0, 5).map((e, i) => (
                  <li key={`${e.cursor}${i}`} className="rounded-xl border-card border-edge bg-surface p-4">
                    <div className="flex items-center justify-between gap-3 text-sm">
                      <span className="font-medium text-brand-strong">{sourceOf(e)}</span>
                      <span className="tabular-nums text-ink-faint">{timeOf(e, withDate)}</span>
                    </div>
                    <p className="mt-1.5 line-clamp-4 text-sm text-ink [overflow-wrap:anywhere]">{e.message}</p>
                  </li>
                ))}
              </ul>
            ) : (
              <p className="text-sm text-ink-muted">No errors among the lines shown.</p>
            )}
            {(errors.length > 5 || warnings > 0) && (
              <p className="mt-4 text-sm text-ink-muted">
                {errors.length > 5 && `${errors.length - 5} more error${errors.length - 5 === 1 ? "" : "s"}. `}
                {warnings > 0 && `Also ${warnings} warning${warnings === 1 ? "" : "s"}.`}
              </p>
            )}
          </Card>
          {bySource.length > 0 && (
            <Card className="xl:flex-1" follow title="Lines by source" icon={<ListFilter />}>
              <ul className="space-y-3.5">
                {bySource.map(([src, n]) => (
                  <li key={src}>
                    <div className="flex items-center justify-between gap-3 text-sm">
                      <span className="truncate text-ink">{src}</span>
                      <span className="tabular-nums text-ink-muted">{n}</span>
                    </div>
                    <div className="mt-1.5">
                      <Meter value={(n / bySource[0]![1]) * 100} tone="brand" label={`${src} lines`} />
                    </div>
                  </li>
                ))}
              </ul>
            </Card>
          )}
        </div>
      </Row>
    </>
  );
}
