import { useMutation, useQueryClient } from "@tanstack/react-query";
import { FormEvent, useContext, useRef, useState } from "react";
import { Upload } from "lucide-react";
import { api, errorMessage, Site } from "../../../api";
import { Alert, Button, Checkbox, Field, Modal, ShownSecrets } from "../../../components/ui";
import { formatBytes } from "../../../format";
import { EngineContext, PrefixedInput } from "./common";

export function CreateDatabase({
  site,
  onCreated,
  onClose,
}: {
  site: Site;
  onCreated: (s: ShownSecrets) => void;
  onClose: () => void;
}) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const [name, setName] = useState("");
  const [withUser, setWithUser] = useState(true);
  const create = useMutation({
    mutationFn: () => api.createDatabase(site.id, name, withUser ? name : "", engine),
    onSuccess: (r) => {
      void qc.invalidateQueries({ queryKey: ["databases", site.id] });
      if (r.user && r.password) {
        onCreated({
          title: `Database ${r.name} is ready`,
          items: [
            { label: "Database", value: r.name },
            { label: "User", value: r.user },
            { label: "Password", value: r.password, secret: true },
            { label: "Host", value: "localhost" },
          ],
        });
      }
      onClose();
    },
  });
  const submit = (e: FormEvent) => {
    e.preventDefault();
    create.mutate();
  };
  return (
    <Modal
      title="New database"
      description="Each name starts with the site's ID so databases of different sites never clash."
      onClose={onClose}
    >
      <form onSubmit={submit} className="space-y-5">
        <PrefixedInput
          label="Database name"
          prefix={`${site.slug}_`}
          value={name}
          onChange={setName}
          autoFocus
          hint="Lowercase letters, digits and _."
        />
        <Checkbox
          label={`Also create a user ${site.slug}_${name || "…"} with a strong password`}
          checked={withUser}
          onChange={setWithUser}
        />
        {create.isError && <Alert>{errorMessage(create.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button type="submit" disabled={!name || create.isPending}>
            Create database
          </Button>
        </div>
      </form>
    </Modal>
  );
}

export function ImportDatabase({ site, db, onClose }: { site: Site; db: string; onClose: () => void }) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File>();
  const [progress, setProgress] = useState(0);
  const run = useMutation({
    mutationFn: (f: File) => api.importDatabase(site.id, db, f, setProgress, engine),
    onSuccess: () => void qc.invalidateQueries({ queryKey: ["databases", site.id] }),
  });
  const pct = Math.round(progress * 100);
  return (
    <Modal
      title={`Import into ${db}`}
      description="Upload a .sql or .sql.gz file. Its statements run with access to this database only."
      onClose={() => !run.isPending && onClose()}
    >
      <div className="space-y-4">
        <input
          ref={input}
          type="file"
          accept=".sql,.gz,application/sql,application/gzip"
          className="hidden"
          onChange={(e) => {
            setFile(e.target.files?.[0]);
            run.reset();
            setProgress(0);
          }}
        />
        <button
          type="button"
          disabled={run.isPending}
          onClick={() => input.current?.click()}
          className="flex w-full flex-col items-center gap-2 rounded-control border border-dashed border-line-strong bg-surface-sunken px-4 py-8 text-sm text-ink-muted hover:border-accent hover:text-ink disabled:opacity-50"
        >
          <Upload size={20} aria-hidden />
          {file ? (
            <span>
              <span className="font-medium text-ink">{file.name}</span> · {formatBytes(file.size)}
            </span>
          ) : (
            "Choose a file"
          )}
        </button>
        {run.isPending && (
          <div>
            <div className="mb-1 flex justify-between text-xs text-ink-muted">
              <span>{pct < 100 ? "Uploading…" : "Importing… this can take a while for big files"}</span>
              <span className="tabular-nums">{pct}%</span>
            </div>
            <div
              className="h-1.5 overflow-hidden rounded-pill bg-surface-raised"
              role="progressbar"
              aria-valuenow={pct}
              aria-valuemin={0}
              aria-valuemax={100}
            >
              <div className="h-full rounded-pill bg-accent transition-[width]" style={{ width: `${pct}%` }} />
            </div>
          </div>
        )}
        {run.isError && <Alert>{errorMessage(run.error)}</Alert>}
        {run.isSuccess && (
          <Alert tone="success">
            Imported {formatBytes(run.data.bytes)} of SQL into {db}.
          </Alert>
        )}
        <Alert tone="warning">Tables in the file replace tables with the same name in {db}.</Alert>
        <div className="flex justify-end gap-2">
          <Button variant="ghost" disabled={run.isPending} onClick={onClose}>
            {run.isSuccess ? "Close" : "Cancel"}
          </Button>
          {!run.isSuccess && (
            <Button disabled={!file || run.isPending} onClick={() => file && run.mutate(file)}>
              <Upload size={16} aria-hidden /> Import
            </Button>
          )}
        </div>
      </div>
    </Modal>
  );
}

export function DropDatabase({ site, db, onClose }: { site: Site; db: string; onClose: () => void }) {
  const qc = useQueryClient();
  const engine = useContext(EngineContext);
  const [confirm, setConfirm] = useState("");
  const drop = useMutation({
    mutationFn: () => api.dropDatabase(site.id, db, engine),
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["databases", site.id] });
      onClose();
    },
  });
  return (
    <Modal
      title={`Delete ${db}?`}
      description="All tables and data in this database are deleted permanently. Export it first if you may need it."
      onClose={onClose}
    >
      <div className="space-y-4">
        <Field
          label={`Type ${db} to confirm`}
          value={confirm}
          onChange={(e) => setConfirm(e.target.value)}
          autoFocus
          autoComplete="off"
        />
        {drop.isError && <Alert>{errorMessage(drop.error)}</Alert>}
        <div className="flex justify-end gap-2">
          <Button variant="ghost" onClick={onClose}>
            Cancel
          </Button>
          <Button variant="danger" disabled={confirm !== db || drop.isPending} onClick={() => drop.mutate()}>
            Delete database
          </Button>
        </div>
      </div>
    </Modal>
  );
}
