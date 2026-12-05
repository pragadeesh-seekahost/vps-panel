import { useMutation } from "@tanstack/react-query";
import { useState } from "react";
import { CornerUpRight, Plus, Trash2 } from "lucide-react";
import { api, errorMessage, Redirect, Site } from "../../api";
import { Alert, Button, Card, EmptyState } from "../../components/ui";
import { useCanEdit } from "../../session";

const inputClass =
  "block h-10 w-full min-w-0 rounded-control border border-line bg-white px-3 text-sm text-ink placeholder:text-ink-faint transition-colors hover:border-line-strong focus:border-accent focus:outline-none focus:ring-4 focus:ring-accent/15";

type Row = Redirect & { key: number };

let nextKey = 1;
const toRows = (rs: Redirect[]): Row[] => rs.map((r) => ({ ...r, key: nextKey++ }));
const same = (a: Redirect[], b: Redirect[]) =>
  a.length === b.length &&
  a.every((r, i) => {
    const o = b[i];
    return !!o && r.from === o.from && r.to === o.to && r.code === o.code;
  });

/** Redirects: old paths of the site sent to new pages or other addresses. */
export default function Redirects({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const canEdit = useCanEdit();
  const [rows, setRows] = useState<Row[]>(() => toRows(site.redirects ?? []));
  const saved = site.redirects ?? [];
  const current = rows.map(({ from, to, code }) => ({ from, to, code }));
  const dirty = !same(current, saved);
  const save = useMutation({
    mutationFn: () =>
      api.updateRedirects(
        site.id,
        current.filter((r) => r.from.trim() || r.to.trim()),
      ),
    onSuccess: (r) => onJob(r.job.id),
  });
  const set = (key: number, patch: Partial<Redirect>) =>
    setRows((rs) => rs.map((r) => (r.key === key ? { ...r, ...patch } : r)));
  const add = () => setRows((rs) => [...rs, { key: nextKey++, from: "", to: "", code: 301 }]);

  return (
    <Card
      title="Redirects"
      info="Send visitors from an old path of this site to a new page or another address. 301 is permanent (search engines move to the new address); 302 is temporary. The path matches with or without a trailing slash, and the visitor's ?query is kept."
      actions={
        canEdit && (
          <Button variant="secondary" size="sm" onClick={add} disabled={site.busy || rows.length >= 500}>
            <Plus size={14} aria-hidden /> Add redirect
          </Button>
        )
      }
    >
      {rows.length === 0 ? (
        <EmptyState icon={<CornerUpRight size={22} aria-hidden />} title="No redirects">
          {canEdit
            ? "Add one to send an old address, such as /old-page, somewhere new."
            : "Nothing on this site is redirected."}
        </EmptyState>
      ) : (
        <div className="space-y-2">
          <div className="hidden grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_11rem_2.5rem] gap-2 px-1 text-xs font-medium text-ink-muted md:grid">
            <span>From (path on this site)</span>
            <span>To (path or full address)</span>
            <span>Type</span>
            <span />
          </div>
          {rows.map((r, i) => (
            <div
              key={r.key}
              className="grid gap-2 rounded-control border border-line bg-surface-sunken p-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_11rem_2.5rem] md:border-0 md:bg-transparent md:p-0"
            >
              <input
                className={inputClass}
                aria-label={`Redirect ${i + 1}: from`}
                placeholder="/old-page"
                value={r.from}
                disabled={!canEdit}
                onChange={(e) => set(r.key, { from: e.target.value })}
              />
              <input
                className={inputClass}
                aria-label={`Redirect ${i + 1}: to`}
                placeholder="/new-page or https://example.com/page"
                value={r.to}
                disabled={!canEdit}
                onChange={(e) => set(r.key, { to: e.target.value })}
              />
              <select
                className={inputClass}
                aria-label={`Redirect ${i + 1}: type`}
                value={r.code}
                disabled={!canEdit}
                onChange={(e) => set(r.key, { code: Number(e.target.value) })}
              >
                <option value={301}>301 permanent</option>
                <option value={302}>302 temporary</option>
              </select>
              {canEdit && (
                <button
                  type="button"
                  className="flex h-10 w-10 items-center justify-center rounded-control text-ink-muted hover:bg-bad/10 hover:text-bad-ink"
                  aria-label={`Remove redirect ${i + 1}`}
                  onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}
                >
                  <Trash2 size={16} aria-hidden />
                </button>
              )}
            </div>
          ))}
        </div>
      )}
      {save.isError && (
        <div className="mt-4">
          <Alert>{errorMessage(save.error)}</Alert>
        </div>
      )}
      {canEdit && (dirty || rows.length > 0) && (
        <div className="mt-5 flex flex-wrap items-center gap-3">
          <Button disabled={!dirty || save.isPending || site.busy} onClick={() => save.mutate()}>
            Save redirects
          </Button>
          {dirty && (
            <Button variant="ghost" onClick={() => setRows(toRows(saved))}>
              Undo changes
            </Button>
          )}
          <span className="text-xs text-ink-faint">
            Checked by the web server before it is used; if it is rejected, nothing changes.
          </span>
        </div>
      )}
    </Card>
  );
}
