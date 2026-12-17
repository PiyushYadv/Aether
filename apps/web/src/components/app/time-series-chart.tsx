"use client";

import { useEffect, useRef, useState } from "react";

import type { MetricPoint } from "@/lib/types";

// A small SVG time-series chart: one series, one y-axis, an optional dashed reference line
// (a request or limit), and a crosshair with a tooltip. Plain SVG, no chart library: the
// whole thing is the scales below plus a few <path>s.

const M = { top: 10, right: 12, bottom: 22, left: 44 }; // room for the axis labels
const HEIGHT = 150;

export interface TimeSeriesChartProps {
  /** Accessible name, e.g. "CPU, busiest pod". */
  label: string;
  points: MetricPoint[];
  start: number; // Unix seconds
  end: number;
  step: number; // seconds between points
  kind: "line" | "bars";
  format: (v: number) => string;
  reference?: { label: string; value: number } | null;
  /** Smallest top of the y-axis, so an all-zero series still has a sensible scale. */
  minMax?: number;
}

export function TimeSeriesChart({ label, points, start, end, step, kind, format, reference, minMax = 1 }: TimeSeriesChartProps) {
  const [ref, width] = useWidth();
  const [hover, setHover] = useState<MetricPoint | null>(null);

  const w = Math.max(width - M.left - M.right, 10);
  const h = HEIGHT - M.top - M.bottom;
  const top = niceCeil(Math.max(minMax, reference?.value ?? 0, ...points.map((p) => p.v)) * 1.08);
  const x = (t: number) => M.left + ((t - start) / Math.max(end - start, 1)) * w;
  const y = (v: number) => M.top + h - (v / top) * h;
  const ticks = [0, top / 2, top];

  const onMove = (e: React.PointerEvent<SVGRectElement>) => {
    if (!points.length) return;
    const box = e.currentTarget.getBoundingClientRect();
    const t = start + ((e.clientX - box.left) / box.width) * (end - start);
    let best = points[0];
    for (const p of points) if (Math.abs(p.t - t) < Math.abs(best.t - t)) best = p;
    setHover(best);
  };

  const slot = (w * step) / Math.max(end - start, 1);
  const barWidth = Math.min(24, Math.max(1, slot - 2)); // 2px gap between bars, never wider than 24px

  return (
    <div ref={ref} className="relative">
      <svg width={width} height={HEIGHT} role="img" aria-label={label} className="block overflow-visible">
        {ticks.map((v) => (
          <g key={v}>
            <line x1={M.left} x2={M.left + w} y1={y(v)} y2={y(v)} className="stroke-border" strokeWidth={1} />
            <text x={M.left - 6} y={y(v)} dy="0.32em" textAnchor="end" className="fill-muted-foreground text-[10px] tabular-nums">
              {format(v)}
            </text>
          </g>
        ))}
        {[start, (start + end) / 2, end].map((t, i) => (
          <text
            key={t}
            x={x(t)}
            y={HEIGHT - 6}
            textAnchor={i === 0 ? "start" : i === 2 ? "end" : "middle"}
            className="fill-muted-foreground text-[10px] tabular-nums"
          >
            {clock(t)}
          </text>
        ))}

        {kind === "bars"
          ? points
              .filter((p) => p.v > 0)
              .map((p) => (
                <path
                  key={p.t}
                  d={barPath(x(p.t) - barWidth / 2, y(p.v), barWidth, y(0) - y(p.v))}
                  className="fill-[var(--series-1)]"
                  opacity={hover && hover.t !== p.t ? 0.55 : 1}
                />
              ))
          : segments(points, step).map((seg) => (
              <path
                key={seg[0].t}
                d={seg.map((p, i) => `${i ? "L" : "M"}${x(p.t).toFixed(1)},${y(p.v).toFixed(1)}`).join("")}
                fill="none"
                className="stroke-[var(--series-1)]"
                strokeWidth={2}
                strokeLinejoin="round"
                strokeLinecap="round"
              />
            ))}

        {reference && (
          <g>
            <line
              x1={M.left}
              x2={M.left + w}
              y1={y(reference.value)}
              y2={y(reference.value)}
              className="stroke-muted-foreground"
              strokeWidth={1.5}
              strokeDasharray="6 4"
            />
            <text
              x={M.left + w}
              y={y(reference.value) - 4}
              textAnchor="end"
              className="fill-muted-foreground stroke-card text-[10px]"
              strokeWidth={3}
              paintOrder="stroke"
            >
              {reference.label} {format(reference.value)}
            </text>
          </g>
        )}

        {hover && (
          <g pointerEvents="none">
            <line x1={x(hover.t)} x2={x(hover.t)} y1={M.top} y2={M.top + h} className="stroke-muted-foreground" strokeWidth={1} />
            {kind === "line" && (
              <circle cx={x(hover.t)} cy={y(hover.v)} r={4} className="fill-[var(--series-1)] stroke-card" strokeWidth={2} />
            )}
          </g>
        )}
        {/* The hit target is the whole plot, so the reader aims at a time, not at a 2px line. */}
        <rect
          x={M.left}
          y={M.top}
          width={w}
          height={h}
          fill="transparent"
          onPointerMove={onMove}
          onPointerLeave={() => setHover(null)}
          data-testid="chart-hit"
        />
      </svg>
      {hover && (
        <div
          role="tooltip"
          className="pointer-events-none absolute top-0 z-10 rounded-md border bg-popover px-2 py-1 text-xs whitespace-nowrap shadow-md"
          style={{ left: Math.min(Math.max(x(hover.t) - 50, 0), Math.max(width - 110, 0)) }}
        >
          <div className="text-muted-foreground tabular-nums">{clock(hover.t, true)}</div>
          <div className="font-medium tabular-nums">{format(hover.v)}</div>
        </div>
      )}
    </div>
  );
}

/** Splits a series where steps are missing, so a gap in the data is a gap in the line. */
export function segments(points: MetricPoint[], step: number): MetricPoint[][] {
  const out: MetricPoint[][] = [];
  for (const p of points) {
    const last = out.at(-1)?.at(-1);
    if (last && p.t - last.t <= step * 1.5) out.at(-1)!.push(p);
    else out.push([p]);
  }
  return out;
}

/** The next "round" number at or above v: 1, 2, 2.5, 5 × 10^k. */
export function niceCeil(v: number): number {
  if (v <= 0) return 1;
  const p = 10 ** Math.floor(Math.log10(v));
  for (const m of [1, 2, 2.5, 5, 10]) if (m * p >= v) return m * p;
  return 10 * p;
}

/** A bar with a 4px rounded top and a square base. */
function barPath(x: number, y: number, w: number, h: number) {
  const r = Math.min(4, w / 2, h);
  return `M${x},${y + h}V${y + r}Q${x},${y} ${x + r},${y}H${x + w - r}Q${x + w},${y} ${x + w},${y + r}V${y + h}Z`;
}

export function clock(t: number, seconds = false) {
  return new Date(t * 1000).toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: seconds ? "2-digit" : undefined });
}

function useWidth(): [React.RefObject<HTMLDivElement | null>, number] {
  const ref = useRef<HTMLDivElement>(null);
  const [width, setWidth] = useState(320); // jsdom and the first paint have no layout
  useEffect(() => {
    const el = ref.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(([e]) => e.contentRect.width > 0 && setWidth(e.contentRect.width));
    ro.observe(el);
    return () => ro.disconnect();
  }, []);
  return [ref, width];
}
