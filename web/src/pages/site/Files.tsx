import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  DragEvent,
  FormEvent,
  lazy,
  ReactNode,
  Suspense,
  useCallback,
  useEffect,
  useRef,
  useState,
} from "react";
import { createPortal } from "react-dom";
import {
  Archive,
  ChevronRight,
  Copy,
  Download,
  File,
  FileCode,
  FileImage,
  FilePlus,
  FileText,
  Folder,
  FolderInput,
  ShieldAlert,
  FolderPlus,
  Home,
  Link2,
  Lock,
  MoreHorizontal,
  PackageOpen,
  Pencil,
  RefreshCw,
  Save,
  Trash2,
  Upload,
  X,
} from "lucide-react";
import { api, ApiError, errorMessage, FileEntry, Site } from "../../api";
import {
  Alert,
  Badge,
  Button,
  EmptyState,
  Field,
  Modal,
} from "../../components/ui";
import { formatBytes } from "../../format";
import { useCanEdit } from "../../session";

const CodeEditor = lazy(() => import("../../components/CodeEditor"));

const join = (dir: string, name: string) => (dir ? `${dir}/${name}` : name);
const parentOf = (p: string) => p.split("/").slice(0, -1).join("/");
const baseOf = (p: string) => p.split("/").pop() ?? p;
const isArchive = (name: string) => /\.(zip|tar|tar\.gz|tgz)$/i.test(name);
const textExt =
  /\.(php|phtml|html?|css|scss|js|mjs|cjs|jsx|ts|tsx|json|xml|svg|md|markdown|txt|ini|conf|env|htaccess|yml|yaml|sql|py|sh|log|csv|twig|blade\.php|lock|gitignore)$/i;
const isProbablyText = (e: FileEntry) =>
  e.type === "file" &&
  (textExt.test(e.name) || !e.name.includes(".") || e.name.startsWith("."));

function fileIcon(e: FileEntry) {
  if (e.type === "dir")
    return <Folder size={17} className="text-accent-strong" aria-hidden />;
  if (e.type === "symlink") return <Link2 size={17} aria-hidden />;
  if (/\.(png|jpe?g|gif|webp|svg|ico|avif)$/i.test(e.name))
    return <FileImage size={17} aria-hidden />;
  if (isArchive(e.name)) return <Archive size={17} aria-hidden />;
  if (/\.(php|js|ts|tsx|jsx|css|scss|html?|json|xml|py|sh|sql)$/i.test(e.name))
    return <FileCode size={17} aria-hidden />;
  if (textExt.test(e.name)) return <FileText size={17} aria-hidden />;
  return <File size={17} aria-hidden />;
}

function formatMtime(ns: string): string {
  const d = new Date(Number(ns) / 1e6);
  const sameYear = d.getFullYear() === new Date().getFullYear();
  return d.toLocaleString(undefined, {
    day: "numeric",
    month: "short",
    ...(sameYear ? {} : { year: "numeric" }),
    hour: "2-digit",
    minute: "2-digit",
  });
}

function permString(mode: string, dir: boolean): string {
  const m = parseInt(mode, 8);
  const bits = ["r", "w", "x"];
  let s = dir ? "d" : "-";
  for (let i = 8; i >= 0; i--) s += m & (1 << i) ? bits[(8 - i) % 3] : "-";
  return s;
}

function Breadcrumbs({
  path,
  onNavigate,
}: {
  path: string;
  onNavigate: (p: string) => void;
}) {
  const parts = path ? path.split("/") : [];
  return (
    <nav
      aria-label="Folder"
      className="flex min-w-0 flex-wrap items-center gap-1 text-sm"
    >
      <button
        type="button"
        onClick={() => onNavigate("")}
        className="inline-flex items-center gap-1.5 rounded-control px-2 py-1 text-ink-muted hover:bg-surface-raised hover:text-ink"
      >
        <Home size={15} aria-hidden /> Home
      </button>
      {parts.map((p, i) => {
        const to = parts.slice(0, i + 1).join("/");
        const last = i === parts.length - 1;
        return (
          <span key={to} className="flex items-center gap-1">
            <ChevronRight size={14} className="text-ink-faint" aria-hidden />
            <button
              type="button"
              onClick={() => onNavigate(to)}
              aria-current={last ? "page" : undefined}
              className={`max-w-[16rem] truncate rounded-control px-2 py-1 ${last ? "font-medium text-ink" : "text-ink-muted hover:bg-surface-raised hover:text-ink"}`}
            >
              {p}
            </button>
          </span>
        );
      })}
    </nav>
  );
}

/** PromptDialog asks for one value (a name or a path). */
function PromptDialog({
  title,
  label,
  initial,
  submitLabel,
  hint,
  onSubmit,
  onClose,
}: {
  title: string;
  label: string;
  initial: string;
  submitLabel: string;
  hint?: string;
  onSubmit: (v: string) => Promise<unknown>;
  onClose: () => void;
}) {
  const [value, setValue] = useState(initial);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const submit = async (e: FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(undefined);
    try {
      await onSubmit(value.trim());
      onClose();
    } catch (err) {
      setError(errorMessage(err));
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal title={title} onClose={onClose}>
      <form onSubmit={(e) => void submit(e)} className="space-y-4">
        <Field
          label={label}
          value={value}
          onChange={(e) => setValue(e.target.value)}
          autoFocus
          hint={hint}
          spellCheck={false}
        />
        {error && <Alert>{error}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!value.trim() || busy}>
            {submitLabel}
          </Button>
        </div>
      </form>
    </Modal>
  );
}

function PermissionsDialog({
  entry,
  onSubmit,
  onClose,
}: {
  entry: FileEntry;
  onSubmit: (mode: string) => Promise<unknown>;
  onClose: () => void;
}) {
  const [mode, setMode] = useState(parseInt(entry.mode, 8) & 0o777);
  const [error, setError] = useState<string>();
  const who = ["Owner", "Group", "Everyone"];
  const what = ["Read", "Write", "Execute"];
  const bit = (w: number, p: number) => 1 << (8 - (w * 3 + p));
  const octal = mode.toString(8).padStart(3, "0");
  const save = async () => {
    try {
      await onSubmit(octal);
      onClose();
    } catch (e) {
      setError(errorMessage(e));
    }
  };
  return (
    <Modal
      title={`Permissions of ${entry.name}`}
      description="The owner is the site's user; the web server reads files through the group."
      onClose={onClose}
    >
      <div className="space-y-4">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-xs text-ink-muted">
              <th className="py-1 font-medium" />
              {what.map((x) => (
                <th key={x} className="py-1 text-center font-medium">
                  {x}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {who.map((w, wi) => (
              <tr key={w} className="border-t border-line">
                <td className="py-2">{w}</td>
                {what.map((x, pi) => (
                  <td key={x} className="py-2 text-center">
                    <input
                      type="checkbox"
                      aria-label={`${w} ${x}`}
                      className="h-4 w-4 accent-accent"
                      checked={(mode & bit(wi, pi)) !== 0}
                      onChange={(e) =>
                        setMode(
                          e.target.checked
                            ? mode | bit(wi, pi)
                            : mode & ~bit(wi, pi),
                        )
                      }
                    />
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
        <div className="flex items-center justify-between rounded-control border border-line bg-surface-sunken px-3 py-2 text-sm">
          <span className="text-ink-muted">Numeric</span>
          <span className="font-mono">{octal}</span>
        </div>
        {(mode & 0o002) !== 0 && (
          <Alert tone="warning">
            Letting everyone write is rarely needed and unsafe.
          </Alert>
        )}
        {error && <Alert>{error}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button onClick={() => void save()}>Save</Button>
        </div>
      </div>
    </Modal>
  );
}

function EditorDialog({
  site,
  path,
  onClose,
  onSaved,
}: {
  site: Site;
  path: string;
  onClose: () => void;
  onSaved: () => void;
}) {
  const q = useQuery({
    queryKey: ["file", site.id, path],
    queryFn: () => api.fileContent(site.id, path),
    gcTime: 0,
  });
  const [text, setText] = useState<string>();
  const [mtime, setMtime] = useState<string>();
  const [conflict, setConflict] = useState(false);
  const [saved, setSaved] = useState(false);
  const dirty =
    text !== undefined && q.data !== undefined && text !== q.data.content;
  const save = useMutation({
    mutationFn: (force: boolean) =>
      api.saveFile(site.id, {
        path,
        content: text ?? "",
        expect_mtime: force ? "0" : (mtime ?? q.data?.mtime),
      }),
    onSuccess: (r) => {
      setMtime(r.entry?.mtime);
      setConflict(false);
      setSaved(true);
      if (q.data) q.data.content = text ?? "";
      onSaved();
    },
    onError: (e) =>
      e instanceof ApiError && e.status === 409 && setConflict(true),
  });
  const doSave = useCallback(() => {
    if (!save.isPending) save.mutate(false);
  }, [save]);
  useEffect(() => {
    if (!saved) return;
    const t = setTimeout(() => setSaved(false), 2000);
    return () => clearTimeout(t);
  }, [saved]);
  const close = () => {
    if (dirty && !window.confirm("Discard unsaved changes?")) return;
    onClose();
  };

  return (
    <div
      className="fixed inset-0 z-50 flex flex-col bg-ink/40 p-2 backdrop-blur-sm sm:p-6"
      role="dialog"
      aria-modal="true"
      aria-label={`Edit ${path}`}
    >
      <div className="flex min-h-0 flex-1 flex-col rounded-card border border-line bg-surface shadow-card">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-5 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <FileCode size={18} className="shrink-0 text-accent-strong" aria-hidden />
            <span className="truncate font-mono text-sm">{path}</span>
            {dirty && <Badge tone="warn">Unsaved</Badge>}
            {saved && !dirty && <Badge tone="good">Saved</Badge>}
          </div>
          <div className="flex items-center gap-2">
            <span className="hidden text-xs text-ink-faint sm:inline">
              Ctrl+S to save
            </span>
            <Button
              size="sm"
              disabled={!dirty || save.isPending}
              onClick={doSave}
            >
              <Save size={14} aria-hidden /> Save
            </Button>
            <Button
              size="sm"
              variant="ghost"
              aria-label="Close editor"
              onClick={close}
            >
              <X size={16} aria-hidden />
            </Button>
          </div>
        </header>
        {conflict && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-warn/10 px-5 py-2 text-sm">
            <span>This file changed on the server since you opened it.</span>
            <div className="flex gap-2">
              <Button
                size="sm"
                variant="secondary"
                onClick={() => window.location.reload()}
              >
                Reload page
              </Button>
              <Button
                size="sm"
                variant="danger"
                onClick={() => save.mutate(true)}
              >
                Overwrite with my version
              </Button>
            </div>
          </div>
        )}
        {save.isError && !conflict && (
          <div className="border-b border-line px-5 py-2">
            <Alert>{errorMessage(save.error)}</Alert>
          </div>
        )}
        <div className="min-h-0 flex-1 p-3">
          {q.isError && <Alert>{errorMessage(q.error)}</Alert>}
          {q.data?.binary && (
            <Alert tone="info">
              This looks like a binary file, so it can't be edited here.
              Download it instead.
            </Alert>
          )}
          {q.data && !q.data.binary && (
            <Suspense
              fallback={
                <p className="p-4 text-sm text-ink-muted">Loading editor…</p>
              }
            >
              <CodeEditor
                name={path}
                value={q.data.content}
                onChange={setText}
                onSave={doSave}
              />
            </Suspense>
          )}
          {!q.data && !q.isError && (
            <p className="p-4 text-sm text-ink-muted">Opening…</p>
          )}
        </div>
      </div>
    </div>
  );
}

type UploadItem = {
  id: number;
  name: string;
  size: number;
  progress: number;
  state: "queued" | "uploading" | "done" | "error" | "exists" | "blocked";
  error?: string;
  file: File;
  dir: string;
};

function UploadQueue({
  items,
  onRetry,
  onReplace,
  onClear,
}: {
  items: UploadItem[];
  onRetry: (i: UploadItem) => void;
  onReplace: (i: UploadItem) => void;
  onClear: () => void;
}) {
  if (items.length === 0) return null;
  const active = items.some(
    (i) => i.state === "uploading" || i.state === "queued",
  );
  return (
    <div className="rounded-control border border-line bg-surface-sunken p-3">
      <div className="mb-2 flex items-center justify-between text-xs text-ink-muted">
        <span>{active ? "Uploading…" : "Uploads"}</span>
        {!active && (
          <button type="button" className="hover:text-ink" onClick={onClear}>
            Clear
          </button>
        )}
      </div>
      <ul className="max-h-48 space-y-2 overflow-auto">
        {items.map((i) => (
          <li key={i.id} className="text-sm">
            <div className="flex items-center justify-between gap-2">
              <span className="truncate">{i.name}</span>
              <span className="shrink-0 text-xs text-ink-muted">
                {i.state === "done" && "Done"}
                {i.state === "uploading" && `${Math.round(i.progress * 100)}%`}
                {i.state === "queued" && "Waiting"}
                {i.state === "error" && (
                  <button
                    type="button"
                    className="text-bad hover:underline"
                    onClick={() => onRetry(i)}
                  >
                    Retry
                  </button>
                )}
                {i.state === "blocked" && (
                  <span className="inline-flex items-center gap-1 font-medium text-bad">
                    <ShieldAlert size={13} aria-hidden /> Blocked: malware
                  </span>
                )}
                {i.state === "exists" && (
                  <button
                    type="button"
                    className="text-warn hover:underline"
                    onClick={() => onReplace(i)}
                  >
                    Exists · Replace
                  </button>
                )}
              </span>
            </div>
            {i.state === "uploading" && (
              <div className="mt-1 h-1 overflow-hidden rounded-pill bg-surface-raised">
                <div
                  className="h-full rounded-pill bg-accent transition-[width]"
                  style={{ width: `${i.progress * 100}%` }}
                />
              </div>
            )}
            {i.error && (i.state === "error" || i.state === "blocked") && (
              <div className="text-xs text-bad">{i.error}</div>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}

/** RowMenu opens above everything else (a portal) so the table's scroll
 * container never clips it; it opens upwards near the bottom of the window. */
function RowMenu({ children }: { children: ReactNode }) {
  const [pos, setPos] = useState<{
    top?: number;
    bottom?: number;
    right: number;
  }>();
  const button = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const open = pos !== undefined;
  useEffect(() => {
    if (!open) return;
    const close = (e: Event) => {
      if (e.type === "keydown" && (e as KeyboardEvent).key !== "Escape") return;
      if (
        e.type === "mousedown" &&
        (menu.current?.contains(e.target as Node) ||
          button.current?.contains(e.target as Node))
      )
        return;
      setPos(undefined);
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    window.addEventListener("scroll", close, true);
    window.addEventListener("resize", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
      window.removeEventListener("scroll", close, true);
      window.removeEventListener("resize", close);
    };
  }, [open]);
  const toggle = () => {
    if (open || !button.current) {
      setPos(undefined);
      return;
    }
    const r = button.current.getBoundingClientRect();
    const right = window.innerWidth - r.right;
    setPos(
      window.innerHeight - r.bottom < 340
        ? { bottom: window.innerHeight - r.top + 4, right }
        : { top: r.bottom + 4, right },
    );
  };
  return (
    <>
      <button
        ref={button}
        type="button"
        aria-label="More actions"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={(e) => {
          e.stopPropagation();
          toggle();
        }}
        className="inline-flex h-8 w-8 items-center justify-center rounded-control text-ink-muted hover:bg-surface-raised hover:text-ink"
      >
        <MoreHorizontal size={16} aria-hidden />
      </button>
      {open &&
        createPortal(
          <div
            ref={menu}
            role="menu"
            style={{ top: pos.top, bottom: pos.bottom, right: pos.right }}
            className="fixed z-[60] w-52 rounded-card border border-line bg-surface-raised p-1.5 shadow-card"
            onClick={() => setPos(undefined)}
          >
            {children}
          </div>,
          document.body,
        )}
    </>
  );
}

function MenuItem({
  icon,
  label,
  onClick,
  danger,
}: {
  icon: ReactNode;
  label: string;
  onClick: () => void;
  danger?: boolean;
}) {
  return (
    <button
      type="button"
      role="menuitem"
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
      className={`flex w-full items-center gap-2 rounded-control px-3 py-2 text-left text-sm ${danger ? "text-bad hover:bg-bad/10" : "text-ink-muted hover:bg-surface hover:text-ink"}`}
    >
      {icon}
      {label}
    </button>
  );
}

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
  const refresh = () =>
    void qc.invalidateQueries({ queryKey: ["files", site.id] });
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
        setUploads((list) =>
          list.map((x) => (x.id === item.id ? { ...x, ...p } : x)),
        );
      patch({ state: "uploading", progress: 0, error: undefined });
      try {
        await api.uploadFile(
          site.id,
          join(item.dir, item.name),
          item.file,
          overwrite,
          (f) => patch({ progress: f }),
        );
        patch({ state: "done", progress: 1 });
        void qc.invalidateQueries({ queryKey: ["files", site.id, item.dir] });
      } catch (e) {
        if (e instanceof ApiError && e.status === 409)
          patch({ state: "exists" });
        else if (e instanceof ApiError && e.code === "malware")
          patch({ state: "blocked", error: e.message });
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
    else if (
      canEdit &&
      e.type === "file" &&
      isProbablyText(e) &&
      e.size <= 2 * 1024 * 1024
    )
      setDialog({ kind: "edit", path: p });
    else if (e.type === "file")
      window.location.href = api.fileDownloadURL(site.id, p);
  };

  const entries = q.data?.entries ?? [];
  const allSelected =
    entries.length > 0 && entries.every((e) => selected.has(e.name));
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
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setDialog({ kind: "mkdir" })}
              >
                <FolderPlus size={14} aria-hidden /> Folder
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setDialog({ kind: "newfile" })}
              >
                <FilePlus size={14} aria-hidden /> File
              </Button>
            </>
          )}
          <Button
            size="sm"
            variant="ghost"
            aria-label="Refresh"
            title="Refresh"
            onClick={refresh}
          >
            <RefreshCw
              size={14}
              className={q.isFetching ? "animate-spin" : ""}
              aria-hidden
            />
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
                onClick={() =>
                  setDialog({ kind: "move", paths: selPaths, copy: false })
                }
              >
                <FolderInput size={14} aria-hidden /> Move
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() =>
                  setDialog({ kind: "move", paths: selPaths, copy: true })
                }
              >
                <Copy size={14} aria-hidden /> Copy
              </Button>
              <Button
                size="sm"
                variant="secondary"
                onClick={() => setDialog({ kind: "compress", paths: selPaths })}
              >
                <Archive size={14} aria-hidden /> Compress
              </Button>
              <Button
                size="sm"
                variant="danger"
                onClick={() => setDialog({ kind: "delete", paths: selPaths })}
              >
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
          <Alert tone="warning">
            This folder has more items than can be shown. Use SFTP to manage it.
          </Alert>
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
                  onChange={() =>
                    setSelected(
                      allSelected
                        ? new Set()
                        : new Set(entries.map((e) => e.name)),
                    )
                  }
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
                    <Folder size={17} className="text-ink-faint" aria-hidden />{" "}
                    ..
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
                      <span className="shrink-0 text-ink-muted">
                        {fileIcon(e)}
                      </span>
                      <span className="truncate">{e.name}</span>
                      {e.type === "symlink" && (
                        <span className="truncate text-xs text-ink-faint">
                          → {e.target}
                        </span>
                      )}
                    </button>
                  </td>
                  <td className="whitespace-nowrap px-3 py-2 text-right tabular-nums text-ink-muted">
                    {e.type === "file" ? formatBytes(e.size) : "—"}
                  </td>
                  <td className="whitespace-nowrap px-3 py-2 text-ink-muted">
                    {formatMtime(e.mtime)}
                  </td>
                  <td className="whitespace-nowrap px-3 py-2">
                    <button
                      type="button"
                      className="font-mono text-xs text-ink-muted hover:text-ink"
                      title={e.mode}
                      onClick={() =>
                        canEdit &&
                        e.type !== "symlink" &&
                        setDialog({ kind: "chmod", entry: e })
                      }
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
                          onClick={() =>
                            (window.location.href = api.fileDownloadURL(
                              site.id,
                              p,
                            ))
                          }
                        />
                      )}
                      {e.type === "dir" && (
                        <MenuItem
                          icon={<Download size={15} aria-hidden />}
                          label="Download as zip"
                          onClick={() =>
                            (window.location.href = api.zipDownloadURL(
                              site.id,
                              [p],
                            ))
                          }
                        />
                      )}
                      {canEdit && (
                        <>
                          {isArchive(e.name) && (
                            <MenuItem
                              icon={<PackageOpen size={15} aria-hidden />}
                              label="Extract here"
                              onClick={() =>
                                setDialog({ kind: "extract", entry: e })
                              }
                            />
                          )}
                          <MenuItem
                            icon={<Pencil size={15} aria-hidden />}
                            label="Rename"
                            onClick={() =>
                              setDialog({ kind: "rename", entry: e })
                            }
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
                              onClick={() =>
                                setDialog({ kind: "chmod", entry: e })
                              }
                            />
                          )}
                          <MenuItem
                            icon={<Trash2 size={15} aria-hidden />}
                            label="Delete"
                            danger
                            onClick={() =>
                              setDialog({ kind: "delete", paths: [p] })
                            }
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
          <EmptyState
            icon={<Folder size={22} aria-hidden />}
            title="This folder is empty"
          >
            Drop files here or use Upload.
          </EmptyState>
        )}
        {!q.data && !q.isError && (
          <p className="px-3 py-6 text-sm text-ink-muted">Loading…</p>
        )}
      </div>

      {dragging && (
        <div className="pointer-events-none absolute inset-0 flex items-center justify-center rounded-card bg-accent/10 backdrop-blur-[1px]">
          <div className="flex items-center gap-2 rounded-control bg-surface-raised px-4 py-3 text-sm font-medium shadow-card">
            <Upload size={16} className="text-accent-strong" aria-hidden /> Drop to
            upload to {cwd || "Home"}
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
            await api
              .fileOp(site.id, { op: "mkdir", path: target })
              .catch((e) => {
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
          initial={
            dialog.paths.length === 1
              ? `${baseOf(dialog.paths[0]!)}.zip`
              : "archive.zip"
          }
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
          initial={join(
            cwd,
            dialog.entry.name.replace(/\.(zip|tar\.gz|tgz|tar)$/i, ""),
          )}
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
          onSubmit={(mode) =>
            op({ op: "chmod", path: join(cwd, dialog.entry.name), mode })
          }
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
      {dialog?.kind === "edit" && (
        <EditorDialog
          site={site}
          path={dialog.path}
          onClose={close}
          onSaved={refresh}
        />
      )}
    </div>
  );
}
