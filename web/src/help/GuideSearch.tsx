import { KeyboardEvent as ReactKeyboardEvent, useEffect, useMemo, useRef, useState } from "react";
import { Sparkles } from "lucide-react";
import { navigate, usePath } from "../router";
import { search } from "./search";
import { type Article } from "./types";
import { useHelp } from "./Help";

/** How far down the page the search may shrink, and the smallest scroll that counts as a direction. */
const SHRINK_BELOW = 80;
const MIN_STEP = 8;

/**
 * Whether the guide search is shrunk: scrolling down the page shrinks it, scrolling up brings it
 * back, and each new page starts with it full size.
 */
function useShrunk(): boolean {
  const path = usePath();
  const [shrunk, setShrunk] = useState(false);
  useEffect(() => {
    setShrunk(false);
    let last = window.scrollY;
    const onScroll = () => {
      const y = window.scrollY;
      if (Math.abs(y - last) < MIN_STEP) return;
      setShrunk(y > last && y > SHRINK_BELOW);
      last = y;
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, [path]);
  return shrunk;
}

/**
 * The guide search, floating at the bottom centre of every page. Scrolling down shrinks it to a
 * sparkle; scrolling up, pointing at it or clicking it brings it back, and / jumps to it. Typing
 * lists matching guides above it; choosing one opens it beside the page.
 * `menuOpen` says how wide the menu beside it is, so it centres on the page itself.
 */
export function GuideSearch({ menuOpen }: { menuOpen: boolean }) {
  const { open, article, articles, load } = useHelp();
  const [q, setQ] = useState("");
  const [focused, setFocused] = useState(false);
  const [hover, setHover] = useState(false);
  const [active, setActive] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const results = useMemo(() => search(articles, q), [articles, q]);
  const showResults = focused && q.trim() !== "";
  const full = !useShrunk() || hover || focused || q !== "";

  useEffect(() => setActive(0), [q]);

  // Press / anywhere outside a text field to search the guides.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const t = e.target as HTMLElement | null;
      const typing = t && (t.tagName === "INPUT" || t.tagName === "TEXTAREA" || t.isContentEditable);
      if (e.key !== "/" || typing || e.metaKey || e.ctrlKey || e.altKey) return;
      e.preventDefault();
      input.current?.focus();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  const done = () => {
    setQ("");
    input.current?.blur();
  };
  const choose = (a: Article) => {
    open(a.id);
    done();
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
      choose(results[active]);
    } else if (e.key === "Escape") {
      done();
    }
  };

  const ease = "duration-500 ease-[cubic-bezier(0.2,0.8,0.2,1)]";
  return (
    <div
      className={`pointer-events-none fixed inset-x-0 bottom-0 z-30 flex justify-center px-4 pb-5 ${menuOpen ? "lg:left-[256px]" : "lg:left-[76px]"} ${article ? "max-lg:hidden lg:right-[440px]" : ""}`}
    >
      <div
        className={`pointer-events-auto relative rounded-full shadow-pop transition-[width] ${ease}`}
        style={{ width: full ? "min(560px, 100%)" : "56px" }}
        onMouseEnter={() => setHover(true)}
        onMouseLeave={() => setHover(false)}
      >
        {showResults && (
          <div
            id="guide-results"
            role="listbox"
            aria-label="Matching guides"
            className="absolute inset-x-0 bottom-full mb-2 overflow-hidden rounded-xl border-card border-edge bg-surface shadow-pop"
          >
            {results.length === 0 ? (
              <div className="px-4 py-3.5 text-sm text-ink-muted">
                No guide matches “{q.trim()}”. Try another word, or see all guides on the{" "}
                <button
                  type="button"
                  className="font-medium text-brand-strong hover:underline"
                  onMouseDown={(e) => e.preventDefault()}
                  onClick={() => {
                    navigate("/help");
                    done();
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
                      className={`flex w-full flex-col items-start gap-0.5 px-4 py-2.5 text-left ${i === active ? "bg-brand-soft/60" : ""}`}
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
          className={`guide-fill relative flex items-center overflow-hidden rounded-full transition-[height] focus-within:ring-4 focus-within:ring-brand/15 ${ease} ${full ? "h-[52px]" : "h-14 cursor-pointer"}`}
          onClick={() => input.current?.focus()}
        >
          <span
            className={`absolute inset-0 flex items-center justify-center text-ink transition-opacity duration-300 ${full ? "opacity-0" : "opacity-100"}`}
            aria-hidden
          >
            <Sparkles size={19} />
          </span>
          <span
            className={`flex min-w-0 flex-1 items-center gap-3 pl-5 pr-2 transition-opacity duration-300 ${full ? "opacity-100 delay-150" : "pointer-events-none opacity-0"}`}
          >
            <Sparkles size={18} className="shrink-0 text-ink-muted" aria-hidden />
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
              aria-controls={showResults ? "guide-results" : undefined}
              aria-expanded={showResults}
              role="combobox"
              className="min-w-0 flex-1 bg-transparent text-sm text-ink placeholder:text-ink-muted focus:outline-none"
            />
            <kbd
              className="hidden h-8 min-w-8 shrink-0 items-center justify-center rounded-full bg-raised/70 px-2.5 font-sans text-xs text-ink-muted ring-1 ring-inset ring-line sm:flex"
              title="Press / to search the guides"
            >
              /
            </kbd>
          </span>
        </label>
      </div>
    </div>
  );
}
