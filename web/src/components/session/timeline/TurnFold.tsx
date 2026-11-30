// After t3code apps/web/src/components/chat/MessagesTimeline.tsx TurnFoldTimelineRow (MIT, see web/LICENSE-t3code).

import { ArrowRightLeftIcon, GitForkIcon, Undo2Icon } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";

import type { Item, TurnEnd } from "@molchuan/proto/node/v1/item";
import { SessionState } from "@molchuan/proto/node/v1/session";

import { changesOf, formatDuration, seconds, sumStats, type LiveFoldRow } from "~/lib/workLog";
import { panes, wsKey } from "~/state/panes";
import { timelineKey } from "~/state/store";

import { useTimelineCtx } from "./context";
import { DiffStat } from "./DiffView";
import { Chevron } from "./WorkLog";

/** "已工作 1 分 23 秒 ›": a finished turn's work, folded. Its hairline separates turns. */
export function TurnFold({
  end,
  empty,
  turnIndex,
  forceOpen = false,
  children,
}: {
  end: TurnEnd;
  empty: boolean;
  turnIndex?: number;
  forceOpen?: boolean;
  children: ReactNode;
}) {
  const [open, toggle] = useFold(forceOpen);
  const tokens = Number(end.inputTokens + end.outputTokens);
  const { nodeId, session, byId, onHandoff, onFork, onRewind } = useTimelineCtx();
  const running = session.state === SessionState.RUNNING;
  const stat = turnStat(byId, end);
  const showChanges = () => {
    panes.setDiffScope(wsKey(nodeId, session.workspace), "session");
    panes.open(timelineKey(nodeId, session.name), "diff");
  };
  return (
    <div>
      <div className="group/timeline-row flex items-center gap-1 border-divider border-b pt-1 pb-2">
        <button
          type="button"
          aria-expanded={open}
          disabled={empty}
          onClick={toggle}
          className="flex cursor-pointer select-none disabled:cursor-default disabled:hover:text-muted-foreground items-center gap-1 rounded-md px-1 text-muted-foreground text-sm tabular-nums leading-relaxed transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70"
        >
          已工作 {formatDuration(seconds(end.duration))}
          {!empty && <Chevron open={open} className="text-current" />}
        </button>
        <span className="ms-auto flex items-center gap-2.5">
          {end.costUsd > 0 && (
            <span className="text-muted-foreground text-xs tabular-nums opacity-0 transition-opacity group-hover/timeline-row:opacity-100">
              ${end.costUsd < 0.01 ? end.costUsd.toFixed(4) : end.costUsd.toFixed(2)} · {compactCount(tokens)} tokens
            </span>
          )}
          {onFork && turnIndex !== undefined && (
            <button
              type="button"
              title={`从第 ${turnIndex} 轮分叉出新会话`}
              aria-label={`从第 ${turnIndex} 轮分叉出新会话`}
              onClick={() => onFork(turnIndex)}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-muted-foreground text-xs opacity-0 transition-opacity hover:bg-accent hover:text-foreground focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70 group-hover/timeline-row:opacity-100"
            >
              <GitForkIcon className="size-3" />
              <span>分叉</span>
            </button>
          )}
          {onRewind && turnIndex !== undefined && (
            <button
              type="button"
              disabled={running}
              title={running ? "回合运行中不可回滚" : `回滚到第 ${turnIndex} 轮（丢弃后续轮次）`}
              aria-label={`回滚到第 ${turnIndex} 轮`}
              onClick={() => onRewind(turnIndex)}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-muted-foreground text-xs opacity-0 transition-opacity hover:bg-accent hover:text-foreground focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70 disabled:cursor-not-allowed disabled:opacity-40 group-hover/timeline-row:opacity-100"
            >
              <Undo2Icon className="size-3" />
              <span>回滚</span>
            </button>
          )}
          {onHandoff && turnIndex !== undefined && (
            <button
              type="button"
              title={`从第 ${turnIndex} 轮交接上下文`}
              aria-label={`从第 ${turnIndex} 轮交接上下文`}
              onClick={() => onHandoff(turnIndex)}
              className="inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-muted-foreground text-xs opacity-0 transition-opacity hover:bg-accent hover:text-foreground focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70 group-hover/timeline-row:opacity-100"
            >
              <ArrowRightLeftIcon className="size-3" />
              <span>交接</span>
            </button>
          )}
          {stat && (
            <button
              type="button"
              title="在差异窗格中查看本会话的改动"
              onClick={showChanges}
              className="cursor-pointer rounded-md px-1 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70"
            >
              <DiffStat adds={stat.adds} dels={stat.dels} />
            </button>
          )}
        </span>
      </div>
      {open && <div className="flex flex-col pt-4">{children}</div>}
    </div>
  );
}

/**
 * A running turn's steps so far and the texts between them, folded behind
 * their sum. Open, each group shows its own summary, which opens to its steps.
 */
export function LiveFold({ row, forceOpen = false, children }: { row: LiveFoldRow; forceOpen?: boolean; children: ReactNode }) {
  const [open, toggle] = useFold(forceOpen);
  return (
    <div>
      <div className="flex min-w-0 items-center gap-1">
        <button
          type="button"
          aria-expanded={open}
          onClick={toggle}
          className="flex min-w-0 cursor-pointer select-none items-center gap-1 rounded-md px-1 text-muted-foreground text-sm leading-relaxed transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70"
        >
          <span className="truncate">
            {row.summary}
            {row.failed > 0 && <span className="text-destructive-foreground">（{row.failed} 个失败）</span>}
          </span>
          <Chevron open={open} className="text-current" />
        </button>
        {row.adds + row.dels > 0 && <DiffStat adds={row.adds} dels={row.dels} className="ms-auto shrink-0 px-1" />}
      </div>
      {open && <div className="flex flex-col pt-3">{children}</div>}
    </div>
  );
}

/** A fold's open state, opened from outside when it holds what the reader jumps to. */
function useFold(forceOpen: boolean): [open: boolean, toggle: () => void] {
  const [open, setOpen] = useState(forceOpen);
  useEffect(() => {
    if (forceOpen) setOpen(true);
  }, [forceOpen]);
  return [open, () => setOpen(!open)];
}

export function StoppedRow({ end }: { end: TurnEnd }) {
  return <p className="px-1 text-muted-foreground text-sm">你在 {formatDuration(seconds(end.duration))}后停止了</p>;
}

/** Each completed turn's file changes summed, worked out once per timeline over all its items. */
const turnStats = new WeakMap<Map<string, Item>, Map<TurnEnd, { adds: number; dels: number }>>();

function turnStat(byId: Map<string, Item>, end: TurnEnd): { adds: number; dels: number } | undefined {
  let stats = turnStats.get(byId);
  if (!stats) {
    stats = new Map();
    let turn: string | undefined;
    let sum = { adds: 0, dels: 0 };
    for (const it of byId.values()) {
      if (it.turn !== turn) [turn, sum] = [it.turn, { adds: 0, dels: 0 }];
      if (it.body.case === "tool") {
        const { adds, dels } = sumStats(changesOf(it.body.value));
        sum = { adds: sum.adds + adds, dels: sum.dels + dels };
      } else if (it.body.case === "turnEnd" && sum.adds + sum.dels > 0) {
        stats.set(it.body.value, sum);
      }
    }
    turnStats.set(byId, stats);
  }
  return stats.get(end);
}

function compactCount(n: number): string {
  return n < 1000 ? String(n) : `${(n / 1000).toFixed(1).replace(/\.0$/, "")}k`;
}
