import type { ContextUsage } from "@molchuan/proto/node/v1/session";

import { cn } from "~/lib/utils";

import { Hint } from "~/components/ui/hint";

const RADIUS = 2.75; // the pie's stroke runs from the center out to 5.5
const CIRCUMFERENCE = 2 * Math.PI * RADIUS;

/** 13600 → "13.6k", 800000 → "800k". */
function tokens(n: number): string {
  if (n < 1000) return String(n);
  if (n < 1_000_000) return `${+(n / 1000).toFixed(1)}k`;
  return `${+(n / 1_000_000).toFixed(1)}M`;
}

/** How full the context window is, once the agent has said how big it is. */
export function ContextRing({ context, className }: { context: ContextUsage | undefined; className?: string }) {
  if (!context?.windowTokens) return null;
  const size = Number(context.windowTokens);
  const used = Number(context.usedTokens);
  const share = Math.min(1, used / size);
  const cost = context.costUsd > 0 ? ` · 本会话 $${context.costUsd.toFixed(2)}` : "";
  return (
    <Hint label={`上下文 ${tokens(used)} / ${tokens(size)}（${Math.round(share * 100)}%）${cost}`}>
      <span
        role="img"
        aria-label="上下文用量"
        className={cn(
          "inline-flex size-7 shrink-0 items-center justify-center text-muted-foreground",
          share >= 0.9 ? "text-destructive" : share >= 0.75 && "text-warning",
          className,
        )}
      >
        {/* A gauge filling like a pie, so a little use reads as an empty dial rather than a spinner. */}
        <svg viewBox="0 0 16 16" className="-rotate-90 size-4" fill="none" stroke="currentColor">
          <circle cx="8" cy="8" r="7" strokeWidth="1.25" opacity="0.45" />
          <circle cx="8" cy="8" r={RADIUS} strokeWidth={2 * RADIUS} strokeDasharray={CIRCUMFERENCE} strokeDashoffset={CIRCUMFERENCE * (1 - share)} />
        </svg>
      </span>
    </Hint>
  );
}
