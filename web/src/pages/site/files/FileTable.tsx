import { api, type FileEntry, type Site } from "../../../api";
import { EmptyState } from "../../../components/ui";
import { formatBytes } from "../../../format";
import { Copy, Download, Folder, FolderInput, Lock, PackageOpen, Pencil, Trash2 } from "lucide-react";
import type { Dialog } from "./FileDialogs";
import { MenuItem, RowMenu } from "./RowMenu";
import { fileIcon, formatMtime, isArchive, isProbablyText, join, parentOf, permString } from "./paths";

/** The folder's entries, with a menu of actions on each. */
export function FileTable({
  site,
  cwd,
  entries,
  selected,
  setSelected,
  canEdit,
  loaded,
  loading,
  navigate,
  open,
  setDialog,
}: {
  site: Site;
  cwd: string;
  entries: FileEntry[];
  selected: Set<string>;
  setSelected: (s: Set<string>) => void;
  canEdit: boolean;
  loaded: boolean;
  loading: boolean;
  navigate: (path: string) => void;
  open: (e: FileEntry) => void;
  setDialog: (d: Dialog) => void;
}) {
  const allSelected = entries.length > 0 && entries.every((e) => selected.has(e.name));
  const toggle = (name: string) => {
    const s = new Set(selected);
    if (s.has(name)) s.delete(name);
    else s.add(name);
    setSelected(s);
  };
  return (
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
      {loaded && entries.length === 0 && (
        <EmptyState icon={<Folder size={22} aria-hidden />} title="This folder is empty">
          Drop files here or use Upload.
        </EmptyState>
      )}
      {loading && <p className="px-3 py-6 text-sm text-ink-muted">Loading…</p>}
    </div>
  );
}
