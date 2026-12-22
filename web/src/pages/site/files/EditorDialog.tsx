import { createPortal } from "react-dom";
import { useMutation, useQuery } from "@tanstack/react-query";
import { lazy, Suspense, useCallback, useEffect, useState } from "react";
import { FileCode, Save, X } from "lucide-react";
import { api, ApiError, errorMessage, type Site } from "../../../api";
import { Alert, Badge, Button } from "../../../components/ui";

const CodeEditor = lazy(() => import("../../../components/CodeEditor"));

export function EditorDialog({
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
  const dirty = text !== undefined && q.data !== undefined && text !== q.data.content;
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
    onError: (e) => e instanceof ApiError && e.status === 409 && setConflict(true),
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

  return createPortal(
    <div
      className="fixed inset-0 z-50 flex flex-col bg-ink/40 p-2 backdrop-blur-sm sm:p-6"
      role="dialog"
      aria-modal="true"
      aria-label={`Edit ${path}`}
    >
      <div className="flex min-h-0 flex-1 flex-col rounded-card border border-line bg-surface shadow-card">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-line px-5 py-3">
          <div className="flex min-w-0 items-center gap-2">
            <FileCode size={18} className="shrink-0 text-brand-strong" aria-hidden />
            <span className="truncate font-mono text-sm">{path}</span>
            {dirty && <Badge tone="amber">Unsaved</Badge>}
            {saved && !dirty && <Badge tone="green">Saved</Badge>}
          </div>
          <div className="flex items-center gap-2">
            <span className="hidden text-xs text-ink-faint sm:inline">Ctrl+S to save</span>
            <Button size="sm" disabled={!dirty || save.isPending} onClick={doSave}>
              <Save size={14} aria-hidden /> Save
            </Button>
            <Button size="sm" variant="ghost" aria-label="Close editor" onClick={close}>
              <X size={16} aria-hidden />
            </Button>
          </div>
        </header>
        {conflict && (
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line bg-amber/10 px-5 py-2 text-sm">
            <span>This file changed on the server since you opened it.</span>
            <div className="flex gap-2">
              <Button size="sm" variant="secondary" onClick={() => window.location.reload()}>
                Reload page
              </Button>
              <Button size="sm" variant="danger" onClick={() => save.mutate(true)}>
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
            <Alert tone="info">This looks like a binary file, so it can't be edited here. Download it instead.</Alert>
          )}
          {q.data && !q.data.binary && (
            <Suspense fallback={<p className="p-4 text-sm text-ink-muted">Loading editor…</p>}>
              <CodeEditor name={path} value={q.data.content} onChange={setText} onSave={doSave} />
            </Suspense>
          )}
          {!q.data && !q.isError && <p className="p-4 text-sm text-ink-muted">Opening…</p>}
        </div>
      </div>
    </div>,
    document.body,
  );
}
