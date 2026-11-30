// After t3code apps/web/src/components/chat/MessagesTimeline.tsx and TimelineOverlays.tsx
// (MIT, see web/LICENSE-t3code).

import { ArrowDownIcon } from "lucide-react";
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session, type Task } from "@molchuan/proto/node/v1/session";

import { STATUS } from "~/components/SessionBits";
import { Spinner } from "~/components/ui/spinner";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { deriveRows, type Row } from "~/lib/workLog";
import { useTasks } from "~/state/store";

import { AnsweredRow } from "./AnsweredRow";
import { ApprovalRow } from "./ApprovalRow";
import { AssistantRow } from "./AssistantRow";
import { runPlan, TimelineContext, useTimelineCtx, type TimelineCtx } from "./context";
import { HandoffBanner } from "./HandoffBanner";
import { NoticeRow } from "./NoticeRow";
import { PlanCard } from "./PlanCard";
import { SelectionMenu } from "./SelectionMenu";
import { SubagentCard } from "./SubagentCard";
import { TodosCard } from "./TodosCard";
import { LiveFold, StoppedRow, TurnFold } from "./TurnFold";
import { extractMinimapTurns, TurnMinimap } from "./TurnMinimap";
import { UserRow } from "./UserRow";
import { WorkGroup } from "./WorkGroup";
import { WorkingRow } from "./WorkingRow";

/** Within this distance of the end the timeline follows new output. */
const FOLLOW_PX = 48;
/** Beyond this distance from the end the "back to bottom" pill shows. */
const FAR_PX = 200;
/** Remembers each session's manual scroll offset across tab switches. */
const savedScrollTop = new Map<string, number>();

export function Timeline(props: {
  nodeId: string;
  session: Session;
  agent: Agent | undefined;
  items: Item[] | undefined;
  /** Turns before the items that were not loaded. */
  earlier: number;
  /** Loads the earlier turns. */
  onLoadEarlier: () => void;
  onAnswer: TimelineCtx["onAnswer"];
  onHandoff?: (cutoffTurn?: number) => void;
  onFork?: (cutoffTurn: number) => void;
  onRewind?: (toTurn: number) => void;
  onOpenFile?: (path: string, line?: number) => void;
  onRunCommand?: (command: string) => void;
  resolveMediaUrl?: TimelineCtx["resolveMediaUrl"];
  highlightedItemId?: string;
  scrollTarget?: { itemId: string; nonce: number };
  onAddAnnotation?: (itemId: string, quote: string, note: string) => void;
  bottomInset: number;
}) {
  const {
    nodeId,
    session,
    items,
    earlier,
    onLoadEarlier,
    onAnswer,
    onHandoff,
    onFork,
    onRewind,
    onOpenFile,
    onRunCommand,
    resolveMediaUrl,
    highlightedItemId,
    scrollTarget,
    onAddAnnotation,
    bottomInset,
  } = props;
  const scroller = useRef<HTMLDivElement>(null);
  const pinned = useRef(true);
  const [far, setFar] = useState(false);
  const [activeTurn, setActiveTurn] = useState(0);
  const [flashItemId, setFlashItemId] = useState<string>();
  const showReasoning = useSetting("showReasoning");
  const tasks = useTasks(nodeId, session.name);
  const { childrenByParent, tasksByToolItem } = useMemo(() => {
    const byParent = new Map<string, Item[]>();
    for (const it of items ?? []) {
      if (!it.parentToolId) continue;
      const list = byParent.get(it.parentToolId);
      if (list) list.push(it);
      else byParent.set(it.parentToolId, [it]);
    }
    const byTool = new Map<string, Task>();
    for (const t of tasks) {
      if (t.toolItem && !byTool.has(t.toolItem)) byTool.set(t.toolItem, t);
    }
    return { childrenByParent: byParent, tasksByToolItem: byTool };
  }, [items, tasks]);
  const rows = useMemo(
    () =>
      items &&
      deriveRows(
        showReasoning ? items : items.filter((it) => it.parentToolId || it.body.case !== "reasoning"),
        session,
        tasks,
      ),
    [items, session, showReasoning, tasks],
  );
  const minimapTurns = useMemo(() => (items ? extractMinimapTurns(items, earlier) : []), [items, earlier]);
  // Numbered as the node numbers turns for rewind and fork.
  const turnIndices = useMemo(() => {
    const map = new Map<string, number>();
    let n = earlier;
    for (const it of items ?? []) {
      if (it.parentToolId || (!it.turn && it.body.case === "notice")) continue;
      const tid = it.turn || it.id;
      if (!map.has(tid)) map.set(tid, ++n);
    }
    return map;
  }, [items, earlier]);
  const runnablePlan = session.plan && session.state !== SessionState.RUNNING ? items?.findLast(isPlan)?.id : undefined;
  const ctx = useMemo(
    () => ({
      nodeId,
      session,
      onAnswer,
      onHandoff,
      onFork,
      onRewind,
      onOpenFile,
      onRunCommand,
      resolveMediaUrl,
      byId: new Map(items?.map((it) => [it.id, it])),
      childrenByParent,
      tasksByToolItem,
      runnablePlan,
    }),
    [nodeId, session, onAnswer, onHandoff, onFork, onRewind, onOpenFile, onRunCommand, resolveMediaUrl, items, childrenByParent, tasksByToolItem, runnablePlan],
  );

  const jumpToItem = useCallback((itemId: string, turnIdx?: number): boolean => {
    const el = scroller.current?.querySelector<HTMLElement>(`[data-item-id="${CSS.escape(itemId)}"]`);
    if (el) {
      pinned.current = false;
      el.scrollIntoView({ behavior: "smooth", block: "center" });
      setFlashItemId(itemId);
      setTimeout(() => setFlashItemId((cur) => (cur === itemId ? undefined : cur)), 1500);
    }
    if (turnIdx !== undefined) setActiveTurn(turnIdx);
    return el !== null;
  }, []);

  useEffect(() => {
    if (!scrollTarget) return;
    if (jumpToItem(scrollTarget.itemId)) return;
    // Target may live inside a TurnFold that just expanded via forceOpenItemId.
    const raf = requestAnimationFrame(() => {
      jumpToItem(scrollTarget.itemId);
    });
    return () => cancelAnimationFrame(raf);
  }, [scrollTarget, jumpToItem]);

  const scrollKey = `${nodeId}/${session.name}`;
  const restored = useRef(false);
  // The height and earlier turns the layout last saw, to keep the view in
  // place when earlier turns load above it.
  const laidOut = useRef({ height: 0, earlier });
  const scrollRaf = useRef<number | null>(null);

  useEffect(
    () => () => {
      if (scrollRaf.current !== null) cancelAnimationFrame(scrollRaf.current);
    },
    [],
  );

  // Where the view sits against the end: following it, or far enough off for the pill.
  const measure = (el: HTMLElement) => {
    const gap = el.scrollHeight - el.scrollTop - el.clientHeight;
    pinned.current = gap < FOLLOW_PX;
    setFar(gap > FAR_PX);
    if (pinned.current) savedScrollTop.delete(scrollKey);
    else savedScrollTop.set(scrollKey, el.scrollTop);
    if (minimapTurns.length >= 2) {
      const top = el.getBoundingClientRect().top + 120;
      let current = 0;
      for (let i = 0; i < minimapTurns.length; i++) {
        const anchor = el.querySelector<HTMLElement>(`[data-item-id="${CSS.escape(minimapTurns[i]!.anchorItemId)}"]`);
        if (anchor && anchor.getBoundingClientRect().top <= top) current = i;
      }
      setActiveTurn(current);
    }
  };

  const handleScroll = (el: HTMLElement) => {
    if (scrollRaf.current !== null) return;
    scrollRaf.current = requestAnimationFrame(() => {
      scrollRaf.current = null;
      measure(el);
    });
  };

  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    if (!restored.current && rows) {
      restored.current = true;
      const saved = savedScrollTop.get(scrollKey);
      if (saved !== undefined) {
        pinned.current = false;
        el.scrollTop = saved;
        measure(el);
        return;
      }
    }
    if (pinned.current) el.scrollTop = el.scrollHeight;
    else if (earlier < laidOut.current.earlier) el.scrollTop += el.scrollHeight - laidOut.current.height;
    laidOut.current = { height: el.scrollHeight, earlier };
    measure(el);
  }, [rows, bottomInset, scrollKey, earlier]);

  if (!rows) {
    return (
      <div className="flex flex-1 items-center justify-center">
        <Spinner />
      </div>
    );
  }
  return (
    <TimelineContext value={ctx}>
      <div className="relative flex min-h-0 min-w-0 flex-1 flex-col">
        <div
          ref={scroller}
          className="chat-lane min-h-0 flex-1 overflow-y-auto overscroll-y-contain [mask-image:linear-gradient(to_bottom,transparent,black_1.5rem)] [overflow-anchor:none]"
          style={{ paddingBottom: bottomInset + 16 }}
          onScroll={(e) => handleScroll(e.currentTarget)}
        >
          <div className="chat-content flex min-w-0 flex-col pt-6">
            {session.handoff && <HandoffBanner nodeId={nodeId} handoff={session.handoff} />}
            {earlier > 0 && (
              <button
                type="button"
                onClick={onLoadEarlier}
                className="mx-auto mb-4 cursor-pointer rounded-full border border-border px-3 py-1 text-muted-foreground text-xs hover:bg-accent hover:text-foreground"
              >
                显示更早的 {earlier} 轮对话
              </button>
            )}
            <RowList
              rows={rows}
              turnIndices={turnIndices}
              highlightedItemId={highlightedItemId}
              flashItemId={flashItemId}
              forceOpenItemId={scrollTarget?.itemId}
            />
          </div>
        </div>
        <TurnMinimap turns={minimapTurns} activeIndex={activeTurn} onJump={jumpToItem} />
        <SelectionMenu containerRef={scroller} onAdd={onAddAnnotation} />
        {far && (
          <button
            type="button"
            aria-label="回到底部"
            title="回到底部"
            onClick={() => scroller.current?.scrollTo({ top: scroller.current.scrollHeight, behavior: "smooth" })}
            className={cn(
              "absolute left-1/2 z-10 inline-flex -translate-x-1/2 cursor-pointer items-center justify-center rounded-full border border-border bg-card/95 text-foreground/80 shadow-panel-sm backdrop-blur-md transition-all hover:bg-card hover:text-foreground",
              session.attention ? "h-7 gap-1.5 px-3 text-xs" : "size-8",
            )}
            style={{ bottom: bottomInset + 14 }}
          >
            {session.attention && (
              <>
                <span className={cn("size-1.5 rounded-full", STATUS.waiting.dot)} />
                <span>需要你的决定</span>
              </>
            )}
            <ArrowDownIcon className="size-3.5" />
          </button>
        )}
      </div>
    </TimelineContext>
  );
}

function RowList({
  rows,
  turnIndices,
  highlightedItemId,
  flashItemId,
  forceOpenItemId,
}: {
  rows: Row[];
  turnIndices: Map<string, number>;
  highlightedItemId?: string;
  flashItemId?: string;
  forceOpenItemId?: string;
}) {
  return rows.map((row, i) => {
    const id = itemIdOf(row);
    return (
      <div
        key={keyOf(row, i)}
        className={cn(spacing[row.kind], id && id === flashItemId && "animate-quote-flash")}
        data-item-id={id}
      >
        <RowView
          row={row}
          turnIndices={turnIndices}
          highlightedItemId={highlightedItemId}
          flashItemId={flashItemId}
          forceOpenItemId={forceOpenItemId}
        />
      </div>
    );
  });
}

function RowView({
  row,
  turnIndices,
  highlightedItemId,
  flashItemId,
  forceOpenItemId,
}: {
  row: Row;
  turnIndices: Map<string, number>;
  highlightedItemId?: string;
  flashItemId?: string;
  forceOpenItemId?: string;
}) {
  const ctx = useTimelineCtx();
  switch (row.kind) {
    case "user":
      return (
        row.item.body.case === "user" && (
          <UserRow
            nodeId={ctx.nodeId}
            text={row.item.body.value.text}
            attachments={row.item.body.value.attachments}
            watchCallbacks={row.item.body.value.watchCallbacks}
            time={row.item.createTime}
          />
        )
      );
    case "assistant":
      return (
        row.item.body.case === "text" && (
          <AssistantRow
            itemId={row.item.id}
            text={row.item.body.value.text}
            streaming={row.item.body.value.streaming}
            final={row.final}
            highlighted={row.item.id === highlightedItemId}
            time={row.item.createTime}
          />
        )
      );
    case "plan":
      return (
        row.item.body.case === "text" && (
          <PlanCard text={row.item.body.value.text} onRun={row.item.id === ctx.runnablePlan ? () => runPlan(ctx) : undefined} />
        )
      );
    case "subagent":
      return (
        row.item.body.case === "tool" && (
          <SubagentCard
            item={row.item}
            call={row.item.body.value}
            forceOpen={forceOpenItemId !== undefined && rowContainsItem(row, forceOpenItemId, ctx.childrenByParent)}
          />
        )
      );
    case "work":
      return <WorkGroup row={row} />;
    case "approval":
      return row.item.body.case === "prompt" && <ApprovalRow item={row.item} prompt={row.item.body.value} />;
    case "answered":
      return row.item.body.case === "prompt" && <AnsweredRow item={row.item} prompt={row.item.body.value} />;
    case "todos":
      return row.item.body.case === "todos" && <TodosCard todos={row.item.body.value.todos} />;
    case "notice":
      return row.item.body.case === "notice" && <NoticeRow notice={row.item.body.value} />;
    case "turn-fold":
      return (
        <TurnFold
          end={row.end}
          empty={row.rows.length === 0}
          turnIndex={turnIndices.get(row.turn)}
          forceOpen={forceOpenItemId !== undefined && rowContainsItem(row, forceOpenItemId, ctx.childrenByParent)}
        >
          <RowList
            rows={row.rows}
            turnIndices={turnIndices}
            highlightedItemId={highlightedItemId}
            flashItemId={flashItemId}
            forceOpenItemId={forceOpenItemId}
          />
        </TurnFold>
      );
    case "live-fold":
      return (
        <LiveFold row={row} forceOpen={forceOpenItemId !== undefined && rowContainsItem(row, forceOpenItemId, ctx.childrenByParent)}>
          <RowList
            rows={row.rows}
            turnIndices={turnIndices}
            highlightedItemId={highlightedItemId}
            flashItemId={flashItemId}
            forceOpenItemId={forceOpenItemId}
          />
        </LiveFold>
      );
    case "stopped":
      return <StoppedRow end={row.end} />;
    case "working":
      return <WorkingRow since={row.since} waiting={ctx.session.attention} />;
  }
}

// A message's hover chrome (time, copy) sits in the flow under it and counts as part of its gap.
const spacing: Record<Row["kind"], string> = {
  user: "pb-3",
  assistant: "pb-4",
  plan: "pb-4",
  subagent: "pb-3",
  work: "pb-2",
  approval: "pb-4",
  answered: "pb-4",
  todos: "pb-4",
  notice: "pb-4",
  "turn-fold": "pb-5",
  "live-fold": "pb-3",
  stopped: "pb-4",
  working: "pb-1.5",
};

function keyOf(row: Row, i: number): string {
  switch (row.kind) {
    case "work":
      return `work:${row.id}`;
    case "turn-fold":
      return `fold:${row.turn}`;
    case "live-fold":
      return `live:${row.turn}`;
    case "stopped":
    case "working":
      return `${row.kind}:${i}`;
    default:
      return row.item.id;
  }
}

/** The item a row stands for, so a view elsewhere can scroll it into sight; a work group goes by its first entry. */
function itemIdOf(row: Row): string | undefined {
  switch (row.kind) {
    case "work":
      return row.entries[0]!.id;
    case "turn-fold":
    case "live-fold":
    case "stopped":
    case "working":
      return undefined;
    default:
      return row.item.id;
  }
}

function isPlan(it: Item): boolean {
  return it.body.case === "text" && it.body.value.plan;
}

function rowContainsItem(row: Row, itemId: string, childrenByParent: Map<string, Item[]>): boolean {
  switch (row.kind) {
    case "work":
      return row.entries.some((e) => e.id === itemId);
    case "subagent":
      return row.item.id === itemId || (childrenByParent.get(row.item.id)?.some((c) => c.id === itemId) ?? false);
    case "turn-fold":
    case "live-fold":
      return row.rows.some((r) => rowContainsItem(r, itemId, childrenByParent));
    case "stopped":
    case "working":
      return false;
    default:
      return row.item.id === itemId;
  }
}

