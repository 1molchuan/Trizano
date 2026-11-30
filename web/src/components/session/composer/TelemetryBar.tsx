import type { ContextUsage } from "@molchuan/proto/node/v1/session";

export interface TelemetryParts {
  contextPct?: string;
  cacheHitPct?: string;
  tps?: string;
  cost?: string;
}

/** Derives concise telemetry parts from a session's ContextUsage. */
export function formatTelemetry(ctx: ContextUsage | undefined): TelemetryParts {
  if (!ctx) return {};
  const parts: TelemetryParts = {};
  if (ctx.windowTokens > 0n && ctx.usedTokens > 0n) {
    const pct = Math.min(100, Math.round((Number(ctx.usedTokens) / Number(ctx.windowTokens)) * 100));
    parts.contextPct = `上下文 ${pct}%`;
  }
  if (ctx.totalInputTokens > 0n && ctx.cacheReadTokens > 0n) {
    const cached = ctx.cacheReadTokens + ctx.cacheWriteTokens;
    const totalInput = cached > ctx.totalInputTokens ? ctx.totalInputTokens + cached : ctx.totalInputTokens;
    const hit = Math.min(100, Math.round((Number(ctx.cacheReadTokens) / Number(totalInput)) * 100));
    parts.cacheHitPct = `CH ${hit}%`;
  }
  if (ctx.lastTokensPerSec > 0) {
    parts.tps = `${ctx.lastTokensPerSec >= 100 ? Math.round(ctx.lastTokensPerSec) : ctx.lastTokensPerSec.toFixed(1)} tok/s`;
  }
  if (ctx.costUsd > 0) {
    parts.cost = ctx.costUsd < 0.01 ? `$${ctx.costUsd.toFixed(4)}` : `$${ctx.costUsd.toFixed(2)}`;
  }
  return parts;
}

/** Quiet single-line telemetry bar shown under the composer. */
export function TelemetryBar({ context }: { context: ContextUsage | undefined }) {
  const parts = formatTelemetry(context);
  const entries = [parts.contextPct, parts.cacheHitPct, parts.tps, parts.cost].filter(Boolean) as string[];
  if (entries.length === 0) return null;

  return (
    <div
      aria-label="会话遥测状态"
      className="mt-1.5 flex flex-wrap items-center justify-center gap-x-2 gap-y-0.5 px-2 text-[11px] text-muted-foreground/80 tabular-nums"
    >
      {entries.map((entry, idx) => (
        <span key={entry} className="inline-flex items-center gap-2">
          {idx > 0 && <span aria-hidden className="text-muted-foreground/40">·</span>}
          <span>{entry}</span>
        </span>
      ))}
    </div>
  );
}
