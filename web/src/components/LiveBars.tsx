import { YAxis, nicePercent, ticks, useBoxSize } from "./chart";

interface Sample {
  t: number; // ms since epoch
  value: number; // 0-100
}

/**
 * Bar chart in the overview style: hatched bars with the latest reading
 * highlighted in the accent colour and labelled. It fills its box (at least
 * 220 px tall) and draws at the box's real size, so the text stays the same
 * size however tall the box is.
 */
export default function LiveBars({
  samples,
  label,
  slots = 24,
  className = "",
}: {
  samples: Sample[];
  label: string;
  slots?: number;
  className?: string;
}) {
  const [box, { w, h }] = useBoxSize<HTMLDivElement>();
  const top = 28;
  const bottom = 26;
  const left = 48;
  const right = 4;
  const plotH = h - top - bottom;
  const slotW = (w - left - right) / slots;
  const barW = Math.min(34, slotW * 0.62);
  const padded: (Sample | null)[] = [...Array<null>(Math.max(0, slots - samples.length)).fill(null), ...samples];
  const last = samples[samples.length - 1];
  // Scale the axis to the data so low readings stay visible.
  const peak = Math.max(0, ...samples.map((s) => s.value));
  const yMax = nicePercent(peak, 1.25);

  return (
    <div ref={box} className={`relative min-h-[220px] w-full ${className}`}>
      <svg
        width={w}
        height={h}
        viewBox={`0 0 ${w} ${h}`}
        role="img"
        aria-label={`${label}${last ? `, now ${Math.round(last.value)}%` : ""}`}
        className="absolute inset-0 h-full w-full"
      >
        <defs>
          <pattern id="hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="6" height="6" fill="rgb(var(--surface-raised))" />
            <line x1="0" y1="0" x2="0" y2="6" stroke="rgb(var(--line-strong))" strokeWidth="1.5" />
          </pattern>
        </defs>
        <YAxis
          values={ticks(yMax, 4)}
          y={(v) => top + plotH - (v / yMax) * plotH}
          left={left}
          right={w - right}
          label={(v) => `${Number.isInteger(v) ? v : v.toFixed(1)}%`}
          fontSize={13}
        />
        {padded.map((s, i) => {
          const x = left + i * slotW + (slotW - barW) / 2;
          if (!s) {
            return (
              <rect
                key={i}
                x={x}
                y={top + plotH - 6}
                width={barW}
                height={6}
                rx={3}
                fill="rgb(var(--surface-raised))"
              />
            );
          }
          const bh = Math.max(6, (Math.min(s.value, yMax) / yMax) * plotH);
          const isLast = s === last;
          return (
            <g key={s.t}>
              <rect
                x={x}
                y={top + plotH - bh}
                width={barW}
                height={bh}
                rx={8}
                fill={isLast ? "rgb(var(--accent))" : "url(#hatch)"}
              />
              {!isLast && (
                <rect
                  x={x + barW * 0.25}
                  y={top + plotH - bh + 6}
                  width={barW * 0.5}
                  height={3}
                  rx={1.5}
                  fill="rgb(var(--accent) / 0.8)"
                />
              )}
              {isLast &&
                (() => {
                  // Keep the reading's pill inside the chart, even for the
                  // right-most bar or a bar that reaches the top.
                  const pillW = 52;
                  const cx = Math.min(Math.max(x + barW / 2, left + pillW / 2), w - pillW / 2 - 1);
                  const py = Math.max(1, top + plotH - bh - 28);
                  return (
                    <>
                      <rect
                        x={cx - pillW / 2}
                        y={py}
                        width={pillW}
                        height={22}
                        rx={11}
                        fill="rgb(var(--accent) / 0.18)"
                        stroke="rgb(var(--accent) / 0.5)"
                      />
                      <text
                        x={cx}
                        y={py + 16}
                        textAnchor="middle"
                        fontSize="13"
                        fontWeight="600"
                        fill="rgb(var(--ink))"
                      >
                        {Math.round(s.value)}%
                      </text>
                    </>
                  );
                })()}
            </g>
          );
        })}
        <text x={left} y={h - 6} fontSize="13" fill="rgb(var(--ink-faint))">
          {samples.length > 1
            ? `${Math.round((samples[samples.length - 1]!.t - samples[0]!.t) / 1000 / 60)} min ago`
            : ""}
        </text>
        <text x={w} y={h - 6} textAnchor="end" fontSize="13" fill="rgb(var(--ink-faint))">
          now
        </text>
      </svg>
    </div>
  );
}
