import { MARK, NAME, NAME_ACCENT } from "./brand-art";

const ink = "rgb(var(--ink))";
const accent = "#2196F3";

/** The SeekaDock mark, drawn in the text colour so it reads on light and dark. */
export function BrandMark({ height = 28 }: { height?: number }) {
  return (
    <svg
      height={height}
      width={(height * MARK.width) / MARK.height}
      viewBox={`0 0 ${MARK.width} ${MARK.height}`}
      aria-hidden
      className="block shrink-0"
    >
      <path d={MARK.d} fill={ink} />
    </svg>
  );
}

function BrandName({ height }: { height: number }) {
  return (
    <svg
      height={height}
      width={(height * NAME.width) / NAME.height}
      viewBox={`0 0 ${NAME.width} ${NAME.height}`}
      aria-hidden
      className="block shrink-0"
    >
      <path d={NAME.d} fill={ink} />
      <path d={NAME_ACCENT} fill={accent} />
    </svg>
  );
}

export function Brand() {
  return (
    <span className="flex select-none items-center gap-2.5" role="img" aria-label="SeekaDock">
      <BrandMark />
      <BrandName height={20} />
    </span>
  );
}
