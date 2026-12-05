import Wordmark from "../Wordmark";

/** BrandMark is SeekaDock's logo: three stacked containers on a dark disc. */
export function BrandMark({ size = 36 }: { size?: number }) {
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
