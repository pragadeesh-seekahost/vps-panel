import { KeyboardEvent as ReactKeyboardEvent, useEffect, useMemo, useRef, useState } from "react";
import { Search, Sparkles } from "lucide-react";
import { navigate, usePath } from "../router";
import { search } from "./search";
import { type Article } from "./types";
import { useHelp } from "./Help";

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
