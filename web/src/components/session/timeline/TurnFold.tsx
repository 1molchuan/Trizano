// After t3code apps/web/src/components/chat/MessagesTimeline.tsx TurnFoldTimelineRow (MIT, see web/LICENSE-t3code).

import { ArrowRightLeftIcon, Undo2Icon } from "lucide-react";
import { Fragment, type ReactNode } from "react";

import { WatchOutcome, type Item, type TurnEnd, type WatchCallback } from "@trizano/proto/node/v1/item";
import { SessionState } from "@trizano/proto/node/v1/session";

import { cn } from "~/lib/utils";
import {
  changesOf,
  formatDuration,
  isTerminalWatchOutcome,
  seconds,
  sumStats,
  type SubagentsFinishedRow,
} from "~/lib/workLog";
import { panes, wsKey } from "~/state/panes";
import { timelineKey, useAppStore } from "~/state/store";

import { useTimelineCtx } from "./context";
import { DiffStat } from "./DiffView";
import { useDisclosureHold } from "./useDisclosureHold";
import { Chevron, useFold } from "./WorkLog";

/**
 * A fold's actions show while its row is hovered or focused. Touch screens have no hover: there they take
 * no room until a tap focuses the row, which therefore takes tabIndex -1. A disabled action dims only then,
 * so it never shows through on a row at rest.
 */
const rowAction =
  "inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-muted-foreground text-xs opacity-0 transition-opacity hover:bg-accent hover:text-foreground focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70 group-hover/timeline-row:opacity-100 group-focus-within/timeline-row:opacity-100 pointer-coarse:not-group-focus-within/timeline-row:hidden disabled:cursor-not-allowed group-hover/timeline-row:disabled:opacity-40 group-focus-within/timeline-row:disabled:opacity-40";

const hoverMeta =
  "opacity-0 transition-opacity group-hover/timeline-row:opacity-100 group-focus-within/timeline-row:opacity-100 pointer-coarse:not-group-focus-within/timeline-row:hidden";

/** "已工作 1 分 23 秒": a finished turn's work, folded. Hover reveals › and turn actions. */
export function TurnFold({
  turn,
  end,
  empty,
  turnIndex,
  forceOpen = false,
  children,
}: {
  turn: string;
  end: TurnEnd;
  empty: boolean;
  turnIndex?: number;
  forceOpen?: boolean;
  children: ReactNode;
}) {
  const [open, toggle] = useFold(forceOpen);
  const hold = useDisclosureHold(toggle);
  return (
    <div data-turn-fold={turn}>
      <div tabIndex={-1} className="group/timeline-row flex items-center gap-1 py-0.5 outline-none">
        <button
          type="button"
          aria-expanded={open}
          disabled={empty}
          onClick={hold}
          className="inline-flex shrink-0 cursor-pointer select-none items-center gap-1 whitespace-nowrap rounded-md text-muted-foreground text-sm tabular-nums leading-6 transition-colors hover:text-foreground disabled:cursor-default disabled:hover:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70"
        >
          已工作 {formatDuration(seconds(end.duration))}
          {!empty && <Chevron open={open} hoverOnly className="text-current" />}
        </button>
        <TurnActions end={end} turnIndex={turnIndex} />
      </div>
      {open && <div className="flex flex-col pt-2">{children}</div>}
    </div>
  );
}

/**
 * Auto-resumed watch-callback turn header: single left-aligned gray line
 * "已完成 N 个子代理" with clickable subagent names, plus concise lines for
 * NEEDS_INPUT / STALLED alerts. When historically folded, acts directly as the
 * fold toggle without stacking another "已工作" row.
 */
export function WatchTurnRow({
  row,
  turnIndex,
  forceOpen = false,
  children,
}: {
  row: SubagentsFinishedRow;
  turnIndex?: number;
  forceOpen?: boolean;
  children?: ReactNode;
}) {
  const { nodeId, onOpenSubagent } = useTimelineCtx();
  const [open, toggle] = useFold(forceOpen);
  const hold = useDisclosureHold(toggle);

  const terminal = row.callbacks.filter((cb) => isTerminalWatchOutcome(cb.outcome));
  const alerts = row.callbacks.filter((cb) => !isTerminalWatchOutcome(cb.outcome));
  const foldable = row.rows !== undefined && row.rows.length > 0;
  const hasHeader = row.finishedCount > 0;

  return (
    <div className="flex flex-col gap-0.5">
      {hasHeader && (
        <div tabIndex={-1} className="group/timeline-row flex min-h-6 flex-wrap items-center gap-x-1.5 gap-y-0.5 py-0.5 text-sm leading-6 outline-none">
          <button
            type="button"
            aria-expanded={foldable ? open : undefined}
            disabled={!foldable}
            onClick={hold}
            className="inline-flex cursor-pointer select-none items-center gap-1 rounded-md text-muted-foreground transition-colors hover:text-foreground disabled:cursor-default disabled:hover:text-muted-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70"
          >
            已完成 {row.finishedCount} 个子代理
            {foldable && <Chevron open={open} hoverOnly className="text-current" />}
          </button>
          {terminal.length > 0 && (
            <span className="inline-flex min-w-0 flex-wrap items-center gap-1 text-muted-foreground text-xs">
              <span aria-hidden>·</span>
              {terminal.map((cb, idx) => {
                const targetNode = cb.nodeId || nodeId;
                const suffix = terminalOutcomeSuffix(cb.outcome);
                return (
                  <Fragment key={`${targetNode}/${cb.session}/${idx}`}>
                    {idx > 0 && <span aria-hidden>、</span>}
                    <button
                      type="button"
                      onClick={() => onOpenSubagent?.({ kind: "session", nodeId: targetNode, session: cb.session })}
                      className="max-w-48 cursor-pointer truncate rounded-sm text-subtle underline-offset-2 transition-colors hover:text-foreground hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70"
                    >
                      {cb.title || cb.session}
                      {suffix}
                    </button>
                  </Fragment>
                );
              })}
            </span>
          )}
          {row.end && <TurnActions end={row.end} turnIndex={turnIndex} />}
        </div>
      )}
      {alerts.map((cb, idx) => (
        <WatchAlertLine
          key={`${cb.nodeId || nodeId}/${cb.session}/${idx}`}
          itemId={row.item.id}
          cb={cb}
          end={!hasHeader && idx === 0 ? row.end : undefined}
          turnIndex={!hasHeader && idx === 0 ? turnIndex : undefined}
          foldable={!hasHeader && idx === 0 ? foldable : false}
          open={open}
          onToggle={hold}
        />
      ))}
      {foldable && open && children && <div className="flex flex-col pt-2">{children}</div>}
    </div>
  );
}

function WatchAlertLine({
  itemId,
  cb,
  end,
  turnIndex,
  foldable,
  open,
  onToggle,
}: {
  itemId: string;
  cb: WatchCallback;
  end?: TurnEnd;
  turnIndex?: number;
  foldable: boolean;
  open: boolean;
  onToggle: (e: { currentTarget: Element }) => void;
}) {
  const { nodeId, session, latestNeedsInputByChild, onOpenSubagent } = useTimelineCtx();
  const targetNode = cb.nodeId || nodeId;
  const childKey = `${targetNode}/${cb.session}`;
  const isLatestForChild = latestNeedsInputByChild.get(childKey) === itemId;
  const liveSession = useAppStore((s) => s.nodes[targetNode]?.sessions[cb.session]);
  const parentRunning = session.state === SessionState.RUNNING;
  const view = watchAlertView(cb.outcome, isLatestForChild, liveSession, parentRunning);

  return (
    <div tabIndex={-1} className="group/timeline-row flex min-h-6 flex-wrap items-center gap-1.5 py-0.5 text-sm leading-6 outline-none">
      <button
        type="button"
        onClick={() => onOpenSubagent?.({ kind: "session", nodeId: targetNode, session: cb.session })}
        className="max-w-56 cursor-pointer truncate rounded-sm text-subtle underline-offset-2 transition-colors hover:text-foreground hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70"
      >
        {cb.title || cb.session}
      </button>
      <span className={cn("text-xs", view.tone)}>{view.label}</span>
      {cb.note && <span className="min-w-0 truncate text-muted-foreground text-xs">· {cb.note}</span>}
      {foldable && (
        <button
          type="button"
          aria-expanded={open}
          aria-label={open ? "收起本轮过程" : "展开本轮过程"}
          onClick={onToggle}
          className="inline-flex cursor-pointer items-center rounded-md p-0.5 text-muted-foreground hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70"
        >
          <Chevron open={open} hoverOnly className="text-current" />
        </button>
      )}
      {end && <TurnActions end={end} turnIndex={turnIndex} />}
    </div>
  );
}

function terminalOutcomeSuffix(outcome: WatchOutcome): string {
  switch (outcome) {
    case WatchOutcome.FAILED:
      return "（失败）";
    case WatchOutcome.INTERRUPTED:
      return "（已停止）";
    case WatchOutcome.TIMED_OUT:
      return "（超时）";
    default:
      return "";
  }
}

function watchAlertView(
  outcome: WatchOutcome,
  isLatestForChild: boolean,
  liveSession: { attention: boolean } | undefined,
  parentRunning: boolean,
): { label: string; tone: string } {
  if (outcome === WatchOutcome.NEEDS_INPUT) {
    if (!isLatestForChild) return { label: "已处理", tone: "text-muted-foreground" };
    if (!liveSession) return { label: "已请求确认", tone: "text-muted-foreground" };
    if (liveSession.attention) {
      return { label: parentRunning ? "主代理处理中" : "等待回答", tone: "text-warning-foreground" };
    }
    return { label: "已处理", tone: "text-muted-foreground" };
  }
  if (outcome === WatchOutcome.STALLED) {
    return { label: "长时间无进展", tone: "text-warning-foreground" };
  }
  return { label: "已更新", tone: "text-muted-foreground" };
}

function TurnActions({ end, turnIndex }: { end: TurnEnd; turnIndex?: number }) {
  const { nodeId, session, byId, onHandoff, onRewind } = useTimelineCtx();
  const running = session.state === SessionState.RUNNING;
  const tokens = Number(end.inputTokens + end.outputTokens);
  const stat = turnStat(byId, end);
  const showChanges = () => {
    panes.setDiffScope(wsKey(nodeId, session.workspace), "session");
    panes.open(timelineKey(nodeId, session.name), "diff");
  };
  return (
    <span className="ms-auto flex min-w-0 items-center gap-2">
      <span className="flex min-w-0 items-center gap-2 overflow-hidden">
        {end.costUsd > 0 && (
          <span className={cn("text-muted-foreground text-xs tabular-nums", hoverMeta)}>
            ${end.costUsd < 0.01 ? end.costUsd.toFixed(4) : end.costUsd.toFixed(2)} · {compactCount(tokens)} tokens
          </span>
        )}
        {onRewind && turnIndex !== undefined && (
          <button
            type="button"
            disabled={running}
            title={running ? "回合运行中不可回滚" : `回滚到第 ${turnIndex} 轮（丢弃后续轮次）`}
            aria-label={`回滚到第 ${turnIndex} 轮`}
            onClick={() => onRewind(turnIndex)}
            className={rowAction}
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
            className={rowAction}
          >
            <ArrowRightLeftIcon className="size-3" />
            <span>交接</span>
          </button>
        )}
      </span>
      {stat && (
        <button
          type="button"
          title="在Git 窗格中查看本会话的改动"
          onClick={showChanges}
          className={cn(
            "shrink-0 cursor-pointer rounded-md px-1 hover:bg-accent focus-visible:opacity-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70",
            hoverMeta,
          )}
        >
          <DiffStat adds={stat.adds} dels={stat.dels} />
        </button>
      )}
    </span>
  );
}

export function StoppedRow({ end }: { end: TurnEnd }) {
  return <p className="text-muted-foreground text-sm">你在 {formatDuration(seconds(end.duration))}后停止了</p>;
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
