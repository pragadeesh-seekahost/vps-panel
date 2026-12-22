import { api, type FileEntry, type Site } from "../../../api";
import { LinkButton, TableScroll, Td, Th } from "../../../components/ui";
import { formatBytes } from "../../../format";
import type { Dialog } from "./FileDialogs";
import { MenuItem, RowMenu } from "./RowMenu";
import { formatMtime, isArchive, isProbablyText, join, parentOf, permString } from "./paths";

const check = "h-4 w-4 rounded accent-brand";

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
  const editable = (e: FileEntry) => canEdit && e.type === "file" && isProbablyText(e) && e.size <= 2 * 1024 * 1024;
  return (
    <TableScroll label="Files" bleed>
      <table className="w-full min-w-[640px]">
        <thead className="border-b border-line">
          <tr>
            <Th className="w-10">
              <input
                type="checkbox"
                aria-label="Select all"
                className={check}
                checked={allSelected}
                onChange={() => setSelected(allSelected ? new Set() : new Set(entries.map((e) => e.name)))}
              />
            </Th>
            <Th>Name</Th>
            <Th right>Size</Th>
            <Th>Modified</Th>
            <Th>Permissions</Th>
            <Th right>
              <span className="sr-only">Actions</span>
            </Th>
          </tr>
        </thead>
        <tbody className="divide-y divide-line">
          {cwd && (
            <tr className="cursor-pointer hover:bg-surface-muted/60" onClick={() => navigate(parentOf(cwd))}>
              <Td className="w-10">{null}</Td>
              <Td className="text-ink-muted" colSpan={5}>
                ../
              </Td>
            </tr>
          )}
          {entries.map((e) => {
            const p = join(cwd, e.name);
            const sel = selected.has(e.name);
            return (
              <tr
                key={e.name}
                className={sel ? "bg-brand-tint/60" : "hover:bg-surface-muted/60"}
                onDoubleClick={() => open(e)}
              >
                <Td className="w-10">
                  <input
                    type="checkbox"
                    aria-label={`Select ${e.name}`}
                    className={check}
                    checked={sel}
                    onChange={() => toggle(e.name)}
                  />
                </Td>
                <Td className="max-w-0">
                  <button
                    type="button"
                    onClick={() => open(e)}
                    className={`flex min-w-0 max-w-full items-baseline gap-2 text-left hover:underline ${e.type === "dir" ? "font-medium text-brand-strong" : ""}`}
                  >
                    <span className="truncate">
                      {e.name}
                      {e.type === "dir" && "/"}
                    </span>
                    {e.type === "symlink" && <span className="truncate text-xs text-ink-faint">to {e.target}</span>}
                  </button>
                </Td>
                <Td right className="whitespace-nowrap tabular-nums text-ink-muted">
                  {e.type === "file" ? formatBytes(e.size) : "–"}
                </Td>
                <Td className="whitespace-nowrap text-ink-muted">{formatMtime(e.mtime)}</Td>
                <Td className="whitespace-nowrap">
                  <button
                    type="button"
                    className="font-mono text-[13px] text-ink-muted hover:text-ink"
                    title={e.mode}
                    onClick={() => canEdit && e.type !== "symlink" && setDialog({ kind: "chmod", entry: e })}
                  >
                    {permString(e.mode, e.type === "dir")}
                  </button>
                </Td>
                <Td right className="whitespace-nowrap py-1.5">
                  <span className="inline-flex items-center gap-1">
                    <LinkButton className="px-2" onClick={() => open(e)}>
                      {e.type === "dir" ? "Open" : editable(e) ? "Edit" : "Download"}
                    </LinkButton>
                    <RowMenu>
                      {e.type === "file" && (
                        <MenuItem
                          label="Download"
                          onClick={() => (window.location.href = api.fileDownloadURL(site.id, p))}
                        />
                      )}
                      {e.type === "dir" && (
                        <MenuItem
                          label="Download as zip"
                          onClick={() => (window.location.href = api.zipDownloadURL(site.id, [p]))}
                        />
                      )}
                      {canEdit && (
                        <>
                          {isArchive(e.name) && (
                            <MenuItem label="Extract here" onClick={() => setDialog({ kind: "extract", entry: e })} />
                          )}
                          <MenuItem label="Rename" onClick={() => setDialog({ kind: "rename", entry: e })} />
                          <MenuItem label="Move" onClick={() => setDialog({ kind: "move", paths: [p], copy: false })} />
                          <MenuItem label="Copy" onClick={() => setDialog({ kind: "move", paths: [p], copy: true })} />
                          {e.type !== "symlink" && (
                            <MenuItem label="Permissions" onClick={() => setDialog({ kind: "chmod", entry: e })} />
                          )}
                          <MenuItem label="Delete" danger onClick={() => setDialog({ kind: "delete", paths: [p] })} />
                        </>
                      )}
                    </RowMenu>
                  </span>
                </Td>
              </tr>
            );
          })}
        </tbody>
      </table>
      {loaded && entries.length === 0 && (
        <p className="px-6 py-6 text-sm text-ink-muted">This folder is empty. Drop files here or use Upload.</p>
      )}
      {loading && <p className="px-6 py-6 text-sm text-ink-muted">Loading…</p>}
    </TableScroll>
  );
}
