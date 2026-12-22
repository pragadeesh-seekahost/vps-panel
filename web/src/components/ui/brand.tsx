import Wordmark from "../Wordmark";

/** The SeekaDock mark: three docked bars on a blue tile. */
export function BrandMark({ size = 30 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 36 36" aria-hidden>
      <rect width="36" height="36" rx="10" fill="rgb(var(--brand))" />
      <rect x="9" y="10" width="13" height="4.5" rx="2.25" fill="#fff" fillOpacity="0.55" />
      <rect x="12" y="16" width="15" height="4.5" rx="2.25" fill="#fff" />
      <rect x="9" y="22" width="18" height="4.5" rx="2.25" fill="#fff" fillOpacity="0.8" />
    </svg>
  );
}

export function Brand() {
  return (
    <span className="flex select-none items-center gap-2.5" role="img" aria-label="SeekaDock">
      <BrandMark />
      <Wordmark height={14} />
    </span>
  );
}
