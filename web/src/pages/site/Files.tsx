import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type DragEvent, useCallback, useRef, useState } from "react";
import {
  Archive,
  Copy,
  Download,
  FilePlus,
  Folder,
  FolderInput,
  FolderPlus,
  Lock,
  PackageOpen,
  Pencil,
  RefreshCw,
  Trash2,
  Upload,
} from "lucide-react";
import { api, ApiError, errorMessage, type FileEntry, type Site } from "../../api";
import { Alert, Button, EmptyState, Modal } from "../../components/ui";
import { formatBytes } from "../../format";
import { useCanEdit } from "../../session";
import { Breadcrumbs } from "./files/Breadcrumbs";
import { EditorDialog } from "./files/EditorDialog";
import { PermissionsDialog } from "./files/PermissionsDialog";
import { PromptDialog } from "./files/PromptDialog";
import { MenuItem, RowMenu } from "./files/RowMenu";
import { type UploadItem, UploadQueue } from "./files/UploadQueue";
import { baseOf, fileIcon, formatMtime, isArchive, isProbablyText, join, parentOf, permString } from "./files/paths";

type Dialog =
  | { kind: "mkdir" }
  | { kind: "newfile" }
  | { kind: "rename"; entry: FileEntry }
  | { kind: "move"; paths: string[]; copy: boolean }
  | { kind: "compress"; paths: string[] }
  | { kind: "extract"; entry: FileEntry }
  | { kind: "chmod"; entry: FileEntry }
  | { kind: "delete"; paths: string[] }
  | { kind: "edit"; path: string };

export default function Files({ site }: { site: Site }) {
  const qc = useQueryClient();
  const canEdit = useCanEdit();
  const [cwd, setCwd] = useState("public");
  const [selected, setSelected] = useState<Set<string>>(new Set());
  const [dialog, setDialog] = useState<Dialog>();
  const [uploads, setUploads] = useState<UploadItem[]>([]);
  const [dragging, setDragging] = useState(false);
  const [error, setError] = useState<string>();
  const input = useRef<HTMLInputElement>(null);
  const nextId = useRef(1);

  const q = useQuery({
    queryKey: ["files", site.id, cwd],
    queryFn: () => api.files(site.id, cwd),
  });
  const refresh = () => void qc.invalidateQueries({ queryKey: ["files", site.id] });
  const navigate = (p: string) => {
    setCwd(p);
    setSelected(new Set());
    setError(undefined);
  };

  const op = async (b: Parameters<typeof api.fileOp>[1]) => {
    const r = await api.fileOp(site.id, b);
    refresh();
    return r;
  };

  const runUpload = useCallback(
    async (item: UploadItem, overwrite: boolean) => {
      const patch = (p: Partial<UploadItem>) =>
        setUploads((list) => list.map((x) => (x.id === item.id ? { ...x, ...p } : x)));
      patch({ state: "uploading", progress: 0, error: undefined });
      try {
        await api.uploadFile(site.id, join(item.dir, item.name), item.file, overwrite, (f) => patch({ progress: f }));
        patch({ state: "done", progress: 1 });
        void qc.invalidateQueries({ queryKey: ["files", site.id, item.dir] });
      } catch (e) {
        if (e instanceof ApiError && e.status === 409) patch({ state: "exists" });
        else if (e instanceof ApiError && e.code === "malware") patch({ state: "blocked", error: e.message });
        else patch({ state: "error", error: errorMessage(e) });
      }
    },
    [site.id, qc],
  );

  const addUploads = async (files: FileList | File[]) => {
    const items: UploadItem[] = Array.from(files).map((f) => ({
      id: nextId.current++,
      name: f.name,
      size: f.size,
      progress: 0,
      state: "queued",
      file: f,
      dir: cwd,
    }));
    setUploads((list) => [...list.filter((x) => x.state !== "done"), ...items]);
    for (const item of items) await runUpload(item, false); // one at a time keeps the connection steady
  };

  const onDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    if (e.dataTransfer.files.length) void addUploads(e.dataTransfer.files);
  };

  const open = (e: FileEntry) => {
    const p = join(cwd, e.name);
    if (e.type === "dir") navigate(p);
    else if (canEdit && e.type === "file" && isProbablyText(e) && e.size <= 2 * 1024 * 1024)
      setDialog({ kind: "edit", path: p });
    else if (e.type === "file") window.location.href = api.fileDownloadURL(site.id, p);
  };

  const entries = q.data?.entries ?? [];
  const allSelected = entries.length > 0 && entries.every((e) => selected.has(e.name));
  const toggle = (name: string) => {
    const s = new Set(selected);
    if (s.has(name)) s.delete(name);
    else s.add(name);
    setSelected(s);
  };
  const selPaths = [...selected].map((n) => join(cwd, n));
  const close = () => setDialog(undefined);
  const tryOp = (fn: () => Promise<unknown>) => {
    setError(undefined);
    fn().catch((e) => setError(errorMessage(e)));
  };

  return (
    <div
      className={`relative rounded-card border bg-surface shadow-card transition-colors ${dragging ? "border-accent" : "border-line"}`}
      onDragOver={(e) => {
        e.preventDefault();
        if (canEdit) setDragging(true);
      }}
      onDragLeave={(e) => e.currentTarget === e.target && setDragging(false)}
      onDrop={onDrop}
    >
      <div className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-5 py-4">
        <Breadcrumbs path={cwd} onNavigate={navigate} />
        <div className="flex flex-wrap items-center gap-2">
          <input
            ref={input}
            type="file"
            multiple
            className="hidden"
            onChange={(e) => {
              if (e.target.files?.length) void addUploads(e.target.files);
              e.target.value = "";
            }}
          />
          {canEdit && (
            <>
              <Button size="sm" onClick={() => input.current?.click()}>
                <Upload size={14} aria-hidden /> Upload
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "mkdir" })}>
                <FolderPlus size={14} aria-hidden /> Folder
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "newfile" })}>
                <FilePlus size={14} aria-hidden /> File
              </Button>
            </>
          )}
          <Button size="sm" variant="ghost" aria-label="Refresh" title="Refresh" onClick={refresh}>
            <RefreshCw size={14} className={q.isFetching ? "animate-spin" : ""} aria-hidden />
          </Button>
        </div>
      </div>

      {selected.size > 0 && (
        <div className="flex flex-wrap items-center gap-2 border-b border-line bg-accent/5 px-5 py-2.5 text-sm">
          <span className="mr-2 font-medium">{selected.size} selected</span>
          <a
            href={api.zipDownloadURL(site.id, selPaths)}
            className="inline-flex h-8 items-center gap-2 rounded-control border border-line bg-surface-raised px-3 text-xs font-medium hover:border-line-strong"
          >
            <Download size={14} aria-hidden /> Download zip
          </a>
          {canEdit && (
            <>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setDialog({ kind: "move", paths: selPaths, copy: false })}
              >
                <FolderInput size={14} aria-hidden /> Move
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setDialog({ kind: "move", paths: selPaths, copy: true })}
              >
                <Copy size={14} aria-hidden /> Copy
              </Button>
              <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "compress", paths: selPaths })}>
                <Archive size={14} aria-hidden /> Compress
              </Button>
              <Button size="sm" variant="danger" onClick={() => setDialog({ kind: "delete", paths: selPaths })}>
                <Trash2 size={14} aria-hidden /> Delete
              </Button>
            </>
          )}
          <button
            type="button"
            className="ml-auto text-xs text-ink-muted hover:text-ink"
            onClick={() => setSelected(new Set())}
          >
            Clear selection
          </button>
        </div>
      )}

      <div className="space-y-3 px-5 pt-4">
        {error && <Alert>{error}</Alert>}
        {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
        {q.data?.truncated && (
          <Alert tone="warning">This folder has more items than can be shown. Use SFTP to manage it.</Alert>
        )}
        <UploadQueue
          items={uploads}
          onRetry={(i) => void runUpload(i, false)}
          onReplace={(i) => void runUpload(i, true)}
          onClear={() => setUploads([])}
        />
      </div>

      <div className="overflow-x-auto px-2 pb-3 pt-2">
        <table className="w-full min-w-[640px] text-sm">
          <thead>
            <tr className="text-left text-xs text-ink-muted">
              <th className="w-10 px-3 py-2">
                <input
                  type="checkbox"
                  aria-label="Select all"
                  className="h-4 w-4 accent-accent"
                  checked={allSelected}
                  onChange={() => setSelected(allSelected ? new Set() : new Set(entries.map((e) => e.name)))}
                />
              </th>
              <th className="px-3 py-2 font-medium">Name</th>
              <th className="px-3 py-2 text-right font-medium">Size</th>
              <th className="px-3 py-2 font-medium">Modified</th>
              <th className="px-3 py-2 font-medium">Permissions</th>
              <th className="w-12 px-3 py-2" />
            </tr>
          </thead>
          <tbody>
            {cwd && (
              <tr
                className="cursor-pointer rounded-control hover:bg-surface-raised/50"
                onClick={() => navigate(parentOf(cwd))}
              >
                <td className="px-3 py-2" />
                <td className="px-3 py-2 text-ink-muted" colSpan={5}>
                  <span className="inline-flex items-center gap-2">
                    <Folder size={17} className="text-ink-faint" aria-hidden /> ..
                  </span>
                </td>
              </tr>
            )}
            {entries.map((e) => {
              const p = join(cwd, e.name);
              const sel = selected.has(e.name);
              return (
                <tr
                  key={e.name}
                  className={`group cursor-default border-t border-line/60 ${sel ? "bg-accent/10" : "hover:bg-surface-raised/50"}`}
                  onDoubleClick={() => open(e)}
                >
                  <td className="px-3 py-2">
                    <input
                      type="checkbox"
                      aria-label={`Select ${e.name}`}
                      className="h-4 w-4 accent-accent"
                      checked={sel}
                      onChange={() => toggle(e.name)}
                    />
                  </td>
                  <td className="max-w-0 px-3 py-2">
                    <button
                      type="button"
                      onClick={() => open(e)}
                      className="flex min-w-0 max-w-full items-center gap-2.5 text-left hover:text-accent-strong"
                    >
                      <span className="shrink-0 text-ink-muted">{fileIcon(e)}</span>
                      <span className="truncate">{e.name}</span>
                      {e.type === "symlink" && <span className="truncate text-xs text-ink-faint">→ {e.target}</span>}
                    </button>
                  </td>
                  <td className="whitespace-nowrap px-3 py-2 text-right tabular-nums text-ink-muted">
                    {e.type === "file" ? formatBytes(e.size) : "—"}
                  </td>
                  <td className="whitespace-nowrap px-3 py-2 text-ink-muted">{formatMtime(e.mtime)}</td>
                  <td className="whitespace-nowrap px-3 py-2">
                    <button
                      type="button"
                      className="font-mono text-xs text-ink-muted hover:text-ink"
                      title={e.mode}
                      onClick={() => canEdit && e.type !== "symlink" && setDialog({ kind: "chmod", entry: e })}
                    >
                      {permString(e.mode, e.type === "dir")}
                    </button>
                  </td>
                  <td className="px-3 py-1 text-right">
                    <RowMenu>
                      {canEdit && e.type === "file" && isProbablyText(e) && (
                        <MenuItem
                          icon={<Pencil size={15} aria-hidden />}
                          label="Edit"
                          onClick={() => setDialog({ kind: "edit", path: p })}
                        />
                      )}
                      {e.type === "file" && (
                        <MenuItem
                          icon={<Download size={15} aria-hidden />}
                          label="Download"
                          onClick={() => (window.location.href = api.fileDownloadURL(site.id, p))}
                        />
                      )}
                      {e.type === "dir" && (
                        <MenuItem
                          icon={<Download size={15} aria-hidden />}
                          label="Download as zip"
                          onClick={() => (window.location.href = api.zipDownloadURL(site.id, [p]))}
                        />
                      )}
                      {canEdit && (
                        <>
                          {isArchive(e.name) && (
                            <MenuItem
                              icon={<PackageOpen size={15} aria-hidden />}
                              label="Extract here"
                              onClick={() => setDialog({ kind: "extract", entry: e })}
                            />
                          )}
                          <MenuItem
                            icon={<Pencil size={15} aria-hidden />}
                            label="Rename"
                            onClick={() => setDialog({ kind: "rename", entry: e })}
                          />
                          <MenuItem
                            icon={<FolderInput size={15} aria-hidden />}
                            label="Move"
                            onClick={() =>
                              setDialog({
                                kind: "move",
                                paths: [p],
                                copy: false,
                              })
                            }
                          />
                          <MenuItem
                            icon={<Copy size={15} aria-hidden />}
                            label="Copy"
                            onClick={() =>
                              setDialog({
                                kind: "move",
                                paths: [p],
                                copy: true,
                              })
                            }
                          />
                          {e.type !== "symlink" && (
                            <MenuItem
                              icon={<Lock size={15} aria-hidden />}
                              label="Permissions"
                              onClick={() => setDialog({ kind: "chmod", entry: e })}
                            />
                          )}
                          <MenuItem
                            icon={<Trash2 size={15} aria-hidden />}
                            label="Delete"
                            danger
                            onClick={() => setDialog({ kind: "delete", paths: [p] })}
                          />
                        </>
                      )}
                    </RowMenu>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
        {q.data && entries.length === 0 && (
          <EmptyState icon={<Folder size={22} aria-hidden />} title="This folder is empty">
            Drop files here or use Upload.
          </EmptyState>
        )}
        {!q.data && !q.isError && <p className="px-3 py-6 text-sm text-ink-muted">Loading…</p>}
      </div>

      {dragging && (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center rounded-card bg-accent/10 backdrop-blur-[1px]">
          <div className="flex items-center gap-2 rounded-control bg-surface-raised px-4 py-3 text-sm font-medium shadow-card">
            <Upload size={16} className="text-accent-strong" aria-hidden /> Drop to upload to {cwd || "Home"}
          </div>
        </div>
      )}

      {dialog?.kind === "mkdir" && (
        <PromptDialog
          title="New folder"
          label="Folder name"
          initial=""
          submitLabel="Create"
          onSubmit={(v) => op({ op: "mkdir", path: join(cwd, v) })}
          onClose={close}
        />
      )}
      {dialog?.kind === "newfile" && (
        <PromptDialog
          title="New file"
          label="File name"
          initial=""
          submitLabel="Create and edit"
          onSubmit={async (v) => {
            await api.saveFile(site.id, {
              path: join(cwd, v),
              content: "",
              create: true,
            });
            refresh();
            setTimeout(() => setDialog({ kind: "edit", path: join(cwd, v) }));
          }}
          onClose={close}
        />
      )}
      {dialog?.kind === "rename" && (
        <PromptDialog
          title={`Rename ${dialog.entry.name}`}
          label="New name"
          initial={dialog.entry.name}
          submitLabel="Rename"
          onSubmit={(v) =>
            op({
              op: "rename",
              path: join(cwd, dialog.entry.name),
              to: join(cwd, v),
            })
          }
          onClose={close}
        />
      )}
      {dialog?.kind === "move" && (
        <PromptDialog
          title={`${dialog.copy ? "Copy" : "Move"} ${dialog.paths.length === 1 ? baseOf(dialog.paths[0]!) : `${dialog.paths.length} items`}`}
          label="To folder"
          initial={cwd}
          hint="A folder inside the site's home, for example public/backup. It is created if missing."
          submitLabel={dialog.copy ? "Copy" : "Move"}
          onSubmit={async (dest) => {
            const target = dest.replace(/^\/+|\/+$/g, "");
            await api.fileOp(site.id, { op: "mkdir", path: target }).catch((e) => {
              if (!(e instanceof ApiError && e.status === 409)) throw e;
            });
            for (const p of dialog.paths)
              await api.fileOp(site.id, {
                op: dialog.copy ? "copy" : "rename",
                path: p,
                to: join(target, baseOf(p)),
              });
            setSelected(new Set());
            refresh();
          }}
          onClose={close}
        />
      )}
      {dialog?.kind === "compress" && (
        <PromptDialog
          title="Compress to zip"
          label="Archive name"
          initial={dialog.paths.length === 1 ? `${baseOf(dialog.paths[0]!)}.zip` : "archive.zip"}
          submitLabel="Compress"
          onSubmit={async (v) => {
            await op({
              op: "compress",
              paths: dialog.paths,
              to: join(cwd, v.endsWith(".zip") ? v : `${v}.zip`),
            });
            setSelected(new Set());
          }}
          onClose={close}
        />
      )}
      {dialog?.kind === "extract" && (
        <PromptDialog
          title={`Extract ${dialog.entry.name}`}
          label="Into folder"
          initial={join(cwd, dialog.entry.name.replace(/\.(zip|tar\.gz|tgz|tar)$/i, ""))}
          hint="Files with the same name are not replaced."
          submitLabel="Extract"
          onSubmit={(v) =>
            op({
              op: "extract",
              path: join(cwd, dialog.entry.name),
              to: v.replace(/^\/+|\/+$/g, ""),
            })
          }
          onClose={close}
        />
      )}
      {dialog?.kind === "chmod" && (
        <PermissionsDialog
          entry={dialog.entry}
          onSubmit={(mode) => op({ op: "chmod", path: join(cwd, dialog.entry.name), mode })}
          onClose={close}
        />
      )}
      {dialog?.kind === "delete" && (
        <Modal
          title={`Delete ${dialog.paths.length === 1 ? baseOf(dialog.paths[0]!) : `${dialog.paths.length} items`}?`}
          description="Folders are deleted with everything inside. This cannot be undone."
          onClose={close}
        >
          <ul className="mb-4 max-h-40 overflow-auto rounded-control border border-line bg-surface-sunken p-3 font-mono text-xs text-ink-muted">
            {dialog.paths.map((p) => (
              <li key={p} className="truncate">
                {p}
              </li>
            ))}
          </ul>
          <div className="flex justify-end gap-2">
            <Button variant="ghost" onClick={close}>
              Cancel
            </Button>
            <Button
              variant="danger"
              onClick={() =>
                tryOp(async () => {
                  close();
                  await op({ op: "delete", paths: dialog.paths });
                  setSelected(new Set());
                })
              }
            >
              Delete permanently
            </Button>
          </div>
        </Modal>
      )}
      {dialog?.kind === "edit" && <EditorDialog site={site} path={dialog.path} onClose={close} onSaved={refresh} />}
    </div>
  );
}
