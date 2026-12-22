import { ArrowUpCircle, CheckCircle2, ShieldCheck } from "lucide-react";
import { ChecksumReport, WPItem } from "../../../api";
import { Badge, Button } from "../../../components/ui";

export function ItemTable({
  items,
  kind,
  canEdit,
  onUpdate,
  busy,
}: {
  items: WPItem[];
  kind: "plugin" | "theme";
  canEdit: boolean;
  onUpdate: (names: string[]) => void;
  busy: boolean;
}) {
  const updates = items.filter((i) => i.update === "available");
  return (
    <>
      {items.length === 0 ? (
        <p className="text-sm text-ink-muted">No {kind}s installed.</p>
      ) : (
        <ul className="divide-y divide-line">
          {items.map((i) => (
            <li key={i.name} className="flex flex-wrap items-center justify-between gap-3 py-3">
              <div className="min-w-0">
                <div className="flex flex-wrap items-center gap-2 text-sm font-medium">
                  <span className="truncate">{i.title || i.name}</span>
                  {i.status === "active" || i.status === "active-network" ? (
                    <Badge tone="green">Active</Badge>
                  ) : i.status === "must-use" ? (
                    <Badge>Must-use</Badge>
                  ) : (
                    <Badge>Inactive</Badge>
                  )}
                  {i.update === "available" && <Badge tone="amber">Update to {i.update_version}</Badge>}
                </div>
                <div className="text-xs text-ink-muted">
                  {i.name} · version {i.version || "—"}
                  {kind === "plugin" && i.auto_update === "on" && " · updates automatically"}
                </div>
              </div>
              {canEdit && i.update === "available" && (
                <Button size="sm" variant="secondary" disabled={busy} onClick={() => onUpdate([i.name])}>
                  <ArrowUpCircle size={14} aria-hidden /> Update
                </Button>
              )}
            </li>
          ))}
        </ul>
      )}
      {canEdit && updates.length > 1 && (
        <div className="mt-3">
          <Button size="sm" disabled={busy} onClick={() => onUpdate(["*"])}>
            Update all {kind}s ({updates.length})
          </Button>
        </div>
      )}
    </>
  );
}

export function FileList({ title, files, tone }: { title: string; files: string[]; tone: "bad" | "muted" }) {
  if (files.length === 0) return null;
  return (
    <div className="mt-2">
      <div className={`text-xs font-medium ${tone === "bad" ? "text-red" : "text-ink-muted"}`}>
        {title} ({files.length})
      </div>
      <ul className="mt-1 max-h-40 overflow-auto font-mono text-xs text-ink-muted">
        {files.slice(0, 200).map((f) => (
          <li key={f} className="truncate">
            {f}
          </li>
        ))}
      </ul>
    </div>
  );
}

export function IntegrityRow({ label, report }: { label: string; report: ChecksumReport }) {
  const ok = report.ok;
  const message = !ok
    ? report.detail && report.changed.length + report.missing.length === 0
      ? report.detail
      : "some official files were changed or are missing; this can mean the site was hacked"
    : report.extra.length > 0
      ? "all official files match"
      : "all files match the official versions";
  return (
    <div className={`rounded-control border px-4 py-3 ${ok ? "border-green/30 bg-green/5" : "border-red/30 bg-red/10"}`}>
      <div className="flex items-center gap-2 text-sm font-medium">
        {ok ? (
          <CheckCircle2 size={16} className="text-green" aria-hidden />
        ) : (
          <ShieldCheck size={16} className="text-red" aria-hidden />
        )}
        {label}: {message}
      </div>
      <FileList title="Changed" files={report.changed} tone="red" />
      <FileList title="Missing" files={report.missing} tone="red" />
      <FileList
        title="Not on the official list (check these if you did not add them)"
        files={report.extra}
        tone="muted"
      />
      {ok && report.detail && <p className="mt-2 text-xs text-ink-muted">{report.detail}</p>}
    </div>
  );
}
