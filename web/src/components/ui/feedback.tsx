import { ReactNode, useEffect, useId } from "react";
import { Info } from "lucide-react";

export const alertTones = {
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
