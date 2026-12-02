// Lightweight hand-written SVG telemetry charts styled after Moshi.

import { useId } from "react";

import { cn } from "~/lib/utils";

/** Returns threshold-aware fill class: Moshi green normal, warning >=75%, destructive >=90%. */
export function usageToneClass(pct: number): string {
  if (pct >= 90) return "bg-destructive";
  if (pct >= 75) return "bg-warning";
  return "bg-chart-usage";
}

export function UsageBar({
  pct,
  className,
  barClassName,
}: {
  pct: number;
  className?: string;
  barClassName?: string;
}) {
  const clamped = Math.min(100, Math.max(0, pct));
  return (
    <div className={cn("h-1.5 overflow-hidden rounded-full bg-accent", className)}>
      <div
        style={{ width: `${clamped > 0 ? Math.max(2, clamped) : 0}%` }}
        className={cn("h-full rounded-full transition-[width] duration-300", barClassName ?? usageToneClass(clamped))}
      />
    </div>
  );
}

interface SparkProps {
  values: number[];
  max?: number;
  color: string;
  height?: number;
  fill?: boolean;
  className?: string;
  ariaLabel?: string;
}

const VIEW_W = 300;

/** Hand-written SVG line / area chart with fixed right-aligned 150-point window. */
export function SparkChart({ values, max = 100, color, height = 64, fill = false, className, ariaLabel }: SparkProps) {
  const gradId = useId();
  const top = Math.max(max, 1e-6);
  const padY = 4;
  const plotH = height - padY * 2;

  const pts = (() => {
    if (values.length === 0) return "";
    if (values.length === 1) {
      const y = padY + plotH * (1 - Math.min(1, Math.max(0, values[0]! / top)));
      return `0,${y.toFixed(1)} ${VIEW_W},${y.toFixed(1)}`;
    }
    const step = VIEW_W / (values.length - 1);
    return values
      .map((v, i) => {
        const x = i * step;
        const norm = Math.min(1, Math.max(0, v / top));
        const y = padY + plotH * (1 - norm);
        return `${x.toFixed(1)},${y.toFixed(1)}`;
      })
      .join(" ");
  })();

  const areaPath = pts ? `M0,${height} L${pts.split(" ").join(" L")} L${VIEW_W},${height} Z` : "";

  return (
    <svg
      role="img"
      aria-label={ariaLabel}
      viewBox={`0 0 ${VIEW_W} ${height}`}
      preserveAspectRatio="none"
      className={cn("block w-full overflow-visible", className)}
      style={{ height }}
    >
      <defs>
        <linearGradient id={gradId} x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor={color} stopOpacity={fill ? 0.34 : 0.16} />
          <stop offset="100%" stopColor={color} stopOpacity={0.02} />
        </linearGradient>
      </defs>
      {/* Subtle baseline */}
      <line x1="0" y1={height - 1} x2={VIEW_W} y2={height - 1} stroke="var(--border)" strokeWidth="1" />
      {areaPath && <path d={areaPath} fill={`url(#${gradId})`} />}
      {pts && (
        <polyline
          points={pts}
          fill="none"
          stroke={color}
          strokeWidth="1.75"
          strokeLinejoin="round"
          strokeLinecap="round"
          vectorEffect="non-scaling-stroke"
        />
      )}
    </svg>
  );
}
