import { ChecksumReport, WPItem } from "../../../api";
import { Badge, LinkButton, TableScroll, Td, Th } from "../../../components/ui";

function statusBadge(i: WPItem) {
  if (i.status === "active" || i.status === "active-network") return <Badge tone="green">Active</Badge>;
  if (i.status === "must-use") return <Badge>Must-use</Badge>;
  return <Badge>Inactive</Badge>;
}

export function PluginTable({
  items,
  canEdit,
  onUpdate,
  busy,
}: {
  items: WPItem[];
  canEdit: boolean;
  onUpdate: (name: string) => void;
  busy: boolean;
}) {
  if (items.length === 0) return <p className="text-sm text-ink-muted">No plugins installed.</p>;
  return (
    <TableScroll label="Plugins">
      <table className="w-full">
        <thead className="border-b border-line">
          <tr>
            <Th>Plugin</Th>
            <Th>Status</Th>
            <Th>Version</Th>
            <Th>Updates</Th>
            <Th right>
              <span className="sr-only">Action</span>
            </Th>
          </tr>
        </thead>
        <tbody className="divide-y divide-line">
          {items.map((i) => (
            <tr key={i.name}>
              <Td className="font-medium [overflow-wrap:anywhere]">{i.title || i.name}</Td>
              <Td>{statusBadge(i)}</Td>
              <Td className="tabular-nums text-ink-muted">{i.version || "–"}</Td>
              <Td className="whitespace-nowrap text-ink-muted">
                {i.update === "available" ? (
                  <Badge tone="amber">Update to {i.update_version}</Badge>
                ) : i.auto_update === "on" ? (
                  "Automatic"
                ) : (
                  "By hand"
                )}
              </Td>
              <Td right>
                {canEdit && i.update === "available" && (
                  <LinkButton disabled={busy} onClick={() => onUpdate(i.name)}>
                    Update
                  </LinkButton>
                )}
              </Td>
            </tr>
          ))}
        </tbody>
      </table>
    </TableScroll>
  );
}

export function ThemeList({ items }: { items: WPItem[] }) {
  if (items.length === 0) return <p className="text-sm text-ink-muted">No themes installed.</p>;
  return (
    <ul className="-my-3.5 divide-y divide-line">
      {items.map((t) => (
        <li key={t.name} className="flex items-center justify-between gap-4 py-3.5 text-sm">
          <span className="flex min-w-0 flex-wrap items-center gap-2.5">
            <span className="font-medium [overflow-wrap:anywhere]">{t.title || t.name}</span>
            {(t.status === "active" || t.status === "parent") && (
              <Badge tone="green">{t.status === "parent" ? "Parent" : "Active"}</Badge>
            )}
          </span>
          <span className="tabular-nums text-ink-muted">{t.version}</span>
        </li>
      ))}
    </ul>
  );
}

function FileList({ title, files, tone }: { title: string; files: string[]; tone: "red" | "muted" }) {
  if (files.length === 0) return null;
  return (
    <div className="mt-2">
      <div className={`text-xs font-medium ${tone === "red" ? "text-red" : "text-ink-muted"}`}>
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
      : "Some official files were changed or are missing; this can mean the site was hacked."
    : undefined;
  return (
    <div>
      <div className="flex items-center justify-between gap-3 text-sm">
        <span>{label}</span>
        {ok ? <Badge tone="green">All files match</Badge> : <Badge tone="red">Changed</Badge>}
      </div>
      {message && <p className="mt-1 text-xs text-red">{message}</p>}
      <FileList title="Changed" files={report.changed} tone="red" />
      <FileList title="Missing" files={report.missing} tone="red" />
      <FileList
        title="Not on the official list (check these if you did not add them)"
        files={report.extra}
        tone="muted"
      />
      {ok && report.detail && <p className="mt-1 text-xs text-ink-muted">{report.detail}</p>}
    </div>
  );
}
