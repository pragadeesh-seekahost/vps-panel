import { useEffect, useId, useMemo, useRef, useState } from "react";
import { MetricPoint } from "../api";
import { YAxis, niceMax, nicePercent, ticks } from "./chart";

export interface ChartSeries {
  key: string;
  label: string;
  color: string;
  points: MetricPoint[];
}

/** Drawn at the width it is shown at, so its labels keep their real size in narrow cards. */
const H = 220;
const PAD = { top: 16, right: 12, bottom: 26 };

function timeLabel(t: number, spanSeconds: number): string {
  const d = new Date(t * 1000);
  if (spanSeconds <= 2 * 86400) return d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" });
  return d.toLocaleDateString(undefined, { month: "short", day: "numeric" });
}

export default function LineChart({
  series,
  from,
  to,
  step,
  format,
  percent = false,
  label,
}: {
  series: ChartSeries[];
  from: number;
  to: number;
  step: number;
  format: (v: number) => string;
  percent?: boolean;
  label: string;
}) {
  const clipId = useId();
  const svgRef = useRef<SVGSVGElement>(null);
  const W = useWidth(svgRef);
  const [hover, setHover] = useState<number | null>(null);
  const span = Math.max(1, to - from);
  const peak = Math.max(0, ...series.flatMap((s) => s.points.map((p) => p.v)));
  const yMax = percent ? nicePercent(peak, 1.15) : niceMax(peak);
  const yTicks = ticks(yMax, 4);
  const left = Math.ceil(Math.max(...yTicks.map((v) => format(v).length)) * 7.6) + 12;
  const plotW = W - left - PAD.right;
  const plotH = H - PAD.top - PAD.bottom;
  const x = (t: number) => left + ((t - from) / span) * plotW;
  const y = (v: number) => PAD.top + plotH - (Math.min(v, yMax) / yMax) * plotH;

  const paths = useMemo(
    () =>
      series.map((s) => {
        let d = "";
        let prev: number | null = null;
        for (const p of s.points) {
          const gap = prev !== null && p.t - prev > step * 3;
          d += `${d === "" || gap ? "M" : "L"}${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`;
          prev = p.t;
        }
        return d;
      }),
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [series, from, to, yMax, W],
  );

  // The main measure gets a soft fill below its line, so it is the one the eye follows.
  const area = useMemo(() => {
    const pts = series[0]?.points ?? [];
    if (pts.length < 2) return "";
    let d = "";
    let start = pts[0]!;
    let prev = pts[0]!;
    const close = () => `L${x(prev.t).toFixed(1)} ${PAD.top + plotH} L${x(start.t).toFixed(1)} ${PAD.top + plotH}Z`;
    for (const p of pts) {
      if (d === "") d = `M${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`;
      else if (p.t - prev.t > step * 3) {
        d += close() + `M${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`;
        start = p;
      } else d += `L${x(p.t).toFixed(1)} ${y(p.v).toFixed(1)}`;
      prev = p;
    }
    return d + close();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [series, from, to, yMax, W]);

  const timeTicks = [0, 0.25, 0.5, 0.75, 1].map((f) => from + f * span);
  const empty = series.every((s) => s.points.length === 0);

  const hoverT = hover;
  const nearest = (pts: MetricPoint[]) => {
    if (hoverT === null || pts.length === 0) return undefined;
    let best = pts[0]!;
    for (const p of pts) if (Math.abs(p.t - hoverT) < Math.abs(best.t - hoverT)) best = p;
    return Math.abs(best.t - hoverT) <= step * 3 ? best : undefined;
  };
  const readings = series.map((s) => ({ s, p: nearest(s.points) }));
  const anchor = readings.find((r) => r.p)?.p;

  const onMove = (e: React.MouseEvent<SVGSVGElement>) => {
    const rect = svgRef.current?.getBoundingClientRect();
    if (!rect) return;
    const px = ((e.clientX - rect.left) / rect.width) * W;
    if (px < left || px > W - PAD.right) {
      setHover(null);
      return;
    }
    setHover(from + ((px - left) / plotW) * span);
  };

  return (
    <div className="relative">
      <svg
        ref={svgRef}
        viewBox={`0 0 ${W} ${H}`}
        className="block w-full touch-none select-none"
        style={{ height: H }}
        role="img"
        aria-label={label}
        onMouseMove={onMove}
        onMouseLeave={() => setHover(null)}
      >
        <defs>
          <clipPath id={clipId}>
            <rect x={left} y={PAD.top} width={plotW} height={plotH} />
          </clipPath>
          <linearGradient id={`${clipId}-fill`} x1="0" x2="0" y1="0" y2="1">
            <stop offset="0" stopColor={series[0]?.color} stopOpacity="0.22" />
            <stop offset="1" stopColor={series[0]?.color} stopOpacity="0.01" />
          </linearGradient>
        </defs>
        <YAxis values={yTicks} y={y} left={left} right={W - PAD.right} label={format} fontSize={12} />
        {timeTicks.map((t, i) => (
          <text
            key={t}
            x={x(t)}
            y={H - 6}
            textAnchor={i === 0 ? "start" : i === 4 ? "end" : "middle"}
            fontSize="12"
            fill="rgb(var(--ink-faint))"
          >
            {timeLabel(t, span)}
          </text>
        ))}
        <g clipPath={`url(#${clipId})`}>
          {area && <path d={area} fill={`url(#${clipId}-fill)`} />}
          {series.map((s, i) => (
            <path
              key={s.key}
              d={paths[i]}
              fill="none"
              stroke={s.color}
              strokeWidth={i === 0 ? 2 : 1.5}
              strokeLinejoin="round"
              strokeLinecap="round"
            />
          ))}
          {series.map((s) => {
            const last = s.points[s.points.length - 1];
            return last ? <circle key={`${s.key}-last`} cx={x(last.t)} cy={y(last.v)} r={3} fill={s.color} /> : null;
          })}
        </g>
        {anchor && (
          <g>
            <line
              x1={x(anchor.t)}
              x2={x(anchor.t)}
              y1={PAD.top}
              y2={PAD.top + plotH}
              stroke="rgb(var(--line-strong))"
              strokeDasharray="3 3"
            />
            {readings.map(
              ({ s, p }) =>
                p && (
                  <circle
                    key={s.key}
                    cx={x(p.t)}
                    cy={y(p.v)}
                    r={3.5}
                    fill={s.color}
                    stroke="rgb(var(--surface))"
                    strokeWidth={1.5}
                  />
                ),
            )}
          </g>
        )}
        {empty && (
          <text
            x={left + plotW / 2}
            y={PAD.top + plotH / 2}
            textAnchor="middle"
            fontSize="13"
            fill="rgb(var(--ink-faint))"
          >
            Collecting data… the first points appear within a minute.
          </text>
        )}
      </svg>
      {anchor && (
        <div
          className="pointer-events-none absolute top-2 rounded-xl border border-line bg-raised px-3 py-2 text-xs shadow-pop"
          style={{ left: `${Math.min(70, Math.max(8, ((x(anchor.t) - left) / W) * 100 + 4))}%` }}
        >
          <div className="mb-1 text-ink-muted">
            {new Date(anchor.t * 1000).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" })}
          </div>
          {readings.map(
            ({ s, p }) =>
              p && (
                <div key={s.key} className="flex items-center gap-2">
                  <span className="h-2 w-2 rounded-full" style={{ background: s.color }} />
                  <span className="text-ink-muted">{s.label}</span>
                  <span className="ml-auto font-medium tabular-nums text-ink">{format(p.v)}</span>
                </div>
              ),
          )}
        </div>
      )}
      <div className="mt-3 flex flex-wrap gap-x-5 gap-y-1.5 text-xs text-ink-muted">
        {series.map((s) => (
          <span key={s.key} className="inline-flex items-center gap-2">
            <span className="h-2 w-2 rounded-full" style={{ background: s.color }} />
            {s.label}
          </span>
        ))}
      </div>
    </div>
  );
}

function useWidth(ref: React.RefObject<Element>): number {
  const [w, setW] = useState(720);
  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    const ro = new ResizeObserver(([e]) => {
      if (e && e.contentRect.width > 0) setW(Math.round(e.contentRect.width));
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [ref]);
  return w;
}
