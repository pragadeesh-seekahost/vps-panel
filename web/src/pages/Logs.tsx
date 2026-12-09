import { useQuery } from "@tanstack/react-query";
import { FormEvent, useEffect, useRef, useState } from "react";
import { Pause, Play, Search } from "lucide-react";
import { api, errorMessage, LogEntry } from "../api";
import { Alert, Button, Card, TableScroll } from "../components/ui";

const PRIORITIES = [
  { value: 3, label: "Errors" },
  { value: 4, label: "Warnings and errors" },
  { value: 6, label: "Info and above" },
  { value: 7, label: "Everything (debug)" },
];

const SINCE = [
  { value: "15m", label: "Last 15 minutes" },
  { value: "1h", label: "Last hour" },
  { value: "24h", label: "Last 24 hours" },
  { value: "7d", label: "Last 7 days" },
  { value: "", label: "Any time" },
];

function levelTone(p: number) {
  if (p <= 3) return "text-bad-ink";
  if (p === 4) return "text-warn-ink";
  return "text-ink-muted";
}

function levelName(p: number) {
  return ["emerg", "alert", "crit", "error", "warn", "notice", "info", "debug"][p] ?? "info";
}

const selectClass =
  "h-10 rounded-control border border-line bg-surface-sunken px-3 text-sm text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30";

export default function Logs() {
  const sources = useQuery({ queryKey: ["log-sources"], queryFn: api.logSources });
  const [source, setSource] = useState("");
  const [priority, setPriority] = useState(6);
  const [since, setSince] = useState("1h");
  const [searchInput, setSearchInput] = useState("");
  const [search, setSearch] = useState("");
  const [live, setLive] = useState(false);
  const [entries, setEntries] = useState<LogEntry[]>([]);
  const bottom = useRef<HTMLDivElement>(null);

  const q = useQuery({
    queryKey: ["logs", source, priority, since, search],
    queryFn: () => api.logs({ source, priority, since, search }),
  });

  useEffect(() => {
    if (q.data) setEntries(q.data.entries);
  }, [q.data]);

  useEffect(() => {
    if (!live || source === "panel-auth") return;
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
  }, [live, entries, source, priority, search]);

  useEffect(() => {
    if (live) bottom.current?.scrollIntoView({ block: "nearest" });
  }, [entries, live]);

  const submit = (e: FormEvent) => {
    e.preventDefault();
    setSearch(searchInput.trim());
  };

  return (
    <Card padded={false}>
      <form onSubmit={submit} className="flex flex-wrap items-end gap-3 border-b border-line p-5">
        <label className="space-y-1.5">
          <span className="block text-xs font-medium text-ink-muted">Source</span>
          <select className={selectClass} value={source} onChange={(e) => setSource(e.target.value)}>
            {sources.data?.sources.map((s) => (
              <option key={s.id} value={s.id}>
                {s.label}
              </option>
            ))}
          </select>
        </label>
        <label className="space-y-1.5">
          <span className="block text-xs font-medium text-ink-muted">Level</span>
          <select
            className={selectClass}
            value={priority}
            onChange={(e) => setPriority(Number(e.target.value))}
            disabled={source === "panel-auth"}
          >
            {PRIORITIES.map((p) => (
              <option key={p.value} value={p.value}>
                {p.label}
              </option>
            ))}
          </select>
        </label>
        <label className="space-y-1.5">
          <span className="block text-xs font-medium text-ink-muted">Time</span>
          <select
            className={selectClass}
            value={since}
            onChange={(e) => setSince(e.target.value)}
            disabled={source === "panel-auth"}
          >
            {SINCE.map((s) => (
              <option key={s.value} value={s.value}>
                {s.label}
              </option>
            ))}
          </select>
        </label>
        <label className="min-w-[220px] flex-1 space-y-1.5">
          <span className="block text-xs font-medium text-ink-muted">Search</span>
          <div className="flex gap-2">
            <input
              className={`${selectClass} w-full`}
              placeholder="e.g. failed password"
              value={searchInput}
              maxLength={100}
              onChange={(e) => setSearchInput(e.target.value)}
            />
            <Button type="submit" variant="secondary" aria-label="Search">
              <Search size={16} aria-hidden />
            </Button>
          </div>
        </label>
        <Button
          variant={live ? "primary" : "secondary"}
          onClick={() => setLive(!live)}
          disabled={source === "panel-auth"}
        >
          {live ? <Pause size={16} aria-hidden /> : <Play size={16} aria-hidden />} {live ? "Live" : "Go live"}
        </Button>
      </form>
      <div className="p-5">
        {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
        {q.isLoading && <p className="text-sm text-ink-muted">Loading logs…</p>}
        {q.data && entries.length === 0 && <p className="text-sm text-ink-muted">No log lines match these filters.</p>}
        {entries.length > 0 && (
          <TableScroll
            label="Log lines"
            className="max-h-[65vh] overflow-y-auto rounded-control border border-line bg-surface-sunken font-mono text-xs leading-relaxed"
          >
            <table className="w-full">
              <tbody>
                {entries.map((e, i) => (
                  <tr key={`${e.cursor}${i}`} className="align-top hover:bg-surface-raised">
                    <td className="whitespace-nowrap px-3 py-1 text-ink-faint">
                      {e.time
                        ? new Date(e.time).toLocaleString(undefined, {
                            month: "short",
                            day: "2-digit",
                            hour: "2-digit",
                            minute: "2-digit",
                            second: "2-digit",
                          })
                        : ""}
                    </td>
                    <td className={`whitespace-nowrap px-2 py-1 ${levelTone(e.priority)}`}>{levelName(e.priority)}</td>
                    <td className="whitespace-nowrap px-2 py-1 text-accent-strong">
                      {e.ident || e.unit.replace(/\.service$/, "")}
                    </td>
                    <td className="w-full whitespace-pre-wrap break-all px-3 py-1 text-ink">{e.message}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            <div ref={bottom} />
          </TableScroll>
        )}
        <p className="mt-3 text-xs text-ink-faint">
          Showing the newest {entries.length} lines. Logs come from the server's system journal; only owners and admins
          can see them.
        </p>
      </div>
    </Card>
  );
}
