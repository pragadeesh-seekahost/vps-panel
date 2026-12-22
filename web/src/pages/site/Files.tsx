import { useQuery, useQueryClient } from "@tanstack/react-query";
import { type DragEvent, useCallback, useRef, useState } from "react";
import { FolderOpen } from "lucide-react";
import { api, ApiError, errorMessage, type FileEntry, type Site } from "../../api";
import { Alert, Button, Card, LinkButton, Row } from "../../components/ui";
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
    for (const item of items) await runUpload(item, false);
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

  const bar = "text-ink-muted hover:text-ink";
  return (
    <>
      <Row>
        <div
          className="relative"
          onDragOver={(e) => {
            e.preventDefault();
            if (canEdit) setDragging(true);
          }}
          onDragLeave={(e) => e.currentTarget === e.target && setDragging(false)}
          onDrop={onDrop}
        >
          <Card
            title={<Breadcrumbs path={cwd} onNavigate={navigate} />}
            icon={<FolderOpen />}
            actions={
              <>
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
                <LinkButton className="mr-2" onClick={refresh} disabled={q.isFetching}>
                  {q.isFetching ? "Refreshing…" : "Refresh"}
                </LinkButton>
                {canEdit && (
                  <>
                    <Button size="sm" onClick={() => input.current?.click()}>
                      Upload
                    </Button>
                    <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "mkdir" })}>
                      Folder
                    </Button>
                    <Button size="sm" variant="secondary" onClick={() => setDialog({ kind: "newfile" })}>
                      File
                    </Button>
                  </>
                )}
              </>
            }
          >
            {selected.size > 0 && (
              <div className="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2 rounded-xl bg-brand-tint px-4 py-2.5 text-sm">
                <span className="font-medium">{selected.size} selected</span>
                <a href={api.zipDownloadURL(site.id, selPaths)} className={bar}>
                  Download zip
                </a>
                {canEdit && (
                  <>
                    <button
                      type="button"
                      className={bar}
                      onClick={() => setDialog({ kind: "move", paths: selPaths, copy: false })}
                    >
                      Move
                    </button>
                    <button
                      type="button"
                      className={bar}
                      onClick={() => setDialog({ kind: "move", paths: selPaths, copy: true })}
                    >
                      Copy
                    </button>
                    <button
                      type="button"
                      className={bar}
                      onClick={() => setDialog({ kind: "compress", paths: selPaths })}
                    >
                      Compress
                    </button>
                    <button
                      type="button"
                      className="text-red hover:underline"
                      onClick={() => setDialog({ kind: "delete", paths: selPaths })}
                    >
                      Delete
                    </button>
                  </>
                )}
                <button
                  type="button"
                  className="ml-auto text-ink-faint hover:text-ink"
                  onClick={() => setSelected(new Set())}
                >
                  Clear selection
                </button>
              </div>
            )}
            {(error || q.isError || q.data?.truncated) && (
              <div className="mb-3 space-y-3">
                {error && <Alert>{error}</Alert>}
                {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
                {q.data?.truncated && (
                  <Alert tone="warning">This folder has more items than can be shown. Use SFTP to manage it.</Alert>
                )}
              </div>
            )}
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
          </Card>
          {dragging && (
            <div className="pointer-events-none absolute inset-0 flex items-center justify-center rounded-card border-card border-brand bg-brand-tint/70">
              <div className="rounded-full bg-surface px-4 py-2 text-sm font-medium">
                Drop to upload to {cwd || "Home"}
              </div>
            </div>
          )}
        </div>
      </Row>
      {uploads.length > 0 && (
        <Row>
          <UploadQueue
            items={uploads}
            onRetry={(i) => void runUpload(i, false)}
            onReplace={(i) => void runUpload(i, true)}
            onClear={() => setUploads([])}
          />
        </Row>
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
    </>
  );
}
