import { useLayoutEffect, useRef, useState } from "react";

/** The size of a box, kept up to date, so a chart can draw at its real size. */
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

/** The top of a count axis: 1, 2 or 5 times a power of ten, at least `least`. */
export function niceMax(v: number, least = 0): number {
  if (v <= least) return least || 1;
  const exp = Math.pow(10, Math.floor(Math.log10(v)));
  const n = v / exp;
  return (n <= 1 ? 1 : n <= 2 ? 2 : n <= 5 ? 5 : 10) * exp;
}

/** The top of a percent axis, leaving `headroom` above the peak. */
export function nicePercent(peak: number, headroom: number): number {
  return [10, 25, 50, 100].find((m) => peak * headroom <= m) ?? 100;
}

/** The top of a size axis in binary steps (1 MB at least). */
export function niceBytes(v: number): number {
  if (v <= 0) return 1024 * 1024;
  const exp = Math.pow(1024, Math.floor(Math.log(v) / Math.log(1024)));
  const n = v / exp;
  return ([1, 2, 4, 8, 16, 32, 64, 128, 256, 512, 1024].find((s) => s >= n) ?? 1024) * exp;
}

/** Evenly spaced axis values from 0 to max. */
export function ticks(max: number, parts: number): number[] {
  return Array.from({ length: parts + 1 }, (_, i) => (i / parts) * max);
}

/** Horizontal grid lines with their labels left of the plot. */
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
