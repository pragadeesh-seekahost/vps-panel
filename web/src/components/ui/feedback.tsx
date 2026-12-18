import { ReactNode, useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Info } from "lucide-react";

const alertTones = {
  error: "border-bad/25 bg-bad/[0.07] text-bad-ink",
  info: "border-line bg-surface text-ink",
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

const screenMargin = 16;

export function InfoTip({ children, label = "More information" }: { children: ReactNode; label?: string }) {
  const id = useId();
  const tip = useRef<HTMLSpanElement>(null);
  const [open, setOpen] = useState(false);
  const [shift, setShift] = useState(0);

  useLayoutEffect(() => {
    if (!open || !tip.current) return;
    const r = tip.current.getBoundingClientRect();
    const left = r.left - shift;
    const fitted = Math.min(Math.max(left, screenMargin), window.innerWidth - screenMargin - r.width);
    setShift(fitted - left);
  }, [open, shift]);

  return (
    <span
      className="relative inline-flex align-middle"
      onMouseEnter={() => setOpen(true)}
      onMouseLeave={() => setOpen(false)}
      onFocus={() => setOpen(true)}
      onBlur={() => setOpen(false)}
      onKeyDown={(e) => e.key === "Escape" && setOpen(false)}
    >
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
        ref={tip}
        role="tooltip"
        hidden={!open}
        style={{ marginLeft: shift }}
        className="pointer-events-none absolute left-1/2 top-full z-40 mt-2 w-max max-w-[min(300px,calc(100vw-32px))] -translate-x-1/2 rounded-tile bg-ink px-3.5 py-2.5 text-left text-xs font-normal normal-case leading-relaxed tracking-normal text-white shadow-pop"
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
    neutral: "bg-surface-sunken text-ink-muted border-transparent",
    accent: "bg-accent-soft text-accent-strong border-transparent",
    good: "bg-good/[0.10] text-good-ink border-transparent",
    warn: "bg-warn/[0.12] text-warn-ink border-transparent",
    bad: "bg-bad/[0.09] text-bad-ink border-transparent",
  }[tone];
  return (
    <span className={`inline-flex items-center gap-1 rounded-[6px] border px-2 py-0.5 text-xs font-medium ${styles}`}>
      {children}
    </span>
  );
}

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
  // On the page itself, outside any card, so no card can clip or stack over the overlay.
  return createPortal(
    <div
      className="fixed inset-0 z-50 flex items-end justify-center bg-ink/30 p-4 sm:items-center"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={id}
        className={`page-enter max-h-[90vh] w-full overflow-auto rounded-card border border-line bg-surface p-7 shadow-pop ${wide ? "max-w-3xl" : "max-w-lg"}`}
      >
        <h2 id={id} className="text-xl font-semibold tracking-[-0.01em]">
          {title}
        </h2>
        {description && <p className="mt-1 text-sm text-ink-muted">{description}</p>}
        <div className="mt-5">{children}</div>
      </div>
    </div>,
    document.body,
  );
}

const chipTones = {
  accent: "bg-accent-soft text-accent-strong",
  sea: "bg-sea-soft text-sea",
  plum: "bg-plum-soft text-plum",
  sun: "bg-sun-soft text-sun",
  coral: "bg-coral-soft text-coral",
  good: "bg-good/[0.12] text-good-ink",
  warn: "bg-warn/[0.14] text-warn-ink",
  bad: "bg-bad/[0.10] text-bad-ink",
};
export type ChipTone = keyof typeof chipTones;

/** A section's icon on a soft patch of its colour. */
export function IconChip({ tone = "accent", children }: { tone?: ChipTone; children: ReactNode }) {
  return (
    <span
      className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-[9px] [&>svg]:h-[17px] [&>svg]:w-[17px] ${chipTones[tone]}`}
      aria-hidden
    >
      {children}
    </span>
  );
}
