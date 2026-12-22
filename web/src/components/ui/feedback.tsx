import { ReactNode, useEffect, useId, useLayoutEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { Info, X } from "lucide-react";

const alertTones = {
  error: "border-red/25 bg-red-soft/60 text-red",
  info: "border-line bg-surface-muted text-ink",
  success: "border-green/25 bg-green-soft/60 text-green",
  warning: "border-amber/30 bg-amber-soft/60 text-amber",
};

export function Alert({ tone = "error", children }: { tone?: keyof typeof alertTones; children: ReactNode }) {
  return (
    <div
      role={tone === "error" ? "alert" : "status"}
      className={`rounded-xl border px-4 py-3 text-sm [overflow-wrap:anywhere] ${alertTones[tone]}`}
    >
      {children}
    </div>
  );
}

/** A soft blue note with a bar on its left: what the panel noticed, in a sentence. */
export function Insight({ children, action }: { children: ReactNode; action?: ReactNode }) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl bg-gradient-to-r from-brand-tint to-brand-soft/60 px-4 py-3.5">
      <div className="flex min-w-0 flex-1 basis-64 gap-3">
        <span className="w-[3px] shrink-0 self-stretch rounded-full bg-brand" aria-hidden />
        <div className="min-w-0 text-sm text-ink">{children}</div>
      </div>
      {action && <div className="shrink-0">{action}</div>}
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
        className="inline-flex h-5 w-5 items-center justify-center rounded-full text-ink-faint transition-colors hover:text-ink focus-visible:text-ink"
      >
        <Info size={15} strokeWidth={2} aria-hidden />
      </button>
      <span
        id={id}
        ref={tip}
        role="tooltip"
        hidden={!open}
        style={{ marginLeft: shift }}
        className="pointer-events-none absolute left-1/2 top-full z-40 mt-2 w-max max-w-[min(300px,calc(100vw-32px))] -translate-x-1/2 rounded-xl bg-tip px-3.5 py-2.5 text-left text-xs font-normal leading-relaxed text-tip-ink shadow-pop"
      >
        {children}
      </span>
    </span>
  );
}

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
    <span
      className={`inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-2 py-0.5 text-xs font-medium ${badgeTones[tone]}`}
    >
      {dot && <span className="h-1.5 w-1.5 rounded-full bg-current" aria-hidden />}
      {children}
    </span>
  );
}

/** What a card shows when it has nothing yet: a short line, and what to do about it. */
export function EmptyState({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="flex flex-col items-center gap-2 py-10 text-center">
      <div className="text-sm font-medium text-ink">{title}</div>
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
  return createPortal(
    <div
      className="fixed inset-0 z-50 flex items-end justify-center bg-ink/30 p-4 sm:items-center"
      onMouseDown={(e) => e.target === e.currentTarget && onClose()}
    >
      <div
        role="dialog"
        aria-modal="true"
        aria-labelledby={id}
        className={`max-h-[90vh] w-full overflow-auto rounded-[20px] border-card border-edge bg-surface p-7 shadow-pop ${wide ? "max-w-3xl" : "max-w-lg"}`}
      >
        <div className="flex items-start justify-between gap-4">
          <h2 id={id} className="min-w-0 text-lg font-medium [overflow-wrap:anywhere]">
            {title}
          </h2>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close"
            className="-mr-2 -mt-1 rounded-full p-1.5 text-ink-faint hover:bg-surface-muted hover:text-ink"
          >
            <X size={18} aria-hidden />
          </button>
        </div>
        {description && <p className="mt-1 text-sm text-ink-muted [overflow-wrap:anywhere]">{description}</p>}
        <div className="mt-5">{children}</div>
      </div>
    </div>,
    document.body,
  );
}
