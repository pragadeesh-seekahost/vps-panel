// Shared UI components. Colours and radii come only from the design tokens
// (src/index.css → tailwind.config.js): containers use rounded-card (20px),
// controls rounded-control (12px), and the single accent is #2196F3.
import { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode, useEffect, useId } from "react";
import { Copy, Download, ServerCog } from "lucide-react";

type Variant = "primary" | "secondary" | "danger" | "ghost";

const buttonStyles: Record<Variant, string> = {
  primary: "bg-accent text-accent-ink hover:bg-accent-strong shadow-glow",
  secondary: "bg-surface-raised text-ink border border-line hover:border-line-strong hover:bg-surface-raised/80",
  danger: "bg-bad text-white hover:bg-bad/90",
  ghost: "text-ink-muted hover:text-ink hover:bg-surface-raised",
};

export function Button({
  variant = "primary",
  size = "md",
  className = "",
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; size?: "sm" | "md" }) {
  const sizing = size === "sm" ? "h-8 px-3 text-xs" : "h-10 px-4 text-sm";
  return (
    <button
      type="button"
      {...props}
      className={`inline-flex items-center justify-center gap-2 rounded-control font-medium transition-colors disabled:cursor-not-allowed disabled:opacity-50 disabled:shadow-none ${sizing} ${buttonStyles[variant]} ${className}`}
    />
  );
}

export function IconButton({ label, className = "", children, ...props }: ButtonHTMLAttributes<HTMLButtonElement> & { label: string }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      {...props}
      className={`inline-flex h-10 w-10 items-center justify-center rounded-control border border-line bg-surface text-ink-muted transition-colors hover:border-line-strong hover:text-ink ${className}`}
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
        className="block h-11 w-full rounded-control border border-line bg-surface-sunken px-3.5 text-sm text-ink placeholder:text-ink-faint transition-colors focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30 aria-[invalid=true]:border-bad"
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
  error: "border-bad/30 bg-bad/10 text-[rgb(255_180_178)]",
  info: "border-accent/30 bg-accent/10 text-[rgb(178_218_252)]",
  success: "border-good/30 bg-good/10 text-[rgb(170_236_200)]",
  warning: "border-warn/30 bg-warn/10 text-[rgb(250_220_160)]",
};

export function Alert({ tone = "error", children }: { tone?: keyof typeof alertTones; children: ReactNode }) {
  return (
    <div role={tone === "error" ? "alert" : "status"} className={`rounded-control border px-3.5 py-3 text-sm ${alertTones[tone]}`}>
      {children}
    </div>
  );
}

/** Card is the 20px-radius container every panel section sits in. */
export function Card({
  title,
  description,
  actions,
  children,
  className = "",
  padded = true,
}: {
  title?: ReactNode;
  description?: ReactNode;
  actions?: ReactNode;
  children: ReactNode;
  className?: string;
  padded?: boolean;
}) {
  return (
    <section className={`rounded-card border border-line bg-surface shadow-card ${className}`}>
      {(title || actions) && (
        <header className="flex flex-wrap items-start justify-between gap-3 px-5 pt-5">
          <div className="min-w-0">
            {title && <h2 className="text-base font-semibold text-ink">{title}</h2>}
            {description && <p className="mt-1 text-sm text-ink-muted">{description}</p>}
          </div>
          {actions}
        </header>
      )}
      <div className={padded ? "p-5" : ""}>{children}</div>
    </section>
  );
}

/** Tile is a nested, sunken block inside a Card (12px radius). */
export function Tile({ children, className = "" }: { children: ReactNode; className?: string }) {
  return <div className={`rounded-control border border-line bg-surface-sunken p-4 ${className}`}>{children}</div>;
}

export function Badge({ tone = "neutral", children }: { tone?: "neutral" | "accent" | "good" | "warn" | "bad"; children: ReactNode }) {
  const styles = {
    neutral: "bg-surface-raised text-ink-muted border-line",
    accent: "bg-accent/15 text-[rgb(144_202_249)] border-accent/30",
    good: "bg-good/15 text-[rgb(140_230_180)] border-good/30",
    warn: "bg-warn/15 text-[rgb(250_210_140)] border-warn/30",
    bad: "bg-bad/15 text-[rgb(255_160_158)] border-bad/30",
  }[tone];
  return <span className={`inline-flex items-center gap-1 rounded-pill border px-2 py-0.5 text-xs font-medium ${styles}`}>{children}</span>;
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
    <div className="rounded-card border border-line bg-surface p-5 shadow-card">
      <div className="flex items-center justify-between gap-3">
        <div className="flex items-center gap-2 text-[11px] font-medium uppercase tracking-[0.14em] text-ink-muted">
          <span className="text-ink-faint">{icon}</span>
          {label}
        </div>
        {badge}
      </div>
      <div className="mt-4 flex items-baseline gap-3">
        <div className="text-[28px] font-semibold leading-none tracking-tight tabular-nums text-ink">{value}</div>
      </div>
      {detail && <div className="mt-2 truncate text-xs text-ink-muted">{detail}</div>}
      {meter !== undefined && (
        <div className="mt-4 h-1.5 overflow-hidden rounded-pill bg-surface-raised" role="meter" aria-valuenow={meter} aria-valuemin={0} aria-valuemax={100} aria-label={label}>
          <div className={`h-full rounded-pill ${meter >= 90 ? "bg-bad" : meter >= 75 ? "bg-warn" : "bg-accent"}`} style={{ width: `${Math.min(100, Math.max(0, meter))}%` }} />
        </div>
      )}
    </div>
  );
}

export function PageHeader({ title, subtitle, actions }: { title: string; subtitle?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-end justify-between gap-4">
      <div>
        <h1 className="text-[22px] font-semibold tracking-tight text-ink">{title}</h1>
        {subtitle && <p className="mt-1 text-sm text-ink-muted">{subtitle}</p>}
      </div>
      {actions && <div className="flex items-center gap-2">{actions}</div>}
    </header>
  );
}

export function Segmented<T extends string>({ value, options, onChange, label }: { value: T; options: { value: T; label: string }[]; onChange: (v: T) => void; label: string }) {
  return (
    <div role="radiogroup" aria-label={label} className="inline-flex rounded-control border border-line bg-surface-sunken p-1">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          role="radio"
          aria-checked={o.value === value}
          onClick={() => onChange(o.value)}
          className={`rounded-[9px] px-3 py-1.5 text-xs font-medium transition-colors ${o.value === value ? "bg-accent text-accent-ink" : "text-ink-muted hover:text-ink"}`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

// AuthLayout centres a single card for the claim and sign-in screens.
export function AuthLayout({ title, subtitle, children, step }: { title: string; subtitle?: ReactNode; children: ReactNode; step?: string }) {
  return (
    <main className="flex min-h-screen items-center justify-center px-4 py-10">
      <div className="w-full max-w-md">
        <div className="mb-8 flex items-center justify-center gap-2.5">
          <span className="flex h-10 w-10 items-center justify-center rounded-control bg-accent text-accent-ink shadow-glow">
            <ServerCog size={20} aria-hidden />
          </span>
          <span className="text-lg font-semibold tracking-tight">Server Panel</span>
        </div>
        <div className="rounded-card border border-line bg-surface p-6 shadow-card sm:p-8">
          {step && <div className="mb-2 text-xs font-medium uppercase tracking-[0.14em] text-accent">{step}</div>}
          <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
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
    const blob = new Blob([`Server Panel recovery codes\nEach code works once.\n\n${text}\n`], { type: "text/plain" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = "server-panel-recovery-codes.txt";
    a.click();
    URL.revokeObjectURL(a.href);
  };
  return (
    <div className="space-y-3">
      <ul className="grid grid-cols-2 gap-2 rounded-control border border-line bg-surface-sunken p-4 font-mono text-sm text-ink">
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

export function Checkbox({ label, checked, onChange }: { label: string; checked: boolean; onChange: (v: boolean) => void }) {
  return (
    <label className="flex cursor-pointer items-center gap-2.5 text-sm text-ink">
      <input type="checkbox" className="h-4 w-4 rounded accent-accent" checked={checked} onChange={(e) => onChange(e.target.checked)} />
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
        className="block h-11 w-full rounded-control border border-line bg-surface-sunken px-3 text-sm text-ink focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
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
        className="block w-full rounded-control border border-line bg-surface-sunken px-3.5 py-2.5 text-sm text-ink placeholder:text-ink-faint focus:border-accent focus:outline-none focus:ring-2 focus:ring-accent/30"
      />
      {hint && <p className="text-xs text-ink-faint">{hint}</p>}
    </div>
  );
}

/** Tabs is a row of links that switch sub-pages (the URL holds the tab). */
export function Tabs({ tabs, current, onSelect, label }: { tabs: { id: string; label: string; icon?: ReactNode }[]; current: string; onSelect: (id: string) => void; label: string }) {
  return (
    <nav aria-label={label} className="-mx-1 flex gap-1 overflow-x-auto px-1 pb-1">
      {tabs.map((t) => {
        const active = t.id === current;
        return (
          <button
            key={t.id}
            type="button"
            aria-current={active ? "page" : undefined}
            onClick={() => onSelect(t.id)}
            className={`inline-flex h-10 shrink-0 items-center gap-2 rounded-control border px-4 text-sm font-medium transition-colors ${
              active ? "border-accent/40 bg-accent/15 text-[rgb(144_202_249)]" : "border-transparent text-ink-muted hover:border-line hover:bg-surface hover:text-ink"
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
export function Secrets({ title, items, onDismiss }: { title: string; items: { label: string; value: string; secret?: boolean }[]; onDismiss: () => void }) {
  const all = items.map((i) => `${i.label}: ${i.value}`).join("\n");
  return (
    <div className="rounded-control border border-good/30 bg-good/10 p-4" role="status">
      <div className="flex flex-wrap items-start justify-between gap-2">
        <div>
          <div className="text-sm font-medium text-[rgb(170_236_200)]">{title}</div>
          <p className="mt-1 text-xs text-ink-muted">Copy the password now. For your security it is not stored and won't be shown again.</p>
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
          <div key={i.label} className="rounded-control border border-line bg-surface-sunken px-3 py-2">
            <dt className="text-[11px] uppercase tracking-[0.12em] text-ink-faint">{i.label}</dt>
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
      <span className="flex h-12 w-12 items-center justify-center rounded-card bg-accent/15 text-accent">{icon}</span>
      <div className="text-sm font-medium">{title}</div>
      {children && <div className="max-w-sm text-sm text-ink-muted">{children}</div>}
    </div>
  );
}

/** Modal is a centred dialog over a dimmed page; Escape and the backdrop close it. */
export function Modal({ title, description, onClose, children, wide = false }: { title: string; description?: ReactNode; onClose: () => void; children: ReactNode; wide?: boolean }) {
  const id = useId();
  useEffect(() => {
    const esc = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    document.addEventListener("keydown", esc);
    return () => document.removeEventListener("keydown", esc);
  }, [onClose]);
  return (
    <div className="fixed inset-0 z-50 flex items-end justify-center bg-black/60 p-4 backdrop-blur-sm sm:items-center" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div role="dialog" aria-modal="true" aria-labelledby={id} className={`max-h-[90vh] w-full overflow-auto rounded-card border border-line bg-surface p-6 shadow-card ${wide ? "max-w-3xl" : "max-w-lg"}`}>
        <h2 id={id} className="text-base font-semibold">
          {title}
        </h2>
        {description && <p className="mt-1 text-sm text-ink-muted">{description}</p>}
        <div className="mt-5">{children}</div>
      </div>
    </div>
  );
}
