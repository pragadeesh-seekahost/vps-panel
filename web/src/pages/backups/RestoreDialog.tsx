import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { ChevronRight, File, Folder, Link2 } from "lucide-react";
import { api, BackupSnapshot, errorMessage, Job } from "../../api";
import { Alert, Button, Checkbox, Modal } from "../../components/ui";
import { formatBytes, formatDateTime } from "../../format";

type Mode = "all" | "files" | "dbs" | "pick";

const modes: { id: Mode; title: string; detail: string }[] = [
  { id: "all", title: "Everything", detail: "Website files and databases, as they were." },
  { id: "files", title: "Website files only", detail: "The whole public folder; databases stay as they are." },
  { id: "dbs", title: "Databases only", detail: "Files stay as they are." },
  { id: "pick", title: "Chosen files and folders", detail: "Put back only what you pick; everything else stays." },
];

/** RestoreDialog restores a site from one of its snapshots. */
export default function RestoreDialog({
  siteId,
  destinationId,
  snapshot,
  onClose,
  onStarted,
}: {
  siteId: number;
  destinationId: number;
  snapshot: BackupSnapshot;
  onClose: () => void;
  onStarted: (job: Job) => void;
}) {
  const [mode, setMode] = useState<Mode>("all");
  const [path, setPath] = useState("");
  const [picked, setPicked] = useState<string[]>([]);
  const [dbs, setDBs] = useState<string[] | undefined>();
  const [confirmed, setConfirmed] = useState(false);
  const root = useQuery({
    queryKey: ["backup-browse", siteId, destinationId, snapshot.id, ""],
    queryFn: () => api.siteBackupBrowse(siteId, destinationId, snapshot.id, ""),
  });
  const dir = useQuery({
    queryKey: ["backup-browse", siteId, destinationId, snapshot.id, path],
    queryFn: () => api.siteBackupBrowse(siteId, destinationId, snapshot.id, path),
    enabled: mode === "pick",
  });
  const allDBs = root.data?.databases ?? [];
  const chosenDBs = dbs ?? allDBs;
  const wantDBs = mode === "all" || mode === "dbs";
  const restore = useMutation({
    mutationFn: () =>
      api.siteBackupRestore(siteId, {
        destination_id: destinationId,
        snapshot: snapshot.id,
        files: mode !== "dbs",
        paths: mode === "pick" ? picked : [],
        dbs: wantDBs ? chosenDBs : [],
      }),
    onSuccess: (r) => onStarted(r.job),
  });
  const nothing = (mode === "pick" && picked.length === 0) || (mode === "dbs" && chosenDBs.length === 0);
  const replacesAll = mode === "all" || mode === "files";
  const toggle = (p: string) => setPicked((cur) => (cur.includes(p) ? cur.filter((x) => x !== p) : [...cur, p]));
  const crumbs = path ? path.split("/") : [];

  return (
    <Modal
      title="Restore from this backup"
      description={`${snapshot.site ?? "Site"} · ${formatDateTime(snapshot.time)}`}
      onClose={onClose}
      wide
    >
      <div className="space-y-5">
        <div role="radiogroup" aria-label="What to restore" className="grid gap-2 sm:grid-cols-2">
          {modes.map((m) => {
            const disabled = m.id === "dbs" && root.isSuccess && allDBs.length === 0;
            return (
              <button
                key={m.id}
                type="button"
                role="radio"
                aria-checked={mode === m.id}
                disabled={disabled}
                onClick={() => {
                  setMode(m.id);
                  setConfirmed(false);
                }}
                className={`rounded-control border p-3 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-40 ${
                  mode === m.id
                    ? "border-accent/50 bg-accent/10"
                    : "border-line bg-surface-sunken hover:border-line-strong"
                }`}
              >
                <div className="text-sm font-medium">{m.title}</div>
                <div className="mt-0.5 text-xs text-ink-muted">{m.detail}</div>
              </button>
            );
          })}
        </div>

        {root.isError && <Alert>{errorMessage(root.error)}</Alert>}

        {wantDBs && root.isSuccess && (
          <div className="space-y-2">
            <div className="text-sm font-medium">Databases</div>
            {allDBs.length === 0 ? (
              <p className="text-sm text-ink-muted">This backup has no databases.</p>
            ) : (
              allDBs.map((d) => (
                <Checkbox
                  key={d}
                  label={d.startsWith("pg:") ? `${d.slice(3)} (PostgreSQL)` : d}
                  checked={chosenDBs.includes(d)}
                  onChange={(v) => setDBs(v ? [...chosenDBs, d] : chosenDBs.filter((x) => x !== d))}
                />
              ))
            )}
          </div>
        )}

        {mode === "pick" && (
          <div className="space-y-2">
            <nav aria-label="Folder" className="flex flex-wrap items-center gap-1 text-sm">
              <button type="button" className="text-accent-strong hover:underline" onClick={() => setPath("")}>
                public
              </button>
              {crumbs.map((c, i) => (
                <span key={i} className="flex items-center gap-1">
                  <ChevronRight size={14} className="text-ink-faint" aria-hidden />
                  <button
                    type="button"
                    className="text-accent-strong hover:underline"
                    onClick={() => setPath(crumbs.slice(0, i + 1).join("/"))}
                  >
                    {c}
                  </button>
                </span>
              ))}
            </nav>
            <div className="max-h-72 overflow-auto rounded-control border border-line">
              {dir.isLoading && <p className="p-4 text-sm text-ink-muted">Reading the backup…</p>}
              {dir.isError && (
                <div className="p-3">
                  <Alert>{errorMessage(dir.error)}</Alert>
                </div>
              )}
              {dir.data && dir.data.entries.length === 0 && (
                <p className="p-4 text-sm text-ink-muted">This folder was empty.</p>
              )}
              <ul>
                {dir.data?.entries.map((e) => {
                  const full = path ? `${path}/${e.name}` : e.name;
                  return (
                    <li
                      key={e.name}
                      className="flex items-center gap-3 border-t border-line px-3 py-2 text-sm first:border-t-0"
                    >
                      <input
                        type="checkbox"
                        className="h-4 w-4 accent-accent"
                        aria-label={`Restore ${full}`}
                        checked={picked.includes(full)}
                        onChange={() => toggle(full)}
                      />
                      {e.type === "dir" ? (
                        <button
                          type="button"
                          className="flex min-w-0 flex-1 items-center gap-2 text-left hover:text-accent-strong"
                          onClick={() => setPath(full)}
                        >
                          <Folder size={16} className="shrink-0 text-accent-strong" aria-hidden />
                          <span className="truncate">{e.name}</span>
                        </button>
                      ) : (
                        <span className="flex min-w-0 flex-1 items-center gap-2">
                          {e.type === "symlink" ? (
                            <Link2 size={16} className="shrink-0 text-ink-faint" aria-hidden />
                          ) : (
                            <File size={16} className="shrink-0 text-ink-faint" aria-hidden />
                          )}
                          <span className="truncate">{e.name}</span>
                        </span>
                      )}
                      <span className="shrink-0 text-xs text-ink-faint">
                        {e.type === "dir" ? "" : formatBytes(e.size)}
                      </span>
                    </li>
                  );
                })}
              </ul>
            </div>
            {picked.length > 0 && (
              <p className="text-xs text-ink-muted">
                {picked.length} selected: {picked.slice(0, 4).join(", ")}
                {picked.length > 4 ? ` and ${picked.length - 4} more` : ""}
              </p>
            )}
          </div>
        )}

        <Alert tone={replacesAll ? "warning" : "info"}>
          {replacesAll
            ? "The website's files are replaced by the backup: files added or changed since then are removed. "
            : mode === "pick"
              ? "Chosen items replace what is there now; the rest of the site is untouched. "
              : "The chosen databases are replaced by the backup: changes made since then are lost. "}
          A safety backup of the site as it is now is taken first, so you can undo this.
        </Alert>
        {replacesAll && (
          <Checkbox
            label="I understand that newer files and changes will be replaced"
            checked={confirmed}
            onChange={setConfirmed}
          />
        )}
        {restore.isError && <Alert>{errorMessage(restore.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="secondary" onClick={onClose}>
            Cancel
          </Button>
          <Button
            disabled={restore.isPending || nothing || !root.isSuccess || (replacesAll && !confirmed)}
            onClick={() => restore.mutate()}
          >
            {restore.isPending ? "Starting…" : "Restore"}
          </Button>
        </div>
      </div>
    </Modal>
  );
}
