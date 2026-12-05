import { useEffect, useMemo, useState } from "react";
import { ChevronRight, Search } from "lucide-react";
import { Card } from "../components/ui";
import { useHelp } from "../help/Help";
import { search } from "../help/search";
import { categories } from "../help/types";

/** Help lists every guide by topic; a guide opens beside the page. */
export default function Help() {
  const { articles, open, article, load } = useHelp();
  useEffect(load, [load]);
  const [query, setQuery] = useState("");
  const found = useMemo(() => (query.trim() ? search(articles, query, 30) : null), [articles, query]);
  const groups = categories
    .map((c) => ({
      category: c,
      items: articles.filter((a) => a.category === c),
    }))
    .filter((g) => g.items.length > 0);

  const row = (a: (typeof articles)[number]) => (
    <li key={a.id}>
      <button
        type="button"
        onClick={() => open(a.id)}
        aria-current={article?.id === a.id ? "true" : undefined}
        className="group flex w-full items-start justify-between gap-3 rounded-control px-3 py-2.5 text-left hover:bg-surface-raised aria-[current=true]:bg-accent/15"
      >
        <span className="min-w-0">
          <span className="block text-sm font-medium text-ink">{a.title}</span>
          <span className="mt-0.5 line-clamp-2 block text-xs text-ink-muted">{a.summary}</span>
        </span>
        <ChevronRight size={16} className="mt-[3px] shrink-0 text-ink-faint group-hover:text-ink" aria-hidden />
      </button>
    </li>
  );

  return (
    <div className="space-y-5">
      <label className="relative block max-w-xl">
        <Search
          size={18}
          className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-ink-faint"
          aria-hidden
        />
        <input
          type="search"
          aria-label="Filter the guides"
          placeholder="Filter the guides, for example “HTTPS” or “backup”"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          className="block h-11 w-full rounded-control border border-line bg-surface-sunken pl-11 pr-3.5 text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
        />
      </label>

      {found ? (
        <Card
          title={found.length ? `${found.length} matching guide${found.length === 1 ? "" : "s"}` : "No matching guide"}
        >
          {found.length === 0 ? (
            <p className="text-sm text-ink-muted">
              Try another word, or download a support file on the Overview page and send it to SeekaHost support.
            </p>
          ) : (
            <ul className="-mx-3 space-y-0.5">{found.map(row)}</ul>
          )}
        </Card>
      ) : (
        <div className="grid grid-cols-1 gap-5 xl:grid-cols-2">
          {groups.map((g, i) => {
            // Side by side in pairs: the longer list takes its neighbour's
            // height and scrolls (contain: size keeps it from setting the row).
            const other = groups[i % 2 === 0 ? i + 1 : i - 1];
            const longer = !!other && g.items.length > other.items.length;
            return (
              <Card
                key={g.category}
                title={g.category}
                fill={longer}
                className={longer ? "xl:min-h-[280px] xl:[contain:size]" : ""}
              >
                <ul className={`-mx-3 -mt-2 space-y-0.5 ${longer ? "min-h-0 flex-1 overflow-y-auto pr-1" : ""}`}>
                  {g.items.map(row)}
                </ul>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}
