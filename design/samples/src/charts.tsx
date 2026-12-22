import { useEffect, useId, useRef, useState } from "react";

/** The width of an element in CSS pixels, kept current as it resizes. */
function useWidth(fallback: number) {
  const ref = useRef<HTMLDivElement>(null);
  const [w, setW] = useState(fallback);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => setW(Math.max(1, Math.round(e.contentRect.width))));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, w] as const;
}

/** A soft blue area chart with a dashed grid, a marker and its tooltip. Fixed height; it fills its width. */
export function AreaChart({
  values,
  max = 100,
  height = 220,
  labels,
  marker,
  unit = "%",
  color = "brand",
}: {
  values: number[];
  max?: number;
  height?: number;
  labels: string[];
  marker?: { index: number; text: string };
  unit?: string;
  color?: "brand" | "violet";
}) {
  const id = useId();
  const [box, W] = useWidth(800);
  const H = height;
  const left = 40;
  const top = 12;
  const bottom = 26;
  const step = (W - left) / (values.length - 1);
  const y = (v: number) => top + (1 - v / max) * (H - top - bottom);
  const pts = values.map((v, i) => [left + i * step, y(v)] as const);
  const line = pts.map(([x, yy], i) => `${i ? "L" : "M"}${x.toFixed(1)},${yy.toFixed(1)}`).join(" ");
  const area = `${line} L${W},${H - bottom} L${left},${H - bottom} Z`;
  const ticks = [0, 0.25, 0.5, 0.75, 1].map((f) => f * max);
  const c = `rgb(var(--${color}))`;
  const m = marker ? pts[marker.index] : undefined;
  return (
    <div ref={box}>
      <svg width={W} height={H} viewBox={`0 0 ${W} ${H}`} className="block" role="img" aria-label="Chart">
        <defs>
          <linearGradient id={`${id}g`} x1="0" x2="0" y1="0" y2="1">
            <stop offset="0" stopColor={c} stopOpacity="0.28" />
            <stop offset="1" stopColor={c} stopOpacity="0.02" />
          </linearGradient>
          <pattern id={`${id}h`} width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <line x1="0" y1="0" x2="0" y2="6" stroke={c} strokeOpacity="0.12" strokeWidth="2" />
          </pattern>
        </defs>
        {ticks.map((t) => (
          <g key={t}>
            <line x1={left} x2={W} y1={y(t)} y2={y(t)} stroke="rgb(var(--line))" strokeDasharray="3 4" />
            <text x={0} y={y(t) + 4} fontSize="11" fill="rgb(var(--ink-faint))">
              {Math.round(t)}
              {unit}
            </text>
          </g>
        ))}
        <path d={area} fill={`url(#${id}g)`} />
        <path d={area} fill={`url(#${id}h)`} />
        <path d={line} fill="none" stroke={c} strokeWidth="2" strokeLinejoin="round" />
        {labels.map((l, i) => (
          <text
            key={l + i}
            x={left + (i * (W - left)) / (labels.length - 1)}
            y={H - 6}
            fontSize="11"
            fill="rgb(var(--ink-faint))"
            textAnchor={i === 0 ? "start" : i === labels.length - 1 ? "end" : "middle"}
          >
            {l}
          </text>
        ))}
        {m && marker && (
          <g>
            <line x1={m[0]} x2={m[0]} y1={top} y2={H - bottom} stroke={c} strokeOpacity="0.35" strokeDasharray="3 3" />
            <circle cx={m[0]} cy={m[1]} r="5" fill="rgb(var(--surface))" stroke={c} strokeWidth="2.5" />
            <g transform={`translate(${Math.min(m[0] - 70, W - 150)},${Math.max(m[1] - 46, 2)})`}>
              <rect width="150" height="30" rx="15" fill="rgb(var(--tip))" />
              <text x="75" y="19" fontSize="12" fontWeight="500" fill="rgb(var(--tip-ink))" textAnchor="middle">
                {marker.text}
              </text>
            </g>
          </g>
        )}
      </svg>
    </div>
  );
}

/** Half-circle dial for a score out of 100, coloured by segment like the reference's accuracy gauge. */
export function Dial({ value, label }: { value: number; label: string }) {
  const r = 80;
  const cx = 100;
  const cy = 96;
  const arc = (from: number, to: number) => {
    const a = (p: number) => Math.PI * (1 - p);
    const [x1, y1] = [cx + r * Math.cos(a(from)), cy - r * Math.sin(a(from))];
    const [x2, y2] = [cx + r * Math.cos(a(to)), cy - r * Math.sin(a(to))];
    return `M${x1},${y1} A${r},${r} 0 0 1 ${x2},${y2}`;
  };
  const v = value / 100;
  return (
    <svg
      viewBox="0 0 200 110"
      className="mx-auto h-auto w-full max-w-[240px]"
      role="img"
      aria-label={`${label}: ${value} out of 100`}
    >
      <path d={arc(0, 1)} stroke="rgb(var(--line))" strokeWidth="12" fill="none" strokeLinecap="round" />
      <path
        d={arc(0, Math.min(v, 0.5))}
        stroke="rgb(var(--brand))"
        strokeWidth="12"
        fill="none"
        strokeLinecap="round"
      />
      {v > 0.5 && <path d={arc(0.5, Math.min(v, 0.8))} stroke="rgb(var(--green))" strokeWidth="12" fill="none" />}
      {v > 0.8 && (
        <path d={arc(0.8, v)} stroke="rgb(var(--violet))" strokeWidth="12" fill="none" strokeLinecap="round" />
      )}
      <text x={cx} y={cy - 40} textAnchor="middle" fontSize="11" fill="rgb(var(--ink-muted))">
        {label}
      </text>
      <text
        x={cx}
        y={cy - 2}
        textAnchor="middle"
        fontSize="34"
        fontWeight="500"
        fill="rgb(var(--ink))"
        letterSpacing="-1"
      >
        {value}
        <tspan fontSize="13" fill="rgb(var(--ink-muted))" dx="2">
          /100
        </tspan>
      </text>
    </svg>
  );
}

/** Thin vertical bars, newest in solid blue, older hatched: the reference's progress-bar look. */
export function Bars({
  values,
  height = 120,
  labels,
}: {
  values: number[];
  height?: number;
  labels?: [string, string];
}) {
  const id = useId();
  const max = Math.max(...values) * 1.15;
  const w = 600;
  const gap = 6;
  const bw = (w - gap * (values.length - 1)) / values.length;
  return (
    <div>
      <svg viewBox={`0 0 ${w} ${height}`} className="h-auto w-full" role="img" aria-label="Bar chart">
        <defs>
          <pattern id={id} width="6" height="6" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
            <rect width="6" height="6" fill="rgb(var(--brand-soft))" />
            <line x1="0" y1="0" x2="0" y2="6" stroke="rgb(var(--brand))" strokeOpacity="0.25" strokeWidth="2" />
          </pattern>
        </defs>
        {values.map((v, i) => {
          const h = (v / max) * height;
          const last = i === values.length - 1;
          return (
            <rect
              key={i}
              x={i * (bw + gap)}
              y={height - h}
              width={bw}
              height={h}
              rx="4"
              fill={last ? "rgb(var(--brand))" : `url(#${id})`}
            />
          );
        })}
      </svg>
      {labels && (
        <div className="mt-1.5 flex justify-between text-2xs text-ink-faint">
          <span>{labels[0]}</span>
          <span>{labels[1]}</span>
        </div>
      )}
    </div>
  );
}

/** A tiny trend line for table rows and number tiles. */
export function Spark({
  values,
  color = "brand",
}: {
  values: number[];
  color?: "brand" | "green" | "amber" | "violet";
}) {
  const max = Math.max(...values);
  const min = Math.min(...values);
  const pts = values
    .map((v, i) => `${(i / (values.length - 1)) * 100},${28 - ((v - min) / (max - min || 1)) * 24}`)
    .join(" ");
  return (
    <svg viewBox="0 0 100 30" className="h-7 w-24" aria-hidden preserveAspectRatio="none">
      <polyline
        points={pts}
        fill="none"
        stroke={`rgb(var(--${color}))`}
        strokeWidth="2"
        strokeLinejoin="round"
        vectorEffect="non-scaling-stroke"
      />
    </svg>
  );
}

export type Line = {
  label: string;
  color: "brand" | "green" | "amber" | "red" | "violet" | "pink" | "ink-faint";
  values: number[];
};

/**
 * Several lines over one time axis, with a legend above. The first line gets the soft area
 * fill; the others are plain lines, so the main measure stays the one the eye follows.
 */
export function LineChart({
  lines,
  max,
  height = 200,
  labels,
  format = (v) => `${Math.round(v)}%`,
}: {
  lines: Line[];
  max: number;
  height?: number;
  labels: string[];
  format?: (v: number) => string;
}) {
  const id = useId();
  const [box, W] = useWidth(600);
  const H = height;
  const left = 52;
  const top = 10;
  const bottom = 26;
  const n = lines[0].values.length;
  const x = (i: number) => left + (i * (W - left)) / (n - 1);
  const y = (v: number) => top + (1 - v / max) * (H - top - bottom);
  const path = (vs: number[]) => vs.map((v, i) => `${i ? "L" : "M"}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join(" ");
  const first = path(lines[0].values);
  const c0 = `rgb(var(--${lines[0].color}))`;
  return (
    <div>
      <div className="mb-4 flex flex-wrap gap-x-5 gap-y-1.5">
        {lines.map((l) => (
          <span key={l.label} className="inline-flex items-center gap-2 text-xs text-ink-muted">
            <span className="h-2 w-2 rounded-full" style={{ background: `rgb(var(--${l.color}))` }} />
            {l.label}
          </span>
        ))}
      </div>
      <div ref={box}>
        <svg
          width={W}
          height={H}
          viewBox={`0 0 ${W} ${H}`}
          className="block"
          role="img"
          aria-label={lines.map((l) => l.label).join(", ")}
        >
          <defs>
            <linearGradient id={`${id}g`} x1="0" x2="0" y1="0" y2="1">
              <stop offset="0" stopColor={c0} stopOpacity="0.22" />
              <stop offset="1" stopColor={c0} stopOpacity="0.01" />
            </linearGradient>
          </defs>
          {[0, 0.5, 1].map((f) => (
            <g key={f}>
              <line x1={left} x2={W} y1={y(f * max)} y2={y(f * max)} stroke="rgb(var(--line))" strokeDasharray="3 4" />
              <text x={0} y={y(f * max) + 4} fontSize="11" fill="rgb(var(--ink-faint))">
                {format(f * max)}
              </text>
            </g>
          ))}
          <path d={`${first} L${W},${H - bottom} L${left},${H - bottom} Z`} fill={`url(#${id}g)`} />
          {lines
            .slice()
            .reverse()
            .map((l) => (
              <path
                key={l.label}
                d={path(l.values)}
                fill="none"
                stroke={`rgb(var(--${l.color}))`}
                strokeWidth={l === lines[0] ? 2 : 1.5}
                strokeLinejoin="round"
              />
            ))}
          {labels.map((l, i) => (
            <text
              key={l + i}
              x={left + (i * (W - left)) / (labels.length - 1)}
              y={H - 6}
              fontSize="11"
              fill="rgb(var(--ink-faint))"
              textAnchor={i === 0 ? "start" : i === labels.length - 1 ? "end" : "middle"}
            >
              {l}
            </text>
          ))}
        </svg>
      </div>
    </div>
  );
}
