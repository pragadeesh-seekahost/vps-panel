import { ChevronRight, Home } from "lucide-react";

export function Breadcrumbs({ path, onNavigate }: { path: string; onNavigate: (p: string) => void }) {
  const parts = path ? path.split("/") : [];
  return (
    <nav aria-label="Folder" className="flex min-w-0 flex-wrap items-center gap-1 text-sm">
      <button
        type="button"
        onClick={() => onNavigate("")}
        className="inline-flex items-center gap-1.5 rounded-control px-2 py-1 text-ink-muted hover:bg-surface-raised hover:text-ink"
      >
        <Home size={15} aria-hidden /> Home
      </button>
      {parts.map((p, i) => {
        const to = parts.slice(0, i + 1).join("/");
        const last = i === parts.length - 1;
        return (
          <span key={to} className="flex items-center gap-1">
            <ChevronRight size={14} className="text-ink-faint" aria-hidden />
            <button
              type="button"
              onClick={() => onNavigate(to)}
              aria-current={last ? "page" : undefined}
              className={`max-w-[16rem] truncate rounded-control px-2 py-1 ${last ? "font-medium text-ink" : "text-ink-muted hover:bg-surface-raised hover:text-ink"}`}
            >
              {p}
            </button>
          </span>
        );
      })}
    </nav>
  );
}
