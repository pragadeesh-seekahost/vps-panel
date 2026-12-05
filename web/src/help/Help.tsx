import {
  createContext,
  Fragment,
  KeyboardEvent as ReactKeyboardEvent,
  ReactNode,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
} from "react";
import { AlertTriangle, ArrowLeft, BookOpen, Lightbulb, Search, Sparkles, X } from "lucide-react";
import { navigate, usePath } from "../router";
import { useIsAdmin } from "../session";
import { search } from "./search";
import type { Article, Block } from "./types";

// ------------------------------------------------------------------ state

interface HelpState {
  /** The article open in the side panel, if any. */
  article?: Article;
  open: (id: string) => void;
  close: () => void;
  /** Articles this account may read (empty until load is called). */
  articles: Article[];
  load: () => void;
}

const HelpContext = createContext<HelpState | null>(null);

export function useHelp(): HelpState {
  const ctx = useContext(HelpContext);
  if (!ctx) throw new Error("useHelp outside HelpProvider");
  return ctx;
}

export function HelpProvider({ children }: { children: ReactNode }) {
  const isAdmin = useIsAdmin();
  // The articles are loaded the first time help is used, not with the app.
  const [all, setAll] = useState<Article[]>([]);
  const loading = useRef(false);
  const load = useCallback(() => {
    if (loading.current) return;
    loading.current = true;
    import("./articles")
      .then((m) => setAll(m.allArticles))
      .catch(() => (loading.current = false));
  }, []);
  const articles = useMemo(() => all.filter((a) => isAdmin || !a.admin), [all, isAdmin]);
  const [history, setHistory] = useState<string[]>([]);
  const article = articles.find((a) => a.id === history[history.length - 1]);
  const open = useCallback(
    (id: string) => {
      load();
      setHistory((h) => (h[h.length - 1] === id ? h : [...h, id]));
    },
    [load],
  );
  const close = useCallback(() => setHistory([]), []);
  const back = useCallback(() => setHistory((h) => h.slice(0, -1)), []);
  const value = useMemo(() => ({ article, open, close, articles, load }), [article, open, close, articles, load]);
  return (
    <HelpContext.Provider value={value}>
      {children}
      {article && (
        <ArticlePanel
          article={article}
          canGoBack={history.length > 1}
          onBack={back}
          onClose={close}
          onOpen={open}
          articles={articles}
        />
      )}
    </HelpContext.Provider>
  );
}

// ------------------------------------------------------------------ text

/** Inline renders **bold**, `code` and [text](/path) in article text. */
function Inline({ text }: { text: string }) {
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

function BlockView({ b }: { b: Block }) {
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
function ArticlePanel({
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

/**
 * HelpDock is the search bar docked at the bottom of every page. Press \
 * to jump to it; matching articles appear above it and open beside the page.
 */
export function HelpDock() {
  const { open, articles, article, load } = useHelp();
  const [q, setQ] = useState("");
  const [focused, setFocused] = useState(false);
  const [active, setActive] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const results = useMemo(() => search(articles, q), [articles, q]);
  const showResults = focused && q.trim() !== "";

  // Full width when a page opens; once the page is scrolled it shrinks to a
  // small pill, and opens again on hover, focus or while there is a search.
  const path = usePath();
  const [scrolled, setScrolled] = useState(false);
  const [hover, setHover] = useState(false);
  useEffect(() => {
    const onScroll = () => setScrolled(window.scrollY > 80);
    onScroll();
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);
  useEffect(() => {
    setHover(false);
    setScrolled(window.scrollY > 80);
  }, [path]);
  const expanded = !scrolled || hover || focused || q !== "";

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      const typing = t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable);
      if (e.key === "\\" && !typing && !e.metaKey && !e.ctrlKey && !e.altKey) {
        e.preventDefault();
        input.current?.focus();
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);
  useEffect(() => setActive(0), [q]);

  const choose = (a: Article) => {
    open(a.id);
    setQ("");
    input.current?.blur();
  };
  const onKeyDown = (e: ReactKeyboardEvent<HTMLInputElement>) => {
    if (e.key === "ArrowDown") {
      e.preventDefault();
      setActive((i) => Math.min(i + 1, Math.max(0, results.length - 1)));
    } else if (e.key === "ArrowUp") {
      e.preventDefault();
      setActive((i) => Math.max(i - 1, 0));
    } else if (e.key === "Enter" && results[active]) {
      e.preventDefault();
      choose(results[active]!);
    } else if (e.key === "Escape") {
      setQ("");
      input.current?.blur();
    }
  };

  return (
    <div
      className={`pointer-events-none fixed inset-x-0 bottom-0 z-30 flex justify-center px-4 pb-5 pt-6 md:left-[84px] ${article ? "max-lg:hidden lg:right-[440px]" : ""}`}
    >
      <div
        className="pointer-events-auto relative transition-[width] duration-500 ease-[cubic-bezier(0.2,0.8,0.2,1)]"
        style={{ width: expanded ? "min(560px, 100%)" : "120px" }}
        onMouseEnter={() => setHover(true)}
        onMouseLeave={() => setHover(false)}
      >
        {showResults && (
          <div
            id="help-results"
            role="listbox"
            aria-label="Matching guides"
            className="page-enter absolute inset-x-0 bottom-full mb-2 overflow-hidden rounded-tile border border-white bg-white shadow-pop"
          >
            {results.length === 0 ? (
              <div className="px-4 py-3.5 text-sm text-ink-muted">
                No guide matches “{q.trim()}”. Try another word, or see all guides on the{" "}
                <button
                  type="button"
                  className="font-medium text-accent-strong hover:underline"
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => {
                    navigate("/help");
                    setQ("");
                    input.current?.blur();
                  }}
                >
                  Help page
                </button>
                .
              </div>
            ) : (
              <ul className="py-1.5">
                {results.map((a, i) => (
                  <li key={a.id} role="option" aria-selected={i === active}>
                    <button
                      type="button"
                      onMouseDown={(e) => e.preventDefault()}
                      onMouseEnter={() => setActive(i)}
                      onClick={() => choose(a)}
                      className={`flex w-full flex-col items-start gap-0.5 px-4 py-2.5 text-left ${i === active ? "bg-accent-soft/70" : ""}`}
                    >
                      <span className="text-sm font-medium text-ink">{a.title}</span>
                      <span className="line-clamp-1 text-xs text-ink-muted">{a.summary}</span>
                    </button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        )}
        <label
          className={`relative flex items-center overflow-hidden rounded-pill border border-white bg-white/85 shadow-pop backdrop-blur-xl transition-[height,box-shadow] duration-500 ease-[cubic-bezier(0.2,0.8,0.2,1)] focus-within:ring-4 focus-within:ring-accent/20 ${expanded ? "h-[52px]" : "h-10 cursor-pointer"}`}
          onClick={() => input.current?.focus()}
        >
          {/* The short form: a sparkle, like a dock handle. */}
          <span
            className={`absolute inset-0 flex items-center justify-center text-ink transition-opacity duration-300 ${expanded ? "opacity-0" : "opacity-100"}`}
            aria-hidden
          >
            <Sparkles size={17} strokeWidth={2} />
          </span>
          <span
            className={`flex min-w-0 flex-1 items-center gap-3 pl-5 pr-2 transition-opacity duration-300 ${expanded ? "opacity-100 delay-150" : "pointer-events-none opacity-0"}`}
          >
            <Search size={18} className="shrink-0 text-ink-faint" aria-hidden />
            <input
              ref={input}
              type="text"
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onFocus={() => {
                load();
                setFocused(true);
              }}
              onBlur={() => setFocused(false)}
              onKeyDown={onKeyDown}
              placeholder="Search the guides: what do you want to do?"
              aria-label="Search the help guides"
              aria-controls={showResults ? "help-results" : undefined}
              aria-expanded={showResults}
              role="combobox"
              className="min-w-0 flex-1 bg-transparent text-sm text-ink placeholder:text-ink-faint focus:outline-none"
            />
            <kbd
              className="hidden h-8 min-w-8 shrink-0 items-center justify-center rounded-pill bg-surface-sunken px-2.5 font-mono text-xs text-ink-muted sm:flex"
              title="Press \ to search the guides"
            >
              \
            </kbd>
          </span>
        </label>
      </div>
    </div>
  );
}
