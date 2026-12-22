import { useId } from "react";
import { YAxis, nicePercent, ticks, useBoxSize } from "./chart";

interface Sample {
  t: number;
  value: number;
}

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
  const hatch = useId();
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
          <pattern id={hatch} width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="6" height="6" fill="rgb(var(--brand-soft))" />
            <line x1="0" y1="0" x2="0" y2="6" stroke="rgb(var(--brand))" strokeOpacity="0.25" strokeWidth="2" />
          </pattern>
        </defs>
        <YAxis
          values={ticks(yMax, 4)}
          y={(v) => top + plotH - (v / yMax) * plotH}
          left={left}
          right={w - right}
          label={(v) => `${Number.isInteger(v) ? v : v.toFixed(1)}%`}
          fontSize={12}
        />
        {padded.map((s, i) => {
          const x = left + i * slotW + (slotW - barW) / 2;
          if (!s) {
            return <rect key={i} x={x} y={top + plotH - 6} width={barW} height={6} rx={3} fill="rgb(var(--track))" />;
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
                rx={6}
                fill={isLast ? "rgb(var(--brand))" : `url(#${hatch})`}
              />
              {isLast &&
                (() => {
                  const pillW = 52;
                  const cx = Math.min(Math.max(x + barW / 2, left + pillW / 2), w - pillW / 2 - 1);
                  const py = Math.max(1, top + plotH - bh - 28);
                  return (
                    <>
                      <rect x={cx - pillW / 2} y={py} width={pillW} height={22} rx={11} fill="rgb(var(--tip))" />
                      <text
                        x={cx}
                        y={py + 16}
                        textAnchor="middle"
                        fontSize="12"
                        fontWeight="500"
                        fill="rgb(var(--tip-ink))"
                      >
                        {Math.round(s.value)}%
                      </text>
                    </>
                  );
                })()}
            </g>
          );
        })}
        <text x={left} y={h - 6} fontSize="12" fill="rgb(var(--ink-faint))">
          {samples.length > 1
            ? `${Math.round((samples[samples.length - 1]!.t - samples[0]!.t) / 1000 / 60)} min ago`
            : ""}
        </text>
        <text x={w} y={h - 6} textAnchor="end" fontSize="12" fill="rgb(var(--ink-faint))">
          now
        </text>
      </svg>
    </div>
  );
}
