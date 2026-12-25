import { ReactNode } from "react";

/**
 * Steps done in order: a blue dot on each step's first line, joined by a line through the dots'
 * centres. Steps are 14px text on 22px lines, so the 10px dot sits 6px down, centred on the first
 * line, and the 2px line runs from one dot's centre (11px down) to the next.
 */
export function Steps({ items, className = "" }: { items: ReactNode[]; className?: string }) {
  return (
    <ol className={className}>
      {items.map((item, i) => (
        <li key={i} className="flex gap-3.5">
          <span aria-hidden className="relative w-[10px] shrink-0">
            {i < items.length - 1 && (
              <span className="absolute -bottom-[11px] left-[4px] top-[11px] w-[2px] rounded-full bg-line-strong" />
            )}
            <span className="absolute left-0 top-[6px] h-[10px] w-[10px] rounded-full bg-brand" />
          </span>
          <div className={`min-w-0 flex-1 text-sm ${i < items.length - 1 ? "pb-4" : ""}`}>{item}</div>
        </li>
      ))}
    </ol>
  );
}
