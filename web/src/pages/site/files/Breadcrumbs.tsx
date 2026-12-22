export function Breadcrumbs({ path, onNavigate }: { path: string; onNavigate: (p: string) => void }) {
  const parts = path ? path.split("/") : [];
  const crumb = "max-w-[16rem] truncate rounded-md px-1 hover:text-brand-strong";
  return (
    <nav aria-label="Folder" className="flex min-w-0 flex-wrap items-center gap-1">
      <button
        type="button"
        onClick={() => onNavigate("")}
        aria-current={parts.length === 0 ? "page" : undefined}
        className={`${crumb} ${parts.length === 0 ? "text-ink" : "text-ink-muted"}`}
      >
        Home
      </button>
      {parts.map((p, i) => {
        const to = parts.slice(0, i + 1).join("/");
        const last = i === parts.length - 1;
        return (
          <span key={to} className="flex min-w-0 items-center gap-1">
            <span className="text-ink-faint" aria-hidden>
              /
            </span>
            <button
              type="button"
              onClick={() => onNavigate(to)}
              aria-current={last ? "page" : undefined}
              className={`${crumb} ${last ? "text-ink" : "text-ink-muted"}`}
            >
              {p}
            </button>
          </span>
        );
      })}
    </nav>
  );
}
