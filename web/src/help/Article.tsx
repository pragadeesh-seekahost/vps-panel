import { Fragment, ReactNode, useContext, useEffect, useRef } from "react";
import { AlertTriangle, ArrowLeft, BookOpen, Lightbulb, X } from "lucide-react";
import { navigate } from "../router";
import { type Article, type Block } from "./types";
import { HelpContext } from "./Help";

/** Inline renders **bold**, `code` and [text](/path) in article text. */
export function Inline({ text }: { text: string }) {
  const help = useContext(HelpContext);
  const parts: ReactNode[] = [];
  const re = /\*\*(.+?)\*\*|`(.+?)`|\[(.+?)\]\(([/#][^)]*)\)/g;
  let last = 0;
  let m: RegExpExecArray | null;
  while ((m = re.exec(text))) {
    if (m.index > last) parts.push(text.slice(last, m.index));
    if (m[1])
      parts.push(
        <strong key={m.index} className="font-semibold text-ink">
          {m[1]}
        </strong>,
      );
    else if (m[2])
      parts.push(
        <code key={m.index} className="rounded-md bg-surface-raised px-1.5 py-0.5 font-mono text-xs text-ink">
          {m[2]}
        </code>,
      );
    else {
      const to = m[4]!;
      parts.push(
        <button
          key={m.index}
          type="button"
          className="font-medium text-accent-strong hover:underline"
          onClick={() => (to.startsWith("#") ? help?.open(to.slice(1)) : navigate(to))}
        >
          {m[3]}
        </button>,
      );
    }
    last = re.lastIndex;
  }
  if (last < text.length) parts.push(text.slice(last));
  return (
    <>
      {parts.map((p, i) => (
        <Fragment key={i}>{p}</Fragment>
      ))}
    </>
  );
}

export function BlockView({ b }: { b: Block }) {
  if ("p" in b)
    return (
      <p>
        <Inline text={b.p} />
      </p>
    );
  if ("h" in b) return <h3 className="pt-2 text-sm font-semibold text-ink">{b.h}</h3>;
  if ("steps" in b)
    return (
      <ol className="space-y-3">
        {b.steps.map((s, i) => (
          <li key={i} className="flex gap-3">
            <span className="flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-accent/15 text-xs font-semibold text-accent-strong">
              {i + 1}
            </span>
            <span className="pt-0.5">
              <Inline text={s} />
            </span>
          </li>
        ))}
      </ol>
    );
  if ("list" in b)
    return (
      <ul className="space-y-2">
        {b.list.map((s, i) => (
          <li key={i} className="flex gap-3">
            <span className="mt-[9px] h-1.5 w-1.5 shrink-0 rounded-full bg-ink-faint" aria-hidden />
            <span>
              <Inline text={s} />
            </span>
          </li>
        ))}
      </ul>
    );
  if ("tip" in b)
    return (
      <div className="flex gap-3 rounded-control border border-accent/25 bg-accent/10 p-3.5 text-ink">
        <Lightbulb size={18} className="mt-0.5 shrink-0 text-accent-strong" aria-hidden />
        <p>
          <Inline text={b.tip} />
        </p>
      </div>
    );
  if ("warn" in b)
    return (
      <div className="flex gap-3 rounded-control border border-warn/30 bg-warn/10 p-3.5 text-ink">
        <AlertTriangle size={18} className="mt-0.5 shrink-0 text-warn" aria-hidden />
        <p>
          <Inline text={b.warn} />
        </p>
      </div>
    );
  return (
    <pre className="overflow-x-auto rounded-control border border-line bg-surface-sunken px-3.5 py-3 font-mono text-xs text-ink">
      {b.code}
    </pre>
  );
}

// ------------------------------------------------------------------ panel

/**
 * ArticlePanel shows one article beside the page, so the steps can be
 * followed in the panel while reading. It does not block the page.
 */
export function ArticlePanel({
  article,
  articles,
  canGoBack,
  onBack,
  onClose,
  onOpen,
}: {
  article: Article;
  articles: Article[];
  canGoBack: boolean;
  onBack: () => void;
  onClose: () => void;
  onOpen: (id: string) => void;
}) {
  const scroller = useRef<HTMLDivElement>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    scroller.current?.scrollTo({ top: 0 });
    heading.current?.focus();
  }, [article.id]);
  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === "Escape" && !(e.target instanceof HTMLInputElement) && onClose();
    document.addEventListener("keydown", esc);
    return () => document.removeEventListener("keydown", esc);
  }, [onClose]);
  const related = (article.related ?? [])
    .map((id) => articles.find((a) => a.id === id))
    .filter((a): a is Article => !!a);
  return (
    <aside
      aria-label="Help article"
      className="fixed inset-x-0 bottom-0 z-40 flex h-[78vh] flex-col rounded-t-card border border-line bg-surface lg:inset-y-0 lg:left-auto lg:right-0 lg:h-auto lg:w-[440px] lg:rounded-none lg:border-y-0 lg:border-r-0"
    >
      <header className="flex items-center justify-between gap-2 border-b border-line px-5 py-3">
        <div className="flex min-w-0 items-center gap-2 text-xs text-ink-muted">
          {canGoBack ? (
            <button
              type="button"
              onClick={onBack}
              className="inline-flex items-center gap-1.5 rounded-control px-2 py-1 font-medium hover:bg-surface-raised hover:text-ink"
            >
              <ArrowLeft size={14} aria-hidden /> Back
            </button>
          ) : (
            <span className="inline-flex items-center gap-1.5 px-2 py-1">
              <BookOpen size={14} aria-hidden /> {article.category}
            </span>
          )}
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close the article"
          className="flex h-9 w-9 items-center justify-center rounded-control text-ink-muted hover:bg-surface-raised hover:text-ink"
        >
          <X size={18} aria-hidden />
        </button>
      </header>
      <div ref={scroller} className="flex-1 overflow-y-auto px-6 pb-10 pt-5">
        <h2 ref={heading} tabIndex={-1} className="text-xl font-semibold text-ink outline-none">
          {article.title}
        </h2>
        <p className="mt-2 text-sm text-ink-muted">{article.summary}</p>
        <div className="mt-6 space-y-4 text-sm text-ink-muted">
          {article.body.map((b, i) => (
            <BlockView key={i} b={b} />
          ))}
        </div>
        {related.length > 0 && (
          <div className="mt-8 border-t border-line pt-5">
            <h3 className="text-sm font-semibold text-ink">Read next</h3>
            <ul className="mt-3 space-y-1">
              {related.map((r) => (
                <li key={r.id}>
                  <button
                    type="button"
                    onClick={() => onOpen(r.id)}
                    className="w-full rounded-control px-3 py-2 text-left text-sm text-accent-strong hover:bg-surface-raised"
                  >
                    {r.title}
                  </button>
                </li>
              ))}
            </ul>
          </div>
        )}
      </div>
    </aside>
  );
}

// ------------------------------------------------------------------ dock
