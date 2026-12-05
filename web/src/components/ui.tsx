// Shared UI components. Colours and radii come only from the design tokens
// (src/index.css → tailwind.config.js). Radii step down with nesting: cards
// 28px, tiles inside them 20px, inputs 14px, buttons and chips are pills.
import { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, useEffect, useId } from "react";
import { Copy, Download, Info } from "lucide-react";
import Wordmark from "./Wordmark";

/** BrandMark is SeekaDock's logo: three stacked containers on a dark disc. */
function BrandMark({ size = 36 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 36 36" aria-hidden>
      <circle cx="18" cy="18" r="18" fill="rgb(var(--ink))" />
      <rect x="9" y="10" width="13" height="4.5" rx="2.25" fill="rgb(var(--accent-soft))" />
      <rect x="12" y="16" width="15" height="4.5" rx="2.25" fill="#fff" />
      <rect x="9" y="22" width="18" height="4.5" rx="2.25" fill="rgb(var(--accent))" />
    </svg>
  );
}

/**
 * Brand is the logo with the product name, shown on every page. The name is
 * a drawing, not text: it cannot be selected or copied.
 */
export function Brand() {
  return (
    <span
      className="inline-flex select-none items-center gap-2.5 rounded-pill bg-white/80 py-1.5 pl-1.5 pr-4 shadow-card ring-1 ring-white"
      role="img"
      aria-label="SeekaDock"
    >
      <BrandMark size={32} />
      <Wordmark height={13} />
    </span>
  );
}

type Variant = "primary" | "secondary" | "danger" | "ghost";

const buttonStyles: Record<Variant, string> = {
  primary: "bg-ink text-white hover:bg-ink/85 shadow-glow",
  secondary: "bg-white text-ink border border-line hover:border-line-strong",
  danger: "bg-bad text-white hover:bg-bad/90",
  ghost: "text-ink-muted hover:text-ink hover:bg-white/70",
};

export function Button({
  variant = "primary",
  size = "md",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: "sm" | "md" }) {
  const sizing = size === "sm" ? "h-8 px-3.5 text-xs" : "h-10 px-5 text-sm";
  return (
    <button
      type="button"
      {...props}
      className={`inline-flex items-center justify-center gap-2 rounded-pill font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-45 disabled:shadow-none ${sizing} ${buttonStyles[variant]} ${className}`}
    />
  );
}

export function IconButton({
  label,
  className = "",
  children,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      {...props}
      className={`inline-flex h-10 w-10 items-center justify-center rounded-pill border border-white bg-white/80 text-ink-muted shadow-card transition-colors hover:text-ink ${className}`}
    >
      {children}
    </button>
  );
}

export function Field({
  label,
  hint,
  error,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { label: string; hint?: ReactNode; error?: string }) {
  const id = useId();
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-sm font-medium text-ink">
        {label}
      </label>
      <input
        id={id}
        aria-invalid={error ? true : undefined}
        aria-describedby={hint || error ? `${id}-desc` : undefined}
        {...props}
        className="block h-11 w-full rounded-control border border-line bg-white px-3.5 text-sm text-ink placeholder:text-ink-faint transition-colors hover:border-line-strong focus:border-accent focus:outline-none focus:ring-4 focus:ring-accent/15 aria-[invalid=true]:border-bad"
      />
      {(hint || error) && (
        <p id={`${id}-desc`} className={`text-xs ${error ? "text-bad" : "text-ink-faint"}`}>
          {error || hint}
        </p>
      )}
    </div>
  );
}

const alertTones = {
  error: "border-bad/25 bg-bad/[0.07] text-bad-ink",
  info: "border-line bg-white/70 text-ink",
  success: "border-good/25 bg-good/[0.08] text-good-ink",
  warning: "border-warn/30 bg-warn/[0.09] text-warn-ink",
};

export function Alert({ tone = "error", children }: { tone?: keyof typeof alertTones; children: ReactNode }) {
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={`rounded-tile border px-4 py-3 text-sm ${alertTones[tone]}`}
    >
      {children}
    </div>
  );
}

/**
 * InfoTip is a small (i) next to a title: the explanation shows on hover
 * or keyboard focus, so it is there when wanted and out of the way when not.
 */
export function InfoTip({ children, label = "More information" }: { children: ReactNode; label?: string }) {
  const id = useId();
  return (
    <span className="group relative inline-flex align-middle">
      <button
        type="button"
        aria-label={label}
        aria-describedby={id}
        className="inline-flex h-5 w-5 items-center justify-center rounded-pill text-ink-faint transition-colors hover:text-ink focus-visible:text-ink"
      >
        <Info size={15} strokeWidth={2} aria-hidden />
      </button>
      <span
        id={id}
        role="tooltip"
        className="pointer-events-none invisible absolute left-1/2 top-full z-40 mt-2 w-max max-w-[300px] -translate-x-1/2 rounded-tile bg-ink px-3.5 py-2.5 text-left text-xs font-normal normal-case leading-relaxed tracking-normal text-white opacity-0 shadow-pop transition-opacity duration-150 group-focus-within:visible group-focus-within:opacity-100 group-hover:visible group-hover:opacity-100"
      >
        {children}
      </span>
    </span>
  );
}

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

export function Badge({
  tone = "neutral",
  children,
}: {
  tone?: "neutral" | "accent" | "good" | "warn" | "bad";
  children: ReactNode;
}) {
  const styles = {
    neutral: "bg-surface-sunken text-ink-muted border-line",
    accent: "bg-accent-soft text-accent-strong border-accent/20",
    good: "bg-good/[0.12] text-good-ink border-good/20",
    warn: "bg-warn/[0.13] text-warn-ink border-warn/25",
    bad: "bg-bad/[0.10] text-bad-ink border-bad/20",
  }[tone];
  return (
    <span className={`inline-flex items-center gap-1 rounded-pill border px-2.5 py-0.5 text-xs font-medium ${styles}`}>
      {children}
    </span>
  );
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

export function Segmented<T extends string>({
  value,
  options,
  onChange,
  label,
}: {
  value: T;
  options: { value: T; label: string }[];
  onChange: (v: T) => void;
  label: string;
}) {
  return (
    <div
      role="radiogroup"
      aria-label={label}
      className="inline-flex rounded-pill border border-white bg-white/70 p-1 shadow-card"
    >
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          onClick={() => onChange(o.value)}
          className={`rounded-pill px-3.5 py-1.5 text-xs font-medium transition-colors ${o.value === value ? "bg-ink text-white" : "text-ink-muted hover:text-ink"}`}
        >
          {o.label}
        </button>
      ))}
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

export function RecoveryCodes({ codes }: { codes: string[] }) {
  const text = codes.join("\n");
  const download = () => {
    const blob = new Blob([`SeekaDock recovery codes\nEach code works once.\n\n${text}\n`], { type: "text/plain" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "seekadock-recovery-codes.txt";
    a.click();
    URL.revokeObjectURL(a.href);
  };
  return (
    <div className="space-y-3">
      <ul className="grid grid-cols-2 gap-2 rounded-tile border border-line bg-surface-sunken p-4 font-mono text-sm text-ink">
        {codes.map((c) => (
          <li key={c}>{c}</li>
        ))}
      </ul>
      <div className="flex gap-2">
        <Button variant="secondary" size="sm" onClick={() => void navigator.clipboard?.writeText(text)}>
          <Copy size={14} aria-hidden /> Copy
        </Button>
        <Button variant="secondary" size="sm" onClick={download}>
          <Download size={14} aria-hidden /> Download
        </Button>
      </div>
    </div>
  );
}

export function Checkbox({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <label className="flex cursor-pointer items-center gap-2.5 text-sm text-ink">
      <input
        type="checkbox"
        className="h-4 w-4 rounded accent-accent"
        checked={checked}
        onChange={(e) => onChange(e.target.checked)}
      />
      <span>{label}</span>
    </label>
  );
}

export function Select({
  label,
  value,
  onChange,
  options,
  hint,
}: {
  label: string;
  value: string;
  onChange: (v: string) => void;
  options: { value: string; label: string; disabled?: boolean }[];
  hint?: ReactNode;
}) {
  const id = useId();
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-sm font-medium text-ink">
        {label}
      </label>
      <select
        id={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        className="block h-11 w-full rounded-control border border-line bg-white px-3 text-sm text-ink hover:border-line-strong focus:border-accent focus:outline-none focus:ring-4 focus:ring-accent/15"
      >
        {options.map((o) => (
          <option key={o.value} value={o.value} disabled={o.disabled}>
            {o.label}
          </option>
        ))}
      </select>
      {hint && <p className="text-xs text-ink-faint">{hint}</p>}
    </div>
  );
}

export function TextArea({
  label,
  hint,
  value,
  onChange,
  rows = 3,
  placeholder,
}: {
  label: string;
  hint?: ReactNode;
  value: string;
  onChange: (v: string) => void;
  rows?: number;
  placeholder?: string;
}) {
  const id = useId();
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-sm font-medium text-ink">
        {label}
      </label>
      <textarea
        id={id}
        rows={rows}
        value={value}
        placeholder={placeholder}
        onChange={(e) => onChange(e.target.value)}
        className="block w-full rounded-control border border-line bg-white px-3.5 py-2.5 text-sm text-ink placeholder:text-ink-faint hover:border-line-strong focus:border-accent focus:outline-none focus:ring-4 focus:ring-accent/15"
      />
      {hint && <p className="text-xs text-ink-faint">{hint}</p>}
    </div>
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

/** Secrets shows values that are visible only once, with copy buttons. */
export function Secrets({
  title,
  items,
  onDismiss,
}: {
  title: string;
  items: { label: string; value: string; secret?: boolean }[];
  onDismiss: () => void;
}) {
  const all = items.map((i) => `${i.label}: ${i.value}`).join("\n");
  return (
    <div className="rounded-tile border border-good/25 bg-good/[0.08] p-4" role="status">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="text-sm font-medium text-good-ink">{title}</div>
          <p className="mt-1 text-xs text-ink-muted">
            Copy the password now. For your security it is not stored and won't be shown again.
          </p>
        </div>
        <div className="flex gap-2">
          <Button size="sm" variant="secondary" onClick={() => void navigator.clipboard?.writeText(all)}>
            <Copy size={14} aria-hidden /> Copy all
          </Button>
          <Button size="sm" variant="ghost" onClick={onDismiss}>
            Done
          </Button>
        </div>
      </div>
      <dl className="mt-3 grid gap-2 sm:grid-cols-2">
        {items.map((i) => (
          <div key={i.label} className="rounded-control border border-line bg-white px-3 py-2">
            <dt className="text-xs text-ink-faint">{i.label}</dt>
            <dd className="mt-0.5 flex items-center justify-between gap-2">
              <span className={`break-all font-mono text-sm ${i.secret ? "text-ink" : "text-ink"}`}>{i.value}</span>
              <button
                type="button"
                aria-label={`Copy ${i.label}`}
                title={`Copy ${i.label}`}
                className="shrink-0 text-ink-faint hover:text-ink"
                onClick={() => void navigator.clipboard?.writeText(i.value)}
              >
                <Copy size={14} aria-hidden />
              </button>
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

/** EmptyState is the centred placeholder for an empty list. */
export function EmptyState({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-3 py-10 text-center">
      <span className="flex h-14 w-14 items-center justify-center rounded-pill bg-accent-soft text-accent-strong">
        {icon}
      </span>
      <div className="text-sm font-medium">{title}</div>
      {children && <div className="max-w-sm text-sm text-ink-muted">{children}</div>}
    </div>
  );
}

/** Modal is a centred dialog over a dimmed page; Escape and the backdrop close it. */
export function Modal({
  title,
  description,
  onClose,
  children,
  wide = false,
}: {
  title: string;
  description?: ReactNode;
  onClose: () => void;
  children: ReactNode;
  wide?: boolean;
}) {
  const id = useId();
  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    document.addEventListener("keydown", esc);
    return () => document.removeEventListener("keydown", esc);
  }, [onClose]);
  return (
    <div
      className="fixed inset-0 z-50 flex items-end justify-center bg-ink/25 p-4 backdrop-blur-sm sm:items-center"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={id}
        className={`page-enter max-h-[90vh] w-full overflow-auto rounded-card border border-white bg-white p-7 shadow-pop ${wide ? "max-w-3xl" : "max-w-lg"}`}
      >
        <h2 id={id} className="text-xl font-semibold tracking-[-0.01em]">
          {title}
        </h2>
        {description && <p className="mt-1 text-sm text-ink-muted">{description}</p>}
        <div className="mt-5">{children}</div>
      </div>
    </div>
  );
}
