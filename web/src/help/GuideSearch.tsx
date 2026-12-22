import { KeyboardEvent as ReactKeyboardEvent, forwardRef, useEffect, useMemo, useState } from "react";
import { Search } from "lucide-react";
import { navigate } from "../router";
import { search } from "./search";
import { type Article } from "./types";
import { useHelp } from "./Help";

/**
 * The guide search at the top of the menu. Typing lists matching guides below it; choosing one
 * opens it beside the page. Press / anywhere to jump here.
 */
export const GuideSearch = forwardRef<HTMLInputElement, { onChosen?: () => void }>(function GuideSearch(
  { onChosen },
  input,
) {
  const { open, articles, load } = useHelp();
  const [q, setQ] = useState("");
  const [focused, setFocused] = useState(false);
  const [active, setActive] = useState(0);
  const results = useMemo(() => search(articles, q), [articles, q]);
  const showResults = focused && q.trim() !== "";
  const el = () => (typeof input === "object" ? input?.current : null);

  useEffect(() => setActive(0), [q]);

  const done = () => {
    setQ("");
    el()?.blur();
    onChosen?.();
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
      setQ("");
      el()?.blur();
    }
  };

  return (
    <div className="relative">
      <label className="flex h-10 items-center gap-2 rounded-full bg-surface-muted px-3.5 text-sm ring-1 ring-inset ring-line focus-within:ring-2 focus-within:ring-brand">
        <Search size={16} className="shrink-0 text-ink-faint" aria-hidden />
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
          placeholder="Search the guides"
          aria-label="Search the help guides"
          aria-controls={showResults ? "guide-results" : undefined}
          aria-expanded={showResults}
          role="combobox"
          className="min-w-0 flex-1 bg-transparent text-ink placeholder:text-ink-faint focus:outline-none"
        />
        <kbd
          className="rounded-md bg-surface px-1.5 font-sans text-2xs text-ink-muted ring-1 ring-line"
          title="Press / to search the guides"
        >
          /
        </kbd>
      </label>
      {showResults && (
        <div
          id="guide-results"
          role="listbox"
          aria-label="Matching guides"
          className="absolute left-0 top-full z-50 mt-2 w-[min(360px,calc(100vw-32px))] overflow-hidden rounded-xl border-card border-edge bg-surface shadow-pop"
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
    </div>
  );
});
