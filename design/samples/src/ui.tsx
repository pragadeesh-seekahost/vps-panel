import { ReactNode } from "react";
import { ChevronDown, MoreHorizontal, Search } from "lucide-react";

/* ---------- Containers ---------- */

/** A white card. With `fill` it takes its grid cell's full height and its body scrolls. */
export function Card({
  title,
  icon,
  menu = true,
  actions,
  children,
  className = "",
  bodyClass = "",
  fill = false,
}: {
  title?: ReactNode;
  icon?: ReactNode;
  menu?: boolean;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  bodyClass?: string;
  fill?: boolean;
}) {
  return (
    <section
      className={`flex min-w-0 flex-col rounded-card border border-line bg-surface shadow-card ${fill ? "h-full min-h-0" : ""} ${className}`}
    >
      {title && (
        <header className="flex flex-wrap items-center justify-between gap-3 px-5 pt-4">
          <h2 className="flex items-center gap-2 text-md font-semibold text-ink">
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
      <div className={`min-h-0 flex-1 ${fill ? "overflow-y-auto" : ""} px-5 pb-5 ${title ? "pt-3" : "pt-5"} ${bodyClass}`}>
        {children}
      </div>
    </section>
  );
}

export function PageHeader({ title, subtitle, actions }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-start justify-between gap-4">
      <div className="min-w-0">
        <h1 className="text-xl font-semibold text-ink">{title}</h1>
        {subtitle && <p className="mt-1 text-sm text-ink-muted">{subtitle}</p>}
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
      <span className={`rounded-full px-1.5 py-px text-2xs font-semibold ${tones[tone]}`}>{value}</span>
      {note}
    </span>
  );
}

export function Kpi({ label, value, unit, delta, children }: { label: string; value: string; unit?: string; delta?: ReactNode; children?: ReactNode }) {
  return (
    <div className="flex min-w-0 flex-col rounded-card border border-line bg-surface px-5 py-4 shadow-card">
      <div className="text-xs text-ink-muted">{label}</div>
      <div className="mt-2 flex flex-wrap items-end justify-between gap-2">
        <div className="text-2xl font-semibold tabular-nums text-ink">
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
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-gradient-to-r from-brand-tint to-brand-soft/60 px-4 py-3">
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
    primary: "bg-brand text-white shadow-brand hover:bg-brand-strong",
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
        <span className="absolute -right-0.5 -top-0.5 flex h-[18px] min-w-[18px] items-center justify-center rounded-full bg-red px-1 text-2xs font-semibold text-white ring-2 ring-surface">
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

export function SearchBox({ placeholder, className = "" }: { placeholder: string; className?: string }) {
  return (
    <label className={`flex h-9 items-center gap-2 rounded-control border border-line bg-surface px-3 text-sm text-ink-faint ${className}`}>
      <Search size={15} />
      <span className="truncate">{placeholder}</span>
    </label>
  );
}

export function Th({ children, right }: { children?: ReactNode; right?: boolean }) {
  return <th className={`whitespace-nowrap px-3 pb-3 pt-1 text-xs font-medium text-ink-faint ${right ? "text-right" : "text-left"}`}>{children}</th>;
}
export function Td({ children, right, className = "" }: { children?: ReactNode; right?: boolean; className?: string }) {
  return <td className={`whitespace-nowrap px-3 py-3 text-sm ${right ? "text-right" : ""} ${className}`}>{children}</td>;
}

export function Pager({ shown, total, pages = 1 }: { shown: string; total: number; pages?: number }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 pt-4 text-xs text-ink-muted">
      <span>
        Showing {shown} of {total}
      </span>
      <div className="flex items-center gap-1">
        {["‹", ...Array.from({ length: pages }, (_, i) => String(i + 1)), "›"].map((p, i) => (
          <span key={i} className={`flex h-7 min-w-7 items-center justify-center rounded-lg px-2 ${p === "1" ? "bg-brand text-white" : "hover:bg-surface-muted"}`}>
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

/** Pill tabs under a page header. */
export function Tabs({ items, current }: { items: { label: string; icon?: ReactNode; count?: number }[]; current: string }) {
  return (
    <nav className="-mx-1 mb-6 flex gap-1 overflow-x-auto px-1">
      {items.map((t) => (
        <span
          key={t.label}
          className={`inline-flex h-9 shrink-0 items-center gap-2 rounded-full px-3.5 text-sm font-medium ${
            t.label === current ? "bg-ink text-white" : "text-ink-muted hover:bg-surface hover:text-ink"
          }`}
        >
          {t.icon}
          {t.label}
          {t.count !== undefined && (
            <span className={`rounded-full px-1.5 text-2xs ${t.label === current ? "bg-white/20" : "bg-line"}`}>{t.count}</span>
          )}
        </span>
      ))}
    </nav>
  );
}
