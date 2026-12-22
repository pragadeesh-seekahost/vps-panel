import { ReactNode } from "react";
import { Brand } from "./brand";
import { ChipTone, IconChip, InfoTip } from "./feedback";

export function Card({
  title,
  icon,
  tone,
  description,
  info,
  actions,
  children,
  className = "",
  padded = true,
  fill = false,
}: {
  title?: ReactNode;
  /** Shown beside the title, on a soft patch of `tone`. */
  icon?: ReactNode;
  tone?: ChipTone;
  description?: ReactNode;
  info?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  padded?: boolean;
  fill?: boolean;
}) {
  return (
    <section className={`panel rounded-card ${fill ? "flex flex-col" : ""} ${className}`}>
      {(title || actions) && (
        <header className="flex flex-wrap items-start justify-between gap-3 px-6 pt-5">
          <div className="flex min-w-0 items-start gap-3">
            {icon && <IconChip tone={tone}>{icon}</IconChip>}
            <div className="min-w-0">
              {title && (
                <h2 className="flex min-h-8 items-center gap-1.5 text-lg font-semibold text-ink">
                  {title}
                  {info && <InfoTip label={typeof title === "string" ? `About ${title}` : undefined}>{info}</InfoTip>}
                </h2>
              )}
              {description && <p className="max-w-[70ch] text-sm text-ink-muted">{description}</p>}
            </div>
          </div>
          {actions}
        </header>
      )}
      <div className={`${padded ? "px-6 pb-6 pt-5" : "pt-2"} ${fill ? "flex min-h-0 flex-1 flex-col" : ""}`}>
        {children}
      </div>
    </section>
  );
}

export function Tile({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-tile bg-surface-sunken p-4 ${className}`}>{children}</div>;
}

/** A row of readings in one panel, split by hairlines. Holds Stat cells. */
export function StatRow({ label, children }: { label: string; children: ReactNode }) {
  return (
    <section
      aria-label={label}
      className="grid grid-cols-2 gap-px overflow-hidden rounded-card border border-line bg-line xl:grid-cols-4"
    >
      {children}
    </section>
  );
}

const meterFills = { accent: "bg-accent", sea: "bg-sea", plum: "bg-plum", sun: "bg-sun", coral: "bg-coral" };

export function Stat({
  label,
  icon,
  tone = "accent",
  value,
  detail,
  badge,
  meter,
}: {
  label: string;
  icon?: ReactNode;
  tone?: keyof typeof meterFills;
  value: string;
  detail?: string;
  badge?: ReactNode;
  meter?: number;
}) {
  return (
    <div className="min-w-0 bg-surface px-4 py-4 sm:px-6 sm:py-5">
      <div className="flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-2.5 text-sm text-ink-muted">
          {icon && <IconChip tone={tone}>{icon}</IconChip>}
          <span className="truncate">{label}</span>
        </div>
        {badge}
      </div>
      <div className="mt-3 text-3xl tabular-nums text-ink">{value}</div>
      {detail && <div className="mt-1 truncate text-xs text-ink-muted">{detail}</div>}
      {meter !== undefined && (
        <div
          className="mt-4 h-1.5 overflow-hidden rounded-pill bg-surface-sunken"
          role="meter"
          aria-valuenow={meter}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-label={label}
        >
          <div
            className={`h-full rounded-pill ${meter >= 90 ? "bg-bad" : meter >= 75 ? "bg-warn" : meterFills[tone]}`}
            style={{ width: `${Math.min(100, Math.max(0, meter))}%` }}
          />
        </div>
      )}
    </div>
  );
}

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
    <main className="page-enter relative flex min-h-screen flex-col items-center overflow-hidden px-4 py-10">
      {/* Two soft washes of colour behind the card, so the page is not bare. */}
      <div
        aria-hidden
        className="pointer-events-none absolute inset-0 bg-[radial-gradient(1000px_620px_at_10%_-5%,rgb(var(--accent)/0.22),transparent_70%),radial-gradient(900px_600px_at_100%_105%,rgb(var(--sea)/0.18),transparent_70%)]"
      />
      <div className="relative my-auto w-full max-w-[420px]">
        <div className="mb-8 flex justify-center">
          <Brand size={32} />
        </div>
        <div className="rounded-[20px] border border-line bg-surface px-6 py-8 shadow-pop sm:px-9 sm:py-10">
          {step && <div className="mb-2 text-center text-xs font-medium text-accent-strong">{step}</div>}
          <h1 className="text-center font-serif text-4xl text-ink">{title}</h1>
          {subtitle && <p className="mt-3 text-center text-sm text-ink-muted">{subtitle}</p>}
          <div className="mt-8">{children}</div>
        </div>
      </div>
    </main>
  );
}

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
            className={`inline-flex h-9 shrink-0 items-center gap-2 rounded-control px-3.5 text-sm font-medium transition-colors ${
              active ? "bg-ink/[0.07] text-ink" : "text-ink-muted hover:bg-ink/[0.04] hover:text-ink"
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

export function TableScroll({
  label,
  className = "",
  children,
}: {
  label: string;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div role="region" aria-label={label} tabIndex={0} className={`overflow-x-auto ${className}`}>
      {children}
    </div>
  );
}
