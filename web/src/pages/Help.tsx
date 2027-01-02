import { useEffect, useMemo, useState } from "react";
import { ChevronRight, LifeBuoy } from "lucide-react";
import { Alert, Button, Card, LinkButton, PageHeader, Row, SearchBox } from "../components/ui";
import { useHelp } from "../help/Help";
import { search } from "../help/search";
import { Article, categories } from "../help/types";
import { supportFileText, useSupportFile } from "./overview/Cards";

/** How many guides a category card lists before "Show all". */
const SHOWN = 5;

function Guides({ items, columns = false }: { items: Article[]; columns?: boolean }) {
  const { open, article } = useHelp();
  return (
    <ul
      className={
        columns
          ? "grid grid-cols-1 gap-x-10 md:grid-cols-2 [&>li]:border-b [&>li]:border-line"
          : "-my-2.5 divide-y divide-line"
      }
    >
      {items.map((a) => (
        <li key={a.id}>
          <button
            type="button"
            onClick={() => open(a.id)}
            aria-current={article?.id === a.id ? "true" : undefined}
            className="group flex w-full items-center justify-between gap-3 py-2.5 text-left text-sm hover:text-brand-strong aria-[current=true]:text-brand-strong"
          >
            <span className="min-w-0">{a.title}</span>
            <ChevronRight size={16} className="shrink-0 text-ink-faint group-hover:text-brand-strong" aria-hidden />
          </button>
        </li>
      ))}
    </ul>
  );
}

function Category({ name, items }: { name: string; items: Article[] }) {
  const [all, setAll] = useState(false);
  return (
    <Card title={name} actions={<span className="text-sm text-ink-faint">{items.length}</span>}>
      <Guides items={all ? items : items.slice(0, SHOWN)} />
      {items.length > SHOWN && (
        <div className="mt-5">
          <LinkButton onClick={() => setAll(!all)}>{all ? "Show fewer" : `Show all ${items.length}`}</LinkButton>
        </div>
      )}
    </Card>
  );
}

export default function Help() {
  const { articles, load } = useHelp();
  useEffect(load, [load]);
  const file = useSupportFile();
  const [query, setQuery] = useState("");
  const found = useMemo(() => (query.trim() ? search(articles, query, 30) : null), [articles, query]);
  const groups = categories
    .map((c) => ({ name: c, items: articles.filter((a) => a.category === c) }))
    .filter((g) => g.items.length > 0);
  const [start, ...rest] = groups;

  return (
    <>
      <PageHeader title="Help" />
      <SearchBox
        label="Filter the guides"
        placeholder="Filter the guides, for example “HTTPS” or “backup”"
        value={query}
        onChange={setQuery}
        className="max-w-2xl"
      />
      <Row className="xl:grid-cols-12">
        {found ? (
          <Card
            className="xl:col-span-8"
            title={
              found.length ? `${found.length} matching guide${found.length === 1 ? "" : "s"}` : "No matching guide"
            }
          >
            {found.length === 0 ? (
              <p className="text-sm text-ink-muted">Try another word, or send support the file on the right.</p>
            ) : (
              <Guides items={found} columns />
            )}
          </Card>
        ) : (
          start && (
            <Card
              className="xl:col-span-8"
              title={start.name}
              actions={
                <span className="text-sm text-ink-faint">
                  {start.items.length} guide{start.items.length === 1 ? "" : "s"}
                </span>
              }
            >
              <Guides items={start.items} columns />
            </Card>
          )
        )}
        <Card
          className="xl:col-span-4"
          follow
          wash="brand"
          title="Need help?"
          icon={<LifeBuoy />}
          bodyClass="flex flex-col"
        >
          <p className="text-sm text-ink-muted">{supportFileText}</p>
          {file.error && (
            <div className="mt-4">
              <Alert>{file.error}</Alert>
            </div>
          )}
          <div className="mt-auto pt-5">
            <Button disabled={file.busy} onClick={file.download}>
              {file.busy ? "Collecting… (up to a minute)" : "Download support file"}
            </Button>
          </div>
        </Card>
      </Row>
      {!found && (
        <div className="mt-6 grid grid-cols-1 gap-6 md:grid-cols-2 xl:grid-cols-3">
          {rest.map((g) => (
            <Category key={g.name} name={g.name} items={g.items} />
          ))}
        </div>
      )}
    </>
  );
}
