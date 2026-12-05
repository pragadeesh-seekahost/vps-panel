import { ReactNode } from "react";
import { Brand } from "./brand";
import { InfoTip } from "./feedback";

/** Card is the frosted glass container every panel section sits in. */
export function Card({
  title,
  description,
  info,
  actions,
  children,
  className = "",
  padded = true,
  fill = false,
}: {
  title?: ReactNode;
  /** A live line under the title ("8 of 8 running"). Explanations go in info. */
  description?: ReactNode;
  /** An explanation, shown from an (i) next to the title. */
  info?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  padded?: boolean;
  /** The body takes the rest of the card's height (for cards of a fixed height). */
  fill?: boolean;
}) {
  return (
    <section className={`glass rounded-card ${fill ? "flex flex-col" : ""} ${className}`}>
      {(title || actions) && (
        <header className="flex flex-wrap items-start justify-between gap-3 px-6 pt-6">
          <div className="min-w-0">
            {title && (
              <h2 className="flex items-center gap-1.5 text-lg font-semibold tracking-[-0.01em] text-ink">
                {title}
                {info && <InfoTip label={typeof title === "string" ? `About ${title}` : undefined}>{info}</InfoTip>}
              </h2>
            )}
            {description && <p className="mt-1 max-w-[70ch] text-sm text-ink-muted">{description}</p>}
          </div>
          {actions}
        </header>
      )}
      <div className={`${padded ? "p-6" : "pt-2"} ${fill ? "flex min-h-0 flex-1 flex-col" : ""}`}>{children}</div>
    </section>
  );
}

/** Tile is a nested block inside a Card (one radius step down). */
export function Tile({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-tile border border-line/70 bg-surface-sunken/80 p-4 ${className}`}>{children}</div>;
}

/** KPI card in the style of the overview header row. */
export function Stat({
  icon,
  label,
  value,
  detail,
  badge,
  meter,
}: {
  icon: ReactNode;
  label: string;
  value: string;
  detail?: string;
  badge?: ReactNode;
  meter?: number; // 0-100, optional usage bar
}) {
  return (
    <div className="glass rounded-card p-6">
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-2 text-sm font-medium text-ink-muted">
          <span className="flex h-8 w-8 items-center justify-center rounded-pill bg-surface-sunken text-ink-muted">
            {icon}
          </span>
          {label}
        </div>
        {badge}
      </div>
      <div className="mt-5 flex items-baseline gap-3">
        <div className="text-4xl font-light leading-none tabular-nums text-ink">{value}</div>
      </div>
      {detail && <div className="mt-2.5 truncate text-xs text-ink-muted">{detail}</div>}
      {meter !== undefined && (
        <div
          className="mt-5 h-2 overflow-hidden rounded-pill bg-surface-sunken"
          role="meter"
          aria-valuenow={meter}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-label={label}
        >
          <div
            className={`h-full rounded-pill ${meter >= 90 ? "bg-bad" : meter >= 75 ? "bg-warn" : "bg-accent"}`}
            style={{ width: `${Math.min(100, Math.max(0, meter))}%` }}
          />
        </div>
      )}
    </div>
  );
}

// AuthLayout centres a single card for the claim and sign-in screens.
export function AuthLayout({
  title,
  subtitle,
  children,
  step,
}: {
  title: string;
  subtitle?: ReactNode;
  children: ReactNode;
  step?: string;
}) {
  return (
    <main className="flex min-h-screen items-center justify-center px-4 py-10">
      <div className="w-full max-w-md">
        <div className="page-enter mb-8 flex justify-center">
          <Brand />
        </div>
        <div className="glass page-enter-late rounded-card p-7 sm:p-9">
          {step && <div className="mb-2 text-xs font-medium text-accent-strong">{step}</div>}
          <h1 className="text-3xl font-light">{title}</h1>
          {subtitle && <p className="mt-2 text-sm text-ink-muted">{subtitle}</p>}
          <div className="mt-6">{children}</div>
        </div>
      </div>
    </main>
  );
}

/** Tabs is a row of links that switch sub-pages (the URL holds the tab). */
export function Tabs({
  tabs,
  current,
  onSelect,
  label,
}: {
  tabs: { id: string; label: string; icon?: ReactNode }[];
  current: string;
  onSelect: (id: string) => void;
  label: string;
}) {
  return (
    <nav aria-label={label} className="-mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1">
      {tabs.map((t) => {
        const active = t.id === current;
        return (
          <button
            key={t.id}
            type="button"
            aria-current={active ? "page" : undefined}
            onClick={() => onSelect(t.id)}
            className={`inline-flex h-10 shrink-0 items-center gap-2 rounded-pill border px-4 text-sm font-medium transition-colors ${
              active
                ? "border-ink bg-ink text-white"
                : "border-white bg-white/60 text-ink-muted hover:bg-white hover:text-ink"
            }`}
          >
            {t.icon}
            {t.label}
          </button>
        );
      })}
    </nav>
  );
}
