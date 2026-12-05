import { type ReactNode, useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { MoreHorizontal } from "lucide-react";

/** RowMenu opens above everything else (a portal) so the table's scroll
 * container never clips it; it opens upwards near the bottom of the window. */
export function RowMenu({ children }: { children: ReactNode }) {
  const [pos, setPos] = useState<{
    top?: number;
    bottom?: number;
    right: number;
  }>();
  const button = useRef<HTMLButtonElement>(null);
  const menu = useRef<HTMLDivElement>(null);
  const open = pos !== undefined;
  useEffect(() => {
    if (!open) return;
    const close = (e: Event) => {
      if (e.type === "keydown" && (e as KeyboardEvent).key !== "Escape") return;
      if (
        e.type === "mousedown" &&
        (menu.current?.contains(e.target as Node) || button.current?.contains(e.target as Node))
      )
        return;
      setPos(undefined);
    };
    document.addEventListener("mousedown", close);
    document.addEventListener("keydown", close);
    window.addEventListener("scroll", close, true);
    window.addEventListener("resize", close);
    return () => {
      document.removeEventListener("mousedown", close);
      document.removeEventListener("keydown", close);
      window.removeEventListener("scroll", close, true);
      window.removeEventListener("resize", close);
    };
  }, [open]);
  const toggle = () => {
    if (open || !button.current) {
      setPos(undefined);
      return;
    }
    const r = button.current.getBoundingClientRect();
    const right = window.innerWidth - r.right;
    setPos(
      window.innerHeight - r.bottom < 340
        ? { bottom: window.innerHeight - r.top + 4, right }
        : { top: r.bottom + 4, right },
    );
  };
  return (
    <>
      <button
        ref={button}
        type="button"
        aria-label="More actions"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={(e) => {
          e.stopPropagation();
          toggle();
        }}
        className="inline-flex h-8 w-8 items-center justify-center rounded-control text-ink-muted hover:bg-surface-raised hover:text-ink"
      >
        <MoreHorizontal size={16} aria-hidden />
      </button>
      {open &&
        createPortal(
          <div
            ref={menu}
            role="menu"
            style={{ top: pos.top, bottom: pos.bottom, right: pos.right }}
            className="fixed z-[60] w-52 rounded-card border border-line bg-surface-raised p-1.5 shadow-card"
            onClick={() => setPos(undefined)}
          >
            {children}
          </div>,
          document.body,
        )}
    </>
  );
}

export function MenuItem({
  icon,
  label,
  onClick,
  danger,
}: {
  icon: ReactNode;
  label: string;
  onClick: () => void;
  danger?: boolean;
}) {
  return (
    <button
      type="button"
      role="menuitem"
      onClick={(e) => {
        e.stopPropagation();
        onClick();
      }}
      className={`flex w-full items-center gap-2 rounded-control px-3 py-2 text-left text-sm ${danger ? "text-bad hover:bg-bad/10" : "text-ink-muted hover:bg-surface hover:text-ink"}`}
    >
      {icon}
      {label}
    </button>
  );
}
