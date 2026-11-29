// After t3code apps/web/src/components/chat/MessagesTimeline.tsx TurnFoldTimelineRow (MIT, see web/LICENSE-t3code).

import { useState, type ReactNode } from "react";

import type { TurnEnd } from "@molchuan/proto/node/v1/item";

import { formatDuration, seconds } from "~/lib/workLog";

import { Chevron } from "./WorkLog";

/** "已工作 1 分 23 秒 ›": a finished turn's work, folded. Its hairline separates turns. */
export function TurnFold({ end, empty, children }: { end: TurnEnd; empty: boolean; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  const tokens = Number(end.inputTokens + end.outputTokens);
  return (
    <div>
      <div className="group/timeline-row flex items-center gap-1 border-divider border-b pt-1 pb-2">
        <button
          type="button"
          aria-expanded={open}
          disabled={empty}
          onClick={() => setOpen(!open)}
          className="flex cursor-pointer select-none disabled:cursor-default disabled:hover:text-muted-foreground items-center gap-1 rounded-md px-1 text-muted-foreground text-sm tabular-nums leading-relaxed transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70"
        >
          已工作 {formatDuration(seconds(end.duration))}
          {!empty && <Chevron open={open} className="text-current" />}
        </button>
        {end.costUsd > 0 && (
          <span className="ms-auto text-muted-foreground text-xs tabular-nums opacity-0 transition-opacity group-hover/timeline-row:opacity-100">
            ${end.costUsd.toFixed(2)} · {compactCount(tokens)} tokens
          </span>
        )}
      </div>
      {open && <div className="flex flex-col pt-4">{children}</div>}
    </div>
  );
}

export function StoppedRow({ end }: { end: TurnEnd }) {
  return <p className="px-1 text-muted-foreground text-sm">你在 {formatDuration(seconds(end.duration))}后停止了</p>;
}

function compactCount(n: number): string {
  return n < 1000 ? String(n) : `${(n / 1000).toFixed(1).replace(/\.0$/, "")}k`;
}
