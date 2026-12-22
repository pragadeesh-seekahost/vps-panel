import { useLayoutEffect, useRef, useState } from "react";

export function useBoxSize<T extends HTMLElement>(initial = { w: 720, h: 220 }) {
  const ref = useRef<T>(null);
  const [size, setSize] = useState(initial);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(([e]) => {
      if (!e) return;
      const w = Math.round(e.contentRect.width);
      const h = Math.round(e.contentRect.height);
      if (w > 0) setSize((s) => ({ w, h: h > 0 ? h : s.h }));
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, size] as const;
}

export function niceMax(v: number, least = 0): number {
  if (v <= least) return least || 1;
  const exp = Math.pow(10, Math.floor(Math.log10(v)));
  const n = v / exp;
  return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * exp;
}

export function nicePercent(peak: number, headroom: number): number {
  return [10, 25, 50, 100].find((m) => peak * headroom <= m) ?? 100;
}

export function niceBytes(v: number): number {
  if (v <= 0) return 1024 * 1024;
  const exp = Math.pow(1024, Math.floor(Math.log(v) / Math.log(1024)));
  const n = v / exp;
  return ([1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024].find((s) => s >= n) ?? 1024) * exp;
}

export function ticks(max: number, parts: number): number[] {
  return Array.from({ length: parts + 1 }, (_, i) => (i / parts) * max);
}

export function YAxis({
  values,
  y,
  left,
  right,
  label,
  fontSize = 12,
}: {
  values: number[];
  y: (v: number) => number;
  left: number;
  right: number;
  label: (v: number) => string;
  fontSize?: number;
}) {
  return values.map((v) => (
    <g key={v}>
      <line
        x1={left}
        x2={right}
        y1={y(v)}
        y2={y(v)}
        stroke="rgb(var(--line))"
        strokeDasharray={v === 0 ? undefined : "2 4"}
      />
      <text x={left - 8} y={y(v) + 4} textAnchor="end" fontSize={fontSize} fill="rgb(var(--ink-faint))">
        {label(v)}
      </text>
    </g>
  ));
}

/** A half-circle dial for a score out of 100: blue up to half, green to 80, violet beyond. */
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
  const v = Math.min(1, Math.max(0, value / 100));
  return (
    <svg
      viewBox="0 0 200 110"
      className="mx-auto h-auto w-full max-w-[240px]"
      role="img"
      aria-label={`${label}: ${value} out of 100`}
    >
      <path d={arc(0, 1)} stroke="rgb(var(--line))" strokeWidth="12" fill="none" strokeLinecap="round" />
      {v > 0 && (
        <path
          d={arc(0, Math.min(v, 0.5))}
          stroke="rgb(var(--brand))"
          strokeWidth="12"
          fill="none"
          strokeLinecap="round"
        />
      )}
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

/** A tiny trend line for table rows and number cards. */
export function Spark({
  values,
  color = "brand",
}: {
  values: number[];
  color?: "brand" | "green" | "amber" | "violet";
}) {
  if (values.length < 2) return null;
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
