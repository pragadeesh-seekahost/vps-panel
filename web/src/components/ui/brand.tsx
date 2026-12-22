import Wordmark from "../Wordmark";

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

export function Brand({ size = 28 }: { size?: number }) {
  return (
    <span className="inline-flex select-none items-center gap-2.5" role="img" aria-label="SeekaDock">
      <BrandMark size={size} />
      <Wordmark height={Math.round(size * 0.46)} />
    </span>
  );
}
