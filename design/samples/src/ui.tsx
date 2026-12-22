import { ReactNode, useEffect, useRef, useState } from "react";
import { ChevronDown, MoreHorizontal, Search } from "lucide-react";

/* ---------- Containers ---------- */

/**
 * A white card.
 *
 * Cards placed side by side share one height. In each row one card leads: it keeps its
 * natural height and sets the row's. The others `follow`: on wide screens they fit that
 * height exactly and scroll what does not fit, so no card is ever taller, shorter or
 * half empty next to its neighbour. On narrow screens cards stack at their natural height.
 */
export function Card({
  title,
  icon,
  menu = false,
  wash,
  actions,
  children,
  className = "",
  bodyClass = "",
  follow = false,
}: {
  title?: ReactNode;
  icon?: ReactNode;
  menu?: boolean;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClass?: string;
  follow?: boolean;
  /** A soft warm wash from the top, for what needs the owner now. Never on a page's first card. */
  wash?: "warm";
}) {
  const body = useRef<HTMLDivElement>(null);
  const more = useMoreBelow(body, follow);
  return (
    <div className={`min-w-0 ${follow ? "xl:relative" : ""} ${className}`}>
      <section
        className={`flex flex-col rounded-card border-card ${washes[wash ?? "none"]} ${follow ? "xl:absolute xl:inset-0" : "h-full"}`}
      >
        {title && (
          <header className="flex flex-wrap items-center justify-between gap-3 px-6 pt-5">
            <h2 className="flex items-center gap-2.5 text-md font-medium text-ink">
              {icon && <span className="text-ink-muted [&>svg]:h-[18px] [&>svg]:w-[18px]">{icon}</span>}
              {title}
            </h2>
            <div className="flex items-center gap-2">
              {actions}
              {menu && (
                <button className="rounded-md p-1 text-ink-faint hover:bg-surface-muted hover:text-ink" aria-label="More">
                  <MoreHorizontal size={18} />
                </button>
              )}
            </div>
          </header>
        )}
        <div
          ref={body}
          className={`min-h-0 flex-1 px-6 pb-6 ${follow ? "xl:overflow-y-auto" : ""} ${more ? "fade-bottom" : ""} ${title ? "pt-4" : "pt-6"} ${bodyClass}`}
        >
          {children}
        </div>
      </section>
    </div>
  );
}

const washes = {
  none: "border-edge bg-surface",
  warm: "border-amber/25 bg-gradient-to-b from-amber-soft/70 via-surface to-surface",
};

/** True while a scrolling card body has more content below what is shown. */
function useMoreBelow(ref: React.RefObject<HTMLDivElement>, on: boolean) {
  const [more, setMore] = useState(false);
  useEffect(() => {
    const el = ref.current;
    if (!on || !el) return;
    const check = () => setMore(el.scrollHeight - el.scrollTop - el.clientHeight > 2);
    const ro = new ResizeObserver(check);
    ro.observe(el);
    el.addEventListener("scroll", check, { passive: true });
    return () => {
      ro.disconnect();
      el.removeEventListener("scroll", check);
    };
  }, [ref, on]);
  return more;
}

/** A row of cards. On wide screens it is `cols` columns; below that, one card per line. */
export function Row({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <div className={`mt-6 grid grid-cols-1 gap-6 ${className}`}>{children}</div>;
}

export function PageHeader({ title, subtitle, actions }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-8 flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-xl font-medium text-ink">{title}</h1>
        {subtitle && <p className="mt-1.5 text-sm text-ink-muted">{subtitle}</p>}
      </div>
      {actions && <div className="flex items-center gap-2">{actions}</div>}
    </div>
  );
}

/* ---------- Numbers ---------- */

export function Delta({ value, tone = "green", note }: { value: string; tone?: "green" | "red" | "amber" | "grey"; note?: string }) {
  const tones = {
    green: "bg-green-soft text-green",
    red: "bg-red-soft text-red",
    amber: "bg-amber-soft text-amber",
    grey: "bg-surface-muted text-ink-muted",
  };
  return (
    <span className="inline-flex items-center gap-1.5 whitespace-nowrap text-xs text-ink-faint">
      <span className={`rounded-full px-1.5 py-px text-2xs font-medium ${tones[tone]}`}>{value}</span>
      {note}
    </span>
  );
}

export function Kpi({ label, value, unit, delta, children }: { label: string; value: string; unit?: string; delta?: ReactNode; children?: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col rounded-card border-card border-edge bg-surface p-6">
      <div className="text-sm text-ink-muted">{label}</div>
      <div className="mt-3 flex flex-wrap items-end justify-between gap-2">
        <div className="text-2xl font-medium tabular-nums text-ink">
          {value}
          {unit && <span className="ml-1 text-sm font-medium text-ink-muted">{unit}</span>}
        </div>
        {delta}
      </div>
      {children}
    </div>
  );
}

export function Meter({ value, tone = "brand" }: { value: number; tone?: "brand" | "amber" | "red" | "green" | "violet" }) {
  const fill = { brand: "bg-brand", amber: "bg-amber", red: "bg-red", green: "bg-green", violet: "bg-violet" }[tone];
  return (
    <div className="h-1.5 overflow-hidden rounded-full bg-surface-muted ring-1 ring-inset ring-line">
      <div className={`h-full rounded-full ${fill}`} style={{ width: `${value}%` }} />
    </div>
  );
}

/* ---------- Labels ---------- */

export type Tone = "green" | "amber" | "red" | "grey" | "brand" | "pink" | "violet";
const badgeTones: Record<Tone, string> = {
  green: "bg-green-soft text-green",
  amber: "bg-amber-soft text-amber",
  red: "bg-red-soft text-red",
  grey: "bg-surface-muted text-ink-muted ring-1 ring-inset ring-line",
  brand: "bg-brand-soft text-brand-strong",
  pink: "bg-pink-soft text-pink",
  violet: "bg-violet-soft text-violet",
};
export function Badge({ tone = "grey", dot, children }: { tone?: Tone; dot?: boolean; children: ReactNode }) {
  return (
    <span className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium ${badgeTones[tone]}`}>
      {dot && <span className="h-1.5 w-1.5 rounded-full bg-current" />}
      {children}
    </span>
  );
}

/** A soft blue note with a bar on its left: what the panel noticed, in a sentence. */
export function Insight({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-gradient-to-r from-brand-tint to-brand-soft/60 px-4 py-3.5">
      <div className="flex min-w-0 flex-1 basis-64 gap-3">
        <span className="w-[3px] shrink-0 self-stretch rounded-full bg-brand" />
        <p className="text-sm text-ink">{children}</p>
      </div>
      {action && <div className="shrink-0">{action}</div>}
    </div>
  );
}

/* ---------- Actions ---------- */

export function Button({
  variant = "primary",
  size = "md",
  icon,
  children,
  className = "",
}: {
  variant?: "primary" | "secondary" | "ghost" | "danger";
  size?: "sm" | "md";
  icon?: ReactNode;
  children: ReactNode;
  className?: string;
}) {
  const v = {
    primary: "bg-brand text-white hover:bg-brand/90",
    secondary: "border border-line-strong bg-surface text-ink hover:bg-surface-muted",
    ghost: "text-brand hover:bg-brand-soft",
    danger: "border border-red/30 bg-surface text-red hover:bg-red-soft",
  }[variant];
  const s = size === "sm" ? "h-8 px-3 text-xs" : "h-10 px-4 text-sm";
  return (
    <button className={`inline-flex items-center justify-center gap-2 whitespace-nowrap rounded-full font-medium transition-colors ${s} ${v} ${className}`}>
      {icon}
      {children}
    </button>
  );
}

export function IconButton({ label, children, badge }: { label: string; children: ReactNode; badge?: number }) {
  return (
    <button
      aria-label={label}
      title={label}
      className="relative flex h-10 w-10 items-center justify-center rounded-full border border-line bg-surface text-ink-muted hover:text-ink"
    >
      {children}
      {badge ? (
        <span className="absolute -right-0.5 -top-0.5 flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-red px-1 text-2xs font-medium text-white ring-2 ring-surface">
          {badge}
        </span>
      ) : null}
    </button>
  );
}

/* ---------- Tables and filters ---------- */

export function Filter({ label, value }: { label: string; value: string }) {
  return (
    <button className="inline-flex h-9 items-center gap-1.5 rounded-control px-2.5 text-sm text-ink-muted hover:bg-surface-muted">
      {label}: <span className="font-medium text-ink">{value}</span>
      <ChevronDown size={14} />
    </button>
  );
}

export function SearchBox({ placeholder, onBrand = false, className = "" }: { placeholder: string; onBrand?: boolean; className?: string }) {
  const look = onBrand ? "h-10 rounded-full bg-white/15 text-white/80" : "h-9 rounded-control border border-line bg-surface text-ink-faint";
  return (
    <label className={`flex items-center gap-2 px-3 text-sm ${look} ${className}`}>
      <Search size={15} />
      <span className="truncate">{placeholder}</span>
    </label>
  );
}

export function Th({ children, right, className = "" }: { children?: ReactNode; right?: boolean; className?: string }) {
  return <th className={`whitespace-nowrap px-3.5 pb-3 pt-1 text-xs font-medium text-ink-faint ${right ? "text-right" : "text-left"} ${className}`}>{children}</th>;
}
export function Td({ children, right, className = "" }: { children?: ReactNode; right?: boolean; className?: string }) {
  return <td className={`whitespace-nowrap px-3.5 py-4 text-sm ${right ? "text-right" : ""} ${className}`}>{children}</td>;
}

export function Pager({ shown, total, pages = 1 }: { shown: string; total: number; pages?: number }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 pt-5 text-sm text-ink-muted">
      <span>
        Showing {shown} of {total}
      </span>
      <div className="flex items-center gap-1">
        {["‹", ...Array.from({ length: pages }, (_, i) => String(i + 1)), "›"].map((p, i) => (
          <span key={i} className={`flex h-8 min-w-8 items-center justify-center rounded-lg px-2 ${p === "1" ? "bg-brand text-white" : "hover:bg-surface-muted"}`}>
            {p}
          </span>
        ))}
      </div>
      <span>
        Rows per page <span className="ml-1 font-medium text-ink">10</span>
      </span>
    </div>
  );
}

/**
 * The blue bar that marks the most important control on a page: a website's sections,
 * or the status filter on a list. The chosen item is white with blue text, so it is
 * found at a glance.
 * `stretch` shares the width evenly; `trailing` puts something (a search box) at the end.
 */
export function SegmentBar({
  items,
  current,
  stretch = false,
  trailing,
  label,
}: {
  items: { label: string; count?: number; tone?: "red" | "amber" }[];
  current: string;
  stretch?: boolean;
  trailing?: ReactNode;
  label: string;
}) {
  return (
    <nav className="flex items-center gap-2 overflow-x-auto rounded-full bg-brand p-1.5" aria-label={label}>
      <div className={`flex ${stretch ? "w-max min-w-full" : "shrink-0"}`}>
        {items.map((t) => {
          const on = t.label === current;
          const dot = t.tone === "red" ? "bg-[#ff8a8a]" : t.tone === "amber" ? "bg-[#ffc46b]" : "";
          return (
            <a
              key={t.label}
              href="#"
              aria-current={on ? "page" : undefined}
              className={`inline-flex h-10 shrink-0 items-center justify-center gap-2 whitespace-nowrap rounded-full text-sm font-medium transition-colors ${
                stretch ? "flex-1 px-2.5" : "px-3.5"
              } ${on ? "bg-white text-tab-ink shadow-sm" : "text-white/85 hover:bg-white/10 hover:text-white"}`}
            >
              {dot && <span className={`h-1.5 w-1.5 rounded-full ${dot}`} />}
              {t.label}
              {t.count !== undefined && (
                <span className={`rounded-full px-1.5 text-2xs font-medium ${on ? "bg-brand text-white" : "bg-white/20 text-white"}`}>{t.count}</span>
              )}
            </a>
          );
        })}
      </div>
      {trailing && <div className="ml-auto shrink-0 pr-1">{trailing}</div>}
    </nav>
  );
}

/** A website's (or the security page's) sections, under its header card. */
export function SectionTabs({ items, current }: { items: { label: string; count?: number }[]; current: string }) {
  return (
    <div className="mt-5">
      <SegmentBar items={items} current={current} stretch label="Sections" />
    </div>
  );
}
