import { api, ApiError, type FileEntry, type Site } from "../../../api";
import { Button, Modal } from "../../../components/ui";
import { EditorDialog } from "./EditorDialog";
import { PermissionsDialog } from "./PermissionsDialog";
import { PromptDialog } from "./PromptDialog";
import { baseOf, join } from "./paths";

export type Dialog =
  | { kind: "mkdir" }
  | { kind: "newfile" }
  | { kind: "rename"; entry: FileEntry }
  | { kind: "move"; paths: string[]; copy: boolean }
  | { kind: "compress"; paths: string[] }
  | { kind: "extract"; entry: FileEntry }
  | { kind: "chmod"; entry: FileEntry }
  | { kind: "delete"; paths: string[] }
  | { kind: "edit"; path: string };

/** The dialog that is open, if any, for an action on the folder's files. */
export function FileDialogs({
  dialog,
  site,
  cwd,
  op,
  close,
  setDialog,
  clearSelection,
  refresh,
  tryOp,
}: {
  dialog: Dialog | undefined;
  site: Site;
  cwd: string;
  op: (b: Parameters<typeof api.fileOp>[1]) => Promise<unknown>;
  close: () => void;
  setDialog: (d: Dialog) => void;
  clearSelection: () => void;
  refresh: () => void;
  tryOp: (fn: () => Promise<unknown>) => void;
}) {
  return (
    <>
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
            await api.fileOp(site.id, { op: "mkdir", path: target }).catch((e: unknown) => {
              if (!(e instanceof ApiError && e.status === 409)) throw e;
            });
            for (const p of dialog.paths)
              await api.fileOp(site.id, {
                op: dialog.copy ? "copy" : "rename",
                path: p,
                to: join(target, baseOf(p)),
              });
            clearSelection();
            refresh();
          }}
          onClose={close}
        />
      )}
      {dialog?.kind === "compress" && (
        <PromptDialog
          title="Compress to zip"
          label="Archive name"
          initial={dialog.paths.length === 1 ? `${baseOf(dialog.paths[0]!)}.zip` : "archive.zip"}
          submitLabel="Compress"
          onSubmit={async (v) => {
            await op({
              op: "compress",
              paths: dialog.paths,
              to: join(cwd, v.endsWith(".zip") ? v : `${v}.zip`),
            });
            clearSelection();
          }}
          onClose={close}
        />
      )}
      {dialog?.kind === "extract" && (
        <PromptDialog
          title={`Extract ${dialog.entry.name}`}
          label="Into folder"
          initial={join(cwd, dialog.entry.name.replace(/\.(zip|tar\.gz|tgz|tar)$/i, ""))}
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
          onSubmit={(mode) => op({ op: "chmod", path: join(cwd, dialog.entry.name), mode })}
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
                  clearSelection();
                })
              }
            >
              Delete permanently
            </Button>
          </div>
        </Modal>
      )}
      {dialog?.kind === "edit" && <EditorDialog site={site} path={dialog.path} onClose={close} onSaved={refresh} />}
    </>
  );
}
