import { useEffect, useState } from "react";

export interface Sample {
  t: number; // ms since epoch
  value: number; // 0-100
}

// useSampler keeps the last `size` readings of a value that changes on each
// poll, so the overview can draw a short live history before the Phase 2
// metrics collector stores real history on the server.
export function useSampler(value: number | undefined, size = 24): Sample[] {
  const [samples, setSamples] = useState<Sample[]>([]);
  useEffect(() => {
    if (value === undefined || Number.isNaN(value)) return;
    setSamples((s) => [...s, { t: Date.now(), value }].slice(-size));
  }, [value, size]);
  return samples;
}

/**
 * Bar chart in the overview style: hatched dark bars with the latest reading
 * highlighted in the accent colour and labelled.
 */
export default function LiveBars({ samples, label, slots = 24 }: { samples: Sample[]; label: string; slots?: number }) {
  const w = 720;
  const h = 220;
  const top = 28;
  const bottom = 26;
  const left = 48;
  const plotH = h - top - bottom;
  const slotW = (w - left) / slots;
  const barW = Math.min(34, slotW * 0.62);
  const padded: (Sample | null)[] = [...Array(Math.max(0, slots - samples.length)).fill(null), ...samples];
  const last = samples[samples.length - 1];
  // Scale the axis to the data so low readings stay visible.
  const peak = Math.max(0, ...samples.map((s) => s.value));
  const yMax = [10, 25, 50, 100].find((m) => peak * 1.25 <= m) ?? 100;
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => f * yMax);

  return (
    <svg viewBox={`0 0 ${w} ${h}`} role="img" aria-label={`${label}${last ? `, now ${Math.round(last.value)}%` : ""}`} className="h-auto w-full">
      <defs>
        <pattern id="hatch" width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
          <rect width="6" height="6" fill="rgb(var(--surface-raised))" />
          <line x1="0" y1="0" x2="0" y2="6" stroke="rgb(var(--line-strong))" strokeWidth="1.5" />
        </pattern>
      </defs>
      {ticks.map((v) => {
        const y = top + plotH - (v / yMax) * plotH;
        return (
          <g key={v}>
            <line x1={left} x2={w} y1={y} y2={y} stroke="rgb(var(--line))" strokeDasharray={v === 0 ? undefined : "2 4"} />
            <text x={left - 8} y={y + 4} textAnchor="end" fontSize="11" fill="rgb(var(--ink-faint))">
              {Number.isInteger(v) ? v : v.toFixed(1)}%
            </text>
          </g>
        );
      })}
      {padded.map((s, i) => {
        const x = left + i * slotW + (slotW - barW) / 2;
        if (!s) {
          return <rect key={i} x={x} y={top + plotH - 6} width={barW} height={6} rx={3} fill="rgb(var(--surface-raised))" />;
        }
        const bh = Math.max(6, (Math.min(s.value, yMax) / yMax) * plotH);
        const isLast = s === last;
        return (
          <g key={s.t}>
            <rect x={x} y={top + plotH - bh} width={barW} height={bh} rx={8} fill={isLast ? "rgb(var(--accent))" : "url(#hatch)"} />
            {!isLast && <rect x={x + barW * 0.25} y={top + plotH - bh + 6} width={barW * 0.5} height={3} rx={1.5} fill="rgb(var(--accent) / 0.8)" />}
            {isLast && (
              <>
                <rect x={x + barW / 2 - 24} y={top + plotH - bh - 26} width={48} height={20} rx={10} fill="rgb(var(--accent) / 0.18)" stroke="rgb(var(--accent) / 0.5)" />
                <text x={x + barW / 2} y={top + plotH - bh - 12} textAnchor="middle" fontSize="11" fontWeight="600" fill="rgb(144 202 249)">
                  {Math.round(s.value)}%
                </text>
              </>
            )}
          </g>
        );
      })}
      <text x={left} y={h - 6} fontSize="11" fill="rgb(var(--ink-faint))">
        {samples.length > 1 ? `${Math.round((samples[samples.length - 1]!.t - samples[0]!.t) / 1000 / 60)} min ago` : ""}
      </text>
      <text x={w} y={h - 6} textAnchor="end" fontSize="11" fill="rgb(var(--ink-faint))">
        now
      </text>
    </svg>
  );
}
