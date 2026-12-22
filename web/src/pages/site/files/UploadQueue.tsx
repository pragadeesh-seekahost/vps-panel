import { Upload } from "lucide-react";
import { Card, LinkButton, Meter } from "../../../components/ui";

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

function stateText(i: UploadItem): string {
  if (i.state === "done") return "Done";
  if (i.state === "uploading") return `${Math.round(i.progress * 100)}%`;
  if (i.state === "queued") return "Waiting";
  if (i.state === "blocked") return "Blocked: malware";
  if (i.state === "exists") return "Already there";
  return "Failed";
}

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
  const dirs = [...new Set(items.map((i) => i.dir || "Home"))];
  return (
    <Card
      wash="brand"
      title={active ? "Uploading" : "Uploads"}
      icon={<Upload />}
      actions={
        <>
          <span className="text-sm text-ink-faint">To {dirs.join(", ")}</span>
          {!active && <LinkButton onClick={onClear}>Clear</LinkButton>}
        </>
      }
    >
      <ul className="grid max-h-72 grid-cols-1 gap-x-8 gap-y-4 overflow-auto md:grid-cols-3">
        {items.map((i) => {
          const bad = i.state === "error" || i.state === "blocked";
          return (
            <li key={i.id} className="min-w-0">
              <div className="flex items-center justify-between gap-3 text-sm">
                <span className="min-w-0 truncate">{i.name}</span>
                <span
                  className={`shrink-0 tabular-nums ${i.state === "done" ? "text-green" : bad ? "text-red" : i.state === "exists" ? "text-amber" : "text-ink-muted"}`}
                >
                  {stateText(i)}
                </span>
              </div>
              <div className="mt-2">
                <Meter
                  label={`${i.name} upload`}
                  value={i.state === "done" ? 100 : i.progress * 100}
                  tone={i.state === "done" ? "green" : bad ? "red" : i.state === "exists" ? "amber" : "brand"}
                />
              </div>
              {(i.state === "error" || i.state === "exists" || (bad && i.error)) && (
                <div className="mt-1.5 flex flex-wrap items-center gap-3 text-xs">
                  {i.error && <span className="text-red">{i.error}</span>}
                  {i.state === "error" && <LinkButton onClick={() => onRetry(i)}>Retry</LinkButton>}
                  {i.state === "exists" && <LinkButton onClick={() => onReplace(i)}>Replace it</LinkButton>}
                </div>
              )}
            </li>
          );
        })}
      </ul>
    </Card>
  );
}
