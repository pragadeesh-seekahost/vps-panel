import { useMutation, useQuery } from "@tanstack/react-query";
import { useState } from "react";
import { CornerUpRight, FileQuestion } from "lucide-react";
import { api, errorMessage, Redirect, Site } from "../../api";
import { Alert, Button, Card, LinkButton, PlainInput, Row as GridRow } from "../../components/ui";
import { useCanEdit } from "../../session";

const nf = new Intl.NumberFormat();
const cols = "md:grid-cols-[minmax(0,1fr)_minmax(0,1.4fr)_11rem_4rem]";

type Row = Redirect & { key: number };

let nextKey = 1;
const toRows = (rs: Redirect[]): Row[] => rs.map((r) => ({ ...r, key: nextKey++ }));
const same = (a: Redirect[], b: Redirect[]) =>
  a.length === b.length &&
  a.every((r, i) => {
    const o = b[i];
    return !!o && r.from === o.from && r.to === o.to && r.code === o.code;
  });

export default function Redirects({ site, onJob }: { site: Site; onJob: (id: string) => void }) {
  const canEdit = useCanEdit();
  const [rows, setRows] = useState<Row[]>(() => toRows(site.redirects));
  const saved = site.redirects;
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

  const stats = useQuery({
    queryKey: ["site-stats", site.id, "7d"],
    queryFn: () => api.siteStats(site.id, "7d"),
  });
  const redirected = new Set(rows.map((r) => r.from.trim().replace(/\/$/, "")));
  const missing = (stats.data?.top.not_found ?? []).filter((e) => !redirected.has(e.key.replace(/\/$/, "")));
  const redirectFrom = (path: string) => setRows((rs) => [...rs, { key: nextKey++, from: path, to: "", code: 301 }]);

  return (
    <GridRow className="xl:grid-cols-12">
      <Card
        className="xl:col-span-8"
        title="Redirects"
        icon={<CornerUpRight />}
        actions={
          canEdit && (
            <Button variant="secondary" size="sm" onClick={add} disabled={site.busy || rows.length >= 500}>
              Add redirect
            </Button>
          )
        }
      >
        {rows.length === 0 ? (
          <p className="text-sm text-ink-muted">
            {canEdit
              ? "No redirects. Add one to send an old address, such as /old-page, somewhere new."
              : "Nothing on this site is redirected."}
          </p>
        ) : (
          <>
            <div className={`hidden gap-3 pb-2 text-xs text-ink-faint md:grid ${cols}`}>
              <span>From (path on this site)</span>
              <span>To (path or full address)</span>
              <span>Type</span>
              <span />
            </div>
            <ul className="space-y-3">
              {rows.map((r, i) => (
                <li key={r.key} className={`grid grid-cols-1 items-center gap-3 ${cols}`}>
                  <PlainInput
                    aria-label={`Redirect ${i + 1}: from`}
                    placeholder="/old-page"
                    value={r.from}
                    disabled={!canEdit}
                    onChange={(e) => set(r.key, { from: e.target.value })}
                  />
                  <PlainInput
                    aria-label={`Redirect ${i + 1}: to`}
                    placeholder="/new-page or https://example.com/page"
                    value={r.to}
                    disabled={!canEdit}
                    onChange={(e) => set(r.key, { to: e.target.value })}
                  />
                  <select
                    className="h-10 min-w-0 rounded-control border-card border-edge bg-surface px-3 text-sm text-ink hover:border-line-strong focus:border-brand focus:outline-none"
                    aria-label={`Redirect ${i + 1}: type`}
                    value={r.code}
                    disabled={!canEdit}
                    onChange={(e) => set(r.key, { code: Number(e.target.value) })}
                  >
                    <option value={301}>301 Permanent</option>
                    <option value={302}>302 Temporary</option>
                  </select>
                  {canEdit && (
                    <LinkButton
                      tone="red"
                      aria-label={`Remove redirect ${i + 1}`}
                      onClick={() => setRows((rs) => rs.filter((x) => x.key !== r.key))}
                    >
                      Remove
                    </LinkButton>
                  )}
                </li>
              ))}
            </ul>
          </>
        )}
        {save.isError && (
          <div className="mt-4">
            <Alert>{errorMessage(save.error)}</Alert>
          </div>
        )}
        {canEdit && (dirty || rows.length > 0) && (
          <div className="mt-6 flex flex-wrap items-center gap-4">
            <Button disabled={!dirty || save.isPending || site.busy} onClick={() => save.mutate()}>
              Save redirects
            </Button>
            {dirty && (
              <Button variant="secondary" onClick={() => setRows(toRows(saved))}>
                Undo changes
              </Button>
            )}
            <span className="text-sm text-ink-muted">
              301 is permanent, 302 temporary. The visitor&apos;s ?query is kept.
            </span>
          </div>
        )}
      </Card>
      <Card
        className="xl:col-span-4"
        follow
        wash={missing.length > 0 ? "warm" : "brand"}
        title="Pages not found (404)"
        icon={<FileQuestion />}
        actions={<span className="text-sm text-ink-faint">7 days</span>}
      >
        {stats.data && missing.length === 0 && (
          <p className="text-sm text-ink-muted">No missing pages were asked for.</p>
        )}
        <ul className="-my-3 divide-y divide-line">
          {missing.map((e) => (
            <li key={e.key} className="flex items-center justify-between gap-3 py-3 text-sm">
              <span className="min-w-0 truncate" title={e.key}>
                {e.key}
              </span>
              <span className="flex shrink-0 items-center gap-4">
                <span className="tabular-nums text-ink-muted">{nf.format(e.count)}</span>
                {canEdit && (
                  <LinkButton disabled={site.busy || rows.length >= 500} onClick={() => redirectFrom(e.key)}>
                    Redirect
                  </LinkButton>
                )}
              </span>
            </li>
          ))}
        </ul>
      </Card>
    </GridRow>
  );
}
