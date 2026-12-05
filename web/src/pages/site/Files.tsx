import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type DragEvent, useCallback, useRef, useState } from "react";
import { Archive, Copy, Download, FilePlus, FolderInput, FolderPlus, RefreshCw, Trash2, Upload } from "lucide-react";
import { api, ApiError, errorMessage, type FileEntry, type Site } from "../../api";
import { Alert, Button } from "../../components/ui";
import { useCanEdit } from "../../session";
import { Breadcrumbs } from "./files/Breadcrumbs";
import { type UploadItem, UploadQueue } from "./files/UploadQueue";
import { FileDialogs, type Dialog } from "./files/FileDialogs";
import { FileTable } from "./files/FileTable";
import { isProbablyText, join } from "./files/paths";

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
  const selPaths = [...selected].map((n) => join(cwd, n));
  const close = () => setDialog(undefined);
  const tryOp = (fn: () => Promise<unknown>) => {
    setError(undefined);
    fn().catch((e: unknown) => setError(errorMessage(e)));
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

      <FileTable
        site={site}
        cwd={cwd}
        entries={entries}
        selected={selected}
        setSelected={setSelected}
        canEdit={canEdit}
        loaded={!!q.data}
        loading={!q.data && !q.isError}
        navigate={navigate}
        open={open}
        setDialog={setDialog}
      />

      {dragging && (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center rounded-card bg-accent/10 backdrop-blur-[1px]">
          <div className="flex items-center gap-2 rounded-control bg-surface-raised px-4 py-3 text-sm font-medium shadow-card">
            <Upload size={16} className="text-accent-strong" aria-hidden /> Drop to upload to {cwd || "Home"}
          </div>
        </div>
      )}

      <FileDialogs
        dialog={dialog}
        site={site}
        cwd={cwd}
        op={op}
        close={close}
        setDialog={setDialog}
        clearSelection={() => setSelected(new Set())}
        refresh={refresh}
        tryOp={tryOp}
      />
    </div>
  );
}
