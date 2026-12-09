import { ShieldAlert } from "lucide-react";

export type UploadItem = {
  id: number;
  name: string;
  size: number;
  progress: number;
  state: "queued" | "uploading" | "done" | "error" | "exists" | "blocked";
  error?: string;
  file: File;
  dir: string;
};

export function UploadQueue({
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
  const active = items.some((i) => i.state === "uploading" || i.state === "queued");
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
                  <button type="button" className="text-bad-ink hover:underline" onClick={() => onRetry(i)}>
                    Retry
                  </button>
                )}
                {i.state === "blocked" && (
                  <span className="inline-flex items-center gap-1 font-medium text-bad-ink">
                    <ShieldAlert size={13} aria-hidden /> Blocked: malware
                  </span>
                )}
                {i.state === "exists" && (
                  <button type="button" className="text-warn-ink hover:underline" onClick={() => onReplace(i)}>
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
              <div className="text-xs text-bad-ink">{i.error}</div>
            )}
          </li>
        ))}
      </ul>
    </div>
  );
}
