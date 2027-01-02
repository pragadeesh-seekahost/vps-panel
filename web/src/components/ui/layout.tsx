import { ReactNode, RefObject, useEffect, useRef, useState } from "react";
import { navigate } from "../../router";
import { Brand } from "./brand";

/**
 * A white card with a firm grey edge.
 *
 * Cards placed side by side share one height. In each row one card leads: it keeps its
 * natural height and sets the row's. The others `follow`: on wide screens they fit that
 * height exactly and scroll what does not fit, so no card is ever taller, shorter or half
 * empty next to its neighbour. On narrow screens cards stack at their natural height.
 */
export function Card({
  title,
  icon,
  actions,
  children,
  className = "",
  bodyClass = "",
  follow = false,
  wash,
}: {
  title?: ReactNode;
  icon?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClass?: string;
  follow?: boolean;
  /**
   * The page's one highlighted card, never its first: a warm wash for what needs the owner,
   * a blue wash for something good that is ready to act on.
   */
  wash?: "warm" | "brand";
}) {
  const body = useRef<HTMLDivElement>(null);
  const { scrolls, more } = useOverflow(body, follow);
  return (
    <div className={`min-w-0 ${follow ? "xl:relative xl:min-h-[260px]" : ""} ${className}`}>
      <section
        className={`flex flex-col rounded-card border-card ${washes[wash ?? "none"]} ${follow ? "h-full xl:absolute xl:inset-0" : "h-full"}`}
      >
        {(title || actions) && (
          <header className="flex flex-wrap items-center justify-between gap-3 px-6 pt-5">
            {title && (
              <h2 className="flex min-w-0 items-center gap-2.5 text-md font-medium text-ink">
                {icon && (
                  <span className="shrink-0 text-ink-muted [&>svg]:h-[18px] [&>svg]:w-[18px]" aria-hidden>
                    {icon}
                  </span>
                )}
                {/* Titles can hold what people typed, such as a job's name: long words wrap. */}
                <span className="min-w-0 [overflow-wrap:anywhere]">{title}</span>
              </h2>
            )}
            {actions && <div className="ml-auto flex flex-wrap items-center gap-2">{actions}</div>}
          </header>
        )}
        <div
          ref={body}
          // A body that scrolls can be reached and scrolled with the keyboard.
          tabIndex={scrolls ? 0 : undefined}
          className={`min-h-0 flex-1 px-6 pb-6 ${follow ? "xl:overflow-y-auto" : ""} ${more ? "fade-bottom" : ""} ${title || actions ? "pt-4" : "pt-6"} ${bodyClass}`}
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
  brand: "border-brand/25 bg-gradient-to-b from-brand-soft/80 via-surface to-surface",
};

/** True while a scrolling card body has more content below what is shown. */
/** Whether a follow card's body scrolls, and whether more of it is hidden below. */
function useOverflow(ref: RefObject<HTMLDivElement>, on: boolean) {
  const [state, setState] = useState({ scrolls: false, more: false });
  useEffect(() => {
    const el = ref.current;
    if (!on || !el || typeof ResizeObserver === "undefined") return;
    const check = () => {
      const hidden = el.scrollHeight - el.clientHeight;
      const scrolls = hidden > 2;
      const more = hidden - el.scrollTop > 2;
      setState((s) => (s.scrolls === scrolls && s.more === more ? s : { scrolls, more }));
    };
    // The body's size changes with the row; its content changes as data arrives. Watch both,
    // and watch each new child's size too.
    const ro = new ResizeObserver(check);
    const watch = () => {
      ro.disconnect();
      ro.observe(el);
      for (const child of el.children) ro.observe(child);
    };
    const mo = new MutationObserver(() => {
      watch();
      check();
    });
    watch();
    mo.observe(el, { childList: true, subtree: true, characterData: true });
    el.addEventListener("scroll", check, { passive: true });
    check();
    return () => {
      ro.disconnect();
      mo.disconnect();
      el.removeEventListener("scroll", check);
    };
  }, [ref, on]);
  return state;
}

/** A row of cards. On wide screens it takes the grid columns given; below that, one card per line. */
export function Row({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <div className={`mt-6 grid grid-cols-1 gap-6 first:mt-0 ${className}`}>{children}</div>;
}

export function PageHeader({
  title,
  subtitle,
  actions,
  back,
}: {
  title: ReactNode;
  subtitle?: ReactNode;
  actions?: ReactNode;
  back?: { label: string; path: string };
}) {
  return (
    <div className="mb-8">
      {back && <BackLink {...back} />}
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div className="min-w-0">
          <h1 className="text-xl font-medium text-ink [overflow-wrap:anywhere]">{title}</h1>
          {subtitle && <p className="mt-1.5 text-sm text-ink-muted">{subtitle}</p>}
        </div>
        {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
    </div>
  );
}

export function BackLink({ label, path }: { label: string; path: string }) {
  return (
    <a
      href={path}
      onClick={(e) => {
        e.preventDefault();
        navigate(path);
      }}
      className="mb-4 inline-flex items-center gap-1.5 text-sm text-ink-muted hover:text-ink"
    >
      <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden>
        <path d="m15 18-6-6 6-6" />
      </svg>
      {label}
    </a>
  );
}

/** A headline number in its own card: the label, the figure, and an optional line or bar below. */
export function Kpi({
  label,
  value,
  unit,
  trailing,
  children,
}: {
  label: string;
  value: string;
  unit?: string;
  trailing?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <div className="flex min-w-0 flex-col rounded-card border-card border-edge bg-surface p-6">
      <div className="text-sm text-ink-muted">{label}</div>
      <div className="mt-3 flex flex-wrap items-end justify-between gap-2">
        <div className="text-2xl font-medium tabular-nums text-ink">
          {value}
          {unit && <span className="ml-1 text-sm font-medium text-ink-muted">{unit}</span>}
        </div>
        {trailing}
      </div>
      {children}
    </div>
  );
}

export type MeterTone = "brand" | "amber" | "red" | "green" | "violet";

/** A thin bar for how full something is. Without a tone it turns amber at 75% and red at 90%. */
export function Meter({ value, tone, label }: { value: number; tone?: MeterTone; label: string }) {
  const v = Math.min(100, Math.max(0, value));
  const t = tone ?? (v >= 90 ? "red" : v >= 75 ? "amber" : "brand");
  const fill = { brand: "bg-brand", amber: "bg-amber", red: "bg-red", green: "bg-green", violet: "bg-violet" }[t];
  return (
    <div
      className="h-1.5 overflow-hidden rounded-full bg-surface-muted ring-1 ring-inset ring-line"
      role="meter"
      aria-valuenow={Math.round(v)}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-label={label}
    >
      <div className={`h-full rounded-full ${fill}`} style={{ width: `${v}%` }} />
    </div>
  );
}

/** One line of a details list: the name on the left, the value (and an optional action) on the right. */
export function Detail({ k, children, action }: { k: ReactNode; children: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex items-start justify-between gap-4 py-3">
      <dt className="shrink-0 whitespace-nowrap text-sm text-ink-muted">{k}</dt>
      <dd className="flex min-w-0 items-start gap-2 text-right text-sm font-medium">
        <span className="min-w-0 [overflow-wrap:anywhere]">{children}</span>
        {action}
      </dd>
    </div>
  );
}

/** A list of `Detail` lines with light dividers. */
export function Details({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <dl className={`divide-y divide-line ${className}`}>{children}</dl>;
}

/** The page around every sign-in and setup screen: the logo, one white card, and an optional line below. */
export function AuthLayout({
  step,
  title,
  subtitle,
  below,
  children,
}: {
  step?: { at: number; of: number };
  title: string;
  subtitle?: ReactNode;
  below?: ReactNode;
  children: ReactNode;
}) {
  return (
    <main className="flex min-h-screen flex-col items-center justify-center bg-canvas px-4 py-12">
      <Brand />
      <section className="mt-10 w-full max-w-[440px] rounded-[20px] border-card border-edge bg-surface px-6 py-10 sm:px-10">
        {step && (
          <div className="mb-6">
            <div className="flex gap-1.5" aria-hidden>
              {Array.from({ length: step.of }, (_, i) => (
                <span key={i} className={`h-1 flex-1 rounded-full ${i < step.at ? "bg-brand" : "bg-track"}`} />
              ))}
            </div>
            <p className="mt-3 text-xs text-ink-faint">
              Step {step.at} of {step.of}
            </p>
          </div>
        )}
        <h1 className="text-xl font-medium">{title}</h1>
        {subtitle && <p className="mt-1.5 text-sm text-ink-muted">{subtitle}</p>}
        <div className="mt-8">{children}</div>
      </section>
      {below && <div className="mt-8 max-w-[440px] text-center text-sm text-ink-muted">{below}</div>}
    </main>
  );
}

export type Segment = { id: string; label: string; count?: number; tone?: "red" | "amber"; path?: string };

/**
 * The row of pills that marks the most important control on a page: a website's sections, a
 * page's tabs, or the status filter on a list. Each choice is its own bordered pill; the chosen
 * one is filled blue. With `path` a pill is a link; otherwise `onSelect` picks it.
 * On a narrow screen the pills wrap to a second line.
 */
export function SegmentBar({
  items,
  current,
  onSelect,
  trailing,
  label,
  className = "",
}: {
  items: Segment[];
  current: string;
  onSelect?: (id: string) => void;
  trailing?: ReactNode;
  label: string;
  className?: string;
}) {
  return (
    <nav className={`flex flex-wrap items-start gap-3 ${className}`} aria-label={label}>
      <div className="flex flex-wrap gap-1.5">
        {items.map((t) => {
          const on = t.id === current;
          const dot = t.tone === "red" ? "bg-red" : t.tone === "amber" ? "bg-amber" : "";
          const look = `inline-flex h-10 shrink-0 items-center justify-center gap-2 whitespace-nowrap rounded-full border-card px-3.5 text-sm transition-colors ${on ? "border-transparent bg-accent font-medium text-white" : "border-edge bg-surface text-ink-muted hover:border-line-strong hover:text-ink"}`;
          const inner = (
            <>
              {dot && <span className={`h-1.5 w-1.5 rounded-full ${on ? "bg-white" : dot}`} aria-hidden />}
              {t.label}
              {t.count !== undefined && (
                <span
                  className={`rounded-full px-1.5 text-2xs font-medium ${on ? "bg-white/25 text-white" : "bg-surface-muted text-ink-muted"}`}
                >
                  {t.count}
                </span>
              )}
            </>
          );
          return t.path ? (
            <a
              key={t.id}
              href={t.path}
              aria-current={on ? "page" : undefined}
              onClick={(e) => {
                e.preventDefault();
                navigate(t.path!);
              }}
              className={look}
            >
              {inner}
            </a>
          ) : (
            <button key={t.id} type="button" aria-pressed={on} onClick={() => onSelect?.(t.id)} className={look}>
              {inner}
            </button>
          );
        })}
      </div>
      {trailing && <div className="ml-auto flex min-h-10 shrink-0 flex-wrap items-center gap-2">{trailing}</div>}
    </nav>
  );
}

/** A table that scrolls sideways on its own when the screen is too narrow, never the page. */
export function TableScroll({
  label,
  bleed = false,
  className = "",
  children,
}: {
  label: string;
  /** Run to the card's edges, for a list that is the whole card. */
  bleed?: boolean;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div
      role="region"
      aria-label={label}
      tabIndex={0}
      className={`relative ${bleed ? "-mx-6" : "-mx-3.5"} overflow-x-auto ${className}`}
    >
      {children}
    </div>
  );
}

export function Th({ children, right, className = "" }: { children?: ReactNode; right?: boolean; className?: string }) {
  return (
    <th
      scope="col"
      className={`whitespace-nowrap px-3.5 pb-3 pt-1 text-xs font-medium text-ink-faint ${right ? "text-right" : "text-left"} ${className}`}
    >
      {children}
    </th>
  );
}

export function Td({
  children,
  right,
  colSpan,
  className = "",
}: {
  children?: ReactNode;
  right?: boolean;
  colSpan?: number;
  className?: string;
}) {
  return (
    <td colSpan={colSpan} className={`px-3.5 py-4 text-sm ${right ? "text-right" : ""} ${className}`}>
      {children}
    </td>
  );
}

/** A table row with a light divider under it. */
export const rowClass = "border-b border-line last:border-0";

/** The tall full-width button of the sign-in and setup screens. */
export function AuthButton({
  children,
  disabled,
  type = "submit",
  onClick,
}: {
  children: ReactNode;
  disabled?: boolean;
  type?: "submit" | "button";
  onClick?: () => void;
}) {
  return (
    <button
      type={type}
      disabled={disabled}
      onClick={onClick}
      className="h-12 w-full rounded-full bg-accent text-sm font-medium text-white transition-colors enabled:hover:brightness-110 disabled:cursor-not-allowed disabled:bg-track disabled:bg-none disabled:text-ink-faint"
    >
      {children}
    </button>
  );
}

/** A plain text action under the main button of a sign-in or setup screen. */
export function AuthLink({
  children,
  onClick,
  muted = false,
}: {
  children: ReactNode;
  onClick: () => void;
  muted?: boolean;
}) {
  return (
    <button
      type="button"
      onClick={onClick}
      className={`w-full text-center text-sm hover:underline ${muted ? "text-ink-muted" : "text-brand-strong"}`}
    >
      {children}
    </button>
  );
}

/** A note inside the card, for what the person needs to know before typing. */
export function AuthNote({ children }: { children: ReactNode }) {
  return <div className="rounded-xl bg-surface-muted px-4 py-3 text-sm text-ink-muted">{children}</div>;
}

/** A light grey box inside a card, for one fact or one small group of controls. */
export function Tile({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-xl bg-surface-muted p-4 ring-1 ring-inset ring-line ${className}`}>{children}</div>;
}
