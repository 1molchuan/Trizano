// After t3code apps/web/src/components/chat/MessagesTimeline.tsx and TimelineOverlays.tsx
// (MIT, see web/LICENSE-t3code).

import { ArrowDownIcon } from "lucide-react";
import { Fragment, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import { WatchOutcome, type Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session, type Task } from "@molchuan/proto/node/v1/session";

import { STATUS } from "~/components/SessionBits";
import { Spinner } from "~/components/ui/spinner";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { deriveRows, type Row } from "~/lib/workLog";
import { useDelegatedChildren, useTasks } from "~/state/store";

import { AnsweredRow } from "./AnsweredRow";
import { ApprovalRow } from "./ApprovalRow";
import { AssistantRow } from "./AssistantRow";
import { runPlan, TimelineContext, useTimelineCtx, type TimelineCtx } from "./context";
import { DiscussionEntryRow } from "./DiscussionEntryRow";
import { DiscussionProgressRow } from "./DiscussionProgressRow";
import { HandoffBanner } from "./HandoffBanner";
import { NoticeRow } from "./NoticeRow";
import { PlanCard } from "./PlanCard";
import { SelectionMenu } from "./SelectionMenu";
import { SubagentCard } from "./SubagentCard";
import { TodosCard } from "./TodosCard";
import { StoppedRow, TurnFold, WatchTurnRow } from "./TurnFold";
import { anchorCache, anchorRow, restoreBy, type ScrollAnchor } from "./scrollAnchor";
import { extractMinimapTurns, TurnMinimap, useMinimapRoom } from "./TurnMinimap";
import { DisclosureContext, type DisclosureHost } from "./useDisclosureHold";
import { UserRow } from "./UserRow";
import { WorkGroup } from "./WorkGroup";
import { JumpContext } from "./WorkLog";
import { WorkingRow } from "./WorkingRow";

/** Within this distance of the end the timeline follows new output. */
const FOLLOW_PX = 48;
/** Beyond this distance from the end the "back to bottom" pill shows. */
const FAR_PX = 200;
/** Where the reader left each conversation scrolled up, for when it shows again; one at the end keeps none. */
const anchors = anchorCache();

/** The row at the top of the scroller's view, and how far below that top it starts. */
function anchorOf(scroller: HTMLElement): ScrollAnchor | undefined {
  const rows = scroller.querySelectorAll<HTMLElement>("[data-item-id]");
  const viewTop = scroller.getBoundingClientRect().top;
  const box = (i: number) => {
    const r = rows[i]!.getBoundingClientRect();
    return { top: r.top - viewTop, bottom: r.bottom - viewTop };
  };
  const i = anchorRow(rows.length, box);
  return i === undefined ? undefined : { itemId: rows[i]!.dataset.itemId!, offset: box(i).top };
}

/** Scrolls the anchor's row back to its offset; false when the row is not there (any more, or not yet loaded). */
function restoreAnchor(scroller: HTMLElement, anchor: ScrollAnchor): boolean {
  const row = scroller.querySelector(`[data-item-id="${CSS.escape(anchor.itemId)}"]`);
  if (!row) return false;
  scroller.scrollTop += restoreBy(anchor, row.getBoundingClientRect().top - scroller.getBoundingClientRect().top);
  return true;
}

/**
 * Whether the view follows the end once it moved from `lastTop` to `top`, `gap` short of the end:
 * moving up lets go at once, coming within reach of the end takes hold again, anything else keeps what
 * it was. Content shrinking under a view at the end pulls it up without letting go.
 */
export function followsEnd(was: boolean, top: number, lastTop: number, gap: number): boolean {
  if (top < lastTop - 1 && gap > 1) return false;
  return gap < FOLLOW_PX || was;
}

export function Timeline(props: {
  nodeId: string;
  session: Session;
  agent: Agent | undefined;
  items: Item[] | undefined;
  /** Turns before the items that were not loaded. */
  earlier: number;
  /** Loads the earlier turns, settling once they are in or failed to come. */
  onLoadEarlier: () => Promise<unknown>;
  onAnswer: TimelineCtx["onAnswer"];
  onHandoff?: (cutoffTurn?: number) => void;
  onFork?: (cutoffTurn: number) => void;
  onRewind?: (toTurn: number) => void;
  onOpenFile?: (path: string, line?: number) => void;
  onRunCommand?: (command: string) => void;
  resolveMediaUrl?: TimelineCtx["resolveMediaUrl"];
  onOpenSubagent?: TimelineCtx["onOpenSubagent"];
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
    onOpenSubagent,
    highlightedItemId,
    scrollTarget,
    onAddAnnotation,
    bottomInset,
  } = props;
  const scroller = useRef<HTMLDivElement | null>(null);
  const [scrollerEl, setScrollerEl] = useState<HTMLDivElement | null>(null);
  const [contentEl, setContentEl] = useState<HTMLDivElement | null>(null);
  const scrollerRef = useCallback((el: HTMLDivElement | null) => {
    scroller.current = el;
    setScrollerEl(el);
  }, []);
  const pinned = useRef(true);
  // The offset the timeline last saw or set, to tell the reader moving up from output arriving.
  const lastTop = useRef(0);
  const [far, setFar] = useState(false);
  const [activeTurn, setActiveTurn] = useState(0);
  const [loadingEarlier, setLoadingEarlier] = useState(false);
  const minimapRoom = useMinimapRoom(scrollerEl, contentEl);
  const [flashItemId, setFlashItemId] = useState<string>();
  const showReasoning = useSetting("showReasoning");
  const tasks = useTasks(nodeId, session.name);
  const delegatedChildren = useDelegatedChildren(nodeId, session.name);
  const runningDelegated = useMemo(() => {
    const set = new Set<string>();
    for (const child of delegatedChildren) {
      if (child.session.state === SessionState.RUNNING) set.add(`${child.nodeId}/${child.session.name}`);
    }
    return set;
  }, [delegatedChildren]);

  const scrollKey = `${nodeId}/${session.name}`;

  // Track the turn that transitions from live -> finished while this session stays mounted
  // so it remains unfolded until the user switches sessions or starts the next turn.
  let lastTurn: string | undefined;
  let lastTurnHasEnd = false;
  for (let i = (items?.length ?? 0) - 1; i >= 0; i--) {
    const it = items![i]!;
    if (it.parentToolId || (!it.turn && it.body.case === "notice")) continue;
    if (lastTurn === undefined) lastTurn = it.turn;
    if (it.turn !== lastTurn) break;
    if (it.body.case === "turnEnd") lastTurnHasEnd = true;
  }
  const currentLiveTurn = session.state === SessionState.RUNNING && lastTurn && !lastTurnHasEnd ? lastTurn : undefined;
  const [turnWatch, setTurnWatch] = useState<{ key: string; liveTurn?: string; unfoldedTurn?: string }>(() => ({
    key: scrollKey,
    liveTurn: currentLiveTurn,
  }));
  let nextTurnWatch = turnWatch;
  if (turnWatch.key !== scrollKey) {
    nextTurnWatch = { key: scrollKey, liveTurn: currentLiveTurn, unfoldedTurn: undefined };
  } else if (currentLiveTurn !== undefined) {
    if (turnWatch.liveTurn !== currentLiveTurn || (turnWatch.unfoldedTurn && turnWatch.unfoldedTurn !== currentLiveTurn)) {
      nextTurnWatch = { key: scrollKey, liveTurn: currentLiveTurn, unfoldedTurn: undefined };
    }
  } else if (turnWatch.liveTurn !== undefined) {
    nextTurnWatch = { key: scrollKey, liveTurn: undefined, unfoldedTurn: turnWatch.liveTurn };
  } else if (turnWatch.unfoldedTurn !== undefined && lastTurn !== undefined && lastTurn !== turnWatch.unfoldedTurn) {
    nextTurnWatch = { key: scrollKey, liveTurn: undefined, unfoldedTurn: undefined };
  }
  if (nextTurnWatch !== turnWatch) {
    setTurnWatch(nextTurnWatch);
  }
  const keepUnfoldedTurn = nextTurnWatch.unfoldedTurn;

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
      deriveRows(items, session, tasks, {
        nodeId,
        runningDelegated,
        keepUnfoldedTurn,
        showReasoning,
      }),
    [items, session, tasks, nodeId, runningDelegated, keepUnfoldedTurn, showReasoning],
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
  const latestNeedsInputByChild = useMemo(() => {
    const map = new Map<string, string>();
    for (const it of items ?? []) {
      if (it.body.case !== "user" || it.body.value.watchCallbacks.length === 0) continue;
      for (const cb of it.body.value.watchCallbacks) {
        const childKey = `${cb.nodeId || nodeId}/${cb.session}`;
        if (cb.outcome === WatchOutcome.NEEDS_INPUT) {
          map.set(childKey, it.id);
        } else if (
          cb.outcome === WatchOutcome.COMPLETED ||
          cb.outcome === WatchOutcome.FAILED ||
          cb.outcome === WatchOutcome.INTERRUPTED
        ) {
          map.delete(childKey);
        }
      }
    }
    return map;
  }, [items, nodeId]);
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
      onOpenSubagent,
      byId: new Map(items?.map((it) => [it.id, it])),
      childrenByParent,
      tasksByToolItem,
      runnablePlan,
      latestNeedsInputByChild,
    }),
    [
      nodeId,
      session,
      onAnswer,
      onHandoff,
      onFork,
      onRewind,
      onOpenFile,
      onRunCommand,
      resolveMediaUrl,
      onOpenSubagent,
      items,
      childrenByParent,
      tasksByToolItem,
      runnablePlan,
      latestNeedsInputByChild,
    ],
  );

  const jumpToItem = useCallback((itemId: string, turnIdx?: number): boolean => {
    const el = scroller.current?.querySelector<HTMLElement>(`[data-item-id="${CSS.escape(itemId)}"]`);
    if (el) {
      pinned.current = false;
      el.scrollIntoView({ behavior: "smooth", block: turnIdx !== undefined ? "start" : "center" });
      setFlashItemId(itemId);
      setTimeout(() => setFlashItemId((cur) => (cur === itemId ? undefined : cur)), 1500);
    }
    if (turnIdx !== undefined) setActiveTurn(turnIdx);
    return el !== null;
  }, []);

  useEffect(() => {
    if (!scrollTarget) return;
    // The target may sit in folds that open for it through forceOpenItemId, a render each: look again for a few frames.
    let raf = 0;
    let frames = 0;
    const look = () => {
      if (!jumpToItem(scrollTarget.itemId) && ++frames < 10) raf = requestAnimationFrame(look);
    };
    look();
    return () => cancelAnimationFrame(raf);
  }, [scrollTarget, jumpToItem]);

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

  // What the frame after a scroll or a change shows: whether the pill is due, and which turn the rail marks.
  // The turn costs a layout read per turn from the end, so it waits for a frame, and for the rail to have room.
  const measure = (el: HTMLElement) => {
    const anchor = pinned.current ? undefined : anchorOf(el);
    if (anchor) anchors.set(scrollKey, anchor);
    else anchors.delete(scrollKey);
    setFar(el.scrollHeight - el.scrollTop - el.clientHeight > FAR_PX);
    if (!minimapRoom || minimapTurns.length < 2) return;
    const top = el.getBoundingClientRect().top + 120;
    for (let i = minimapTurns.length - 1; i >= 0; i--) {
      const anchor = el.querySelector<HTMLElement>(`[data-item-id="${CSS.escape(minimapTurns[i]!.anchorItemId)}"]`);
      if (anchor && anchor.getBoundingClientRect().top <= top) {
        setActiveTurn(i);
        return;
      }
    }
    setActiveTurn(0);
  };
  const latestMeasure = useRef(measure);
  useLayoutEffect(() => {
    latestMeasure.current = measure;
  });

  const scheduleMeasure = (el: HTMLElement) => {
    if (scrollRaf.current !== null) return;
    scrollRaf.current = requestAnimationFrame(() => {
      scrollRaf.current = null;
      latestMeasure.current(el);
    });
  };

  // Following the end is decided on the scroll itself, before output arriving in the same frame can pull the view back.
  const handleScroll = (el: HTMLElement) => {
    const top = el.scrollTop;
    pinned.current = followsEnd(pinned.current, top, lastTop.current, el.scrollHeight - top - el.clientHeight);
    lastTop.current = top;
    scheduleMeasure(el);
  };

  // A fold the reader opens or closes keeps its toggle in place; it lets go of the end only when the end
  // went out of reach. It reads refs alone, so the first render's is every render's.
  const disclosure = useMemo<DisclosureHost>(
    () => ({
      scroller: () => scroller.current!,
      settled: () => {
        const el = scroller.current!;
        pinned.current = el.scrollHeight - el.scrollTop - el.clientHeight < FOLLOW_PX;
        lastTop.current = el.scrollTop;
        scheduleMeasure(el);
      },
    }),
    [],
  );

  useLayoutEffect(() => {
    const el = scroller.current;
    if (!el) return;
    if (!restored.current) {
      restored.current = true;
      // Back where the reader left it; with the row it started at gone, at the end.
      const anchor = anchors.get(scrollKey);
      if (anchor && restoreAnchor(el, anchor)) pinned.current = false;
    } else if (!followsEnd(true, el.scrollTop, lastTop.current, el.scrollHeight - el.scrollTop - el.clientHeight)) {
      // The reader may have moved up since the timeline last looked, the scroll not yet reported. Taking hold
      // again is left to the scroll itself: a jump that let go may not have moved far yet.
      pinned.current = false;
    }
    if (pinned.current) el.scrollTop = el.scrollHeight;
    else if (earlier < laidOut.current.earlier) el.scrollTop += el.scrollHeight - laidOut.current.height;
    laidOut.current = { height: el.scrollHeight, earlier };
    lastTop.current = el.scrollTop;
    scheduleMeasure(el);
  }, [rows, bottomInset, scrollKey, earlier]);

  // Content that changes height between renders (an image loading, a fold opened) changes how far earlier turns
  // arriving above must shift the view; the layout keeps the height it measures from current.
  useEffect(() => {
    if (!contentEl) return;
    const observer = new ResizeObserver(() => {
      laidOut.current.height = scroller.current!.scrollHeight;
    });
    observer.observe(contentEl);
    return () => observer.disconnect();
  }, [contentEl]);

  useEffect(() => {
    if (minimapRoom) scheduleMeasure(scroller.current!);
  }, [minimapRoom]);

  // Earlier turns arrive above what is on screen, which stays in place even when it was at the end.
  const loadEarlier = () => {
    pinned.current = false;
    setLoadingEarlier(true);
    void onLoadEarlier().finally(() => setLoadingEarlier(false));
  };

  const backToBottom = () => {
    // Output arriving while the view glides down keeps it headed for the end.
    const el = scroller.current!;
    pinned.current = true;
    anchors.delete(scrollKey);
    el.scrollTo({ top: el.scrollHeight, behavior: "smooth" });
  };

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
          ref={scrollerRef}
          className="chat-lane min-h-0 flex-1 overflow-y-auto overscroll-y-contain [overflow-anchor:none]"
          style={{ paddingBottom: bottomInset + 16 }}
          onScroll={(e) => handleScroll(e.currentTarget)}
          onWheel={(e) => {
            // A wheel turned up lets go before the scroll it causes is reported, unless a block inside
            // that can still scroll up takes the wheel itself.
            if (e.deltaY >= 0 || e.currentTarget.scrollTop === 0) return;
            for (let el = e.target as Element | null; el && el !== e.currentTarget; el = el.parentElement) {
              if (el.scrollTop > 0) return;
            }
            pinned.current = false;
          }}
        >
          <div ref={setContentEl} className="chat-content flex min-w-0 flex-col pt-2">
            {session.handoff && <HandoffBanner nodeId={nodeId} handoff={session.handoff} />}
            {earlier > 0 && (
              <button
                type="button"
                disabled={loadingEarlier}
                onClick={loadEarlier}
                className="mx-auto mb-3 inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-border px-3 py-1 text-muted-foreground text-xs hover:bg-accent hover:text-foreground disabled:cursor-default disabled:hover:bg-transparent disabled:hover:text-muted-foreground"
              >
                {loadingEarlier ? (
                  <>
                    <Spinner className="size-3" />
                    正在加载更早的对话…
                  </>
                ) : (
                  `显示更早的 ${earlier} 轮对话`
                )}
              </button>
            )}
            <DisclosureContext value={disclosure}>
              <JumpContext value={scrollTarget?.nonce ?? 0}>
                <TurnSections
                  rows={rows}
                  turnIndices={turnIndices}
                  highlightedItemId={highlightedItemId}
                  flashItemId={flashItemId}
                  forceOpenItemId={scrollTarget?.itemId}
                />
              </JumpContext>
            </DisclosureContext>
          </div>
        </div>
        {minimapRoom && <TurnMinimap turns={minimapTurns} activeIndex={activeTurn} onJump={jumpToItem} />}
        <SelectionMenu containerRef={scroller} onAdd={onAddAnnotation} />
        {far && (
          <button
            type="button"
            aria-label="回到底部"
            title="回到底部"
            onClick={backToBottom}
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

/**
 * Splits top-level rows into sticky turn sections: each real user message starts
 * a new <section> and sticks at the top of the viewport until the next real user
 * message pushes it away (auto-resumed watch turns remain under the same user box).
 */
function TurnSections({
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
  const sections: { key: string; rows: Row[] }[] = [];
  for (let i = 0; i < rows.length; i++) {
    const row = rows[i]!;
    if (row.kind === "user" || sections.length === 0) {
      sections.push({ key: keyOf(row, i), rows: [row] });
    } else {
      sections.at(-1)!.rows.push(row);
    }
  }
  return sections.map((section) => (
    <section key={section.key} className="flex flex-col">
      <RowList
        rows={section.rows}
        stickyUser
        turnIndices={turnIndices}
        highlightedItemId={highlightedItemId}
        flashItemId={flashItemId}
        forceOpenItemId={forceOpenItemId}
      />
    </section>
  ));
}

function RowList({
  rows,
  stickyUser = false,
  turnIndices,
  highlightedItemId,
  flashItemId,
  forceOpenItemId,
}: {
  rows: Row[];
  stickyUser?: boolean;
  turnIndices: Map<string, number>;
  highlightedItemId?: string;
  flashItemId?: string;
  forceOpenItemId?: string;
}) {
  return rows.map((row, i) => {
    const id = itemIdOf(row);
    if (stickyUser && row.kind === "user") {
      return (
        <Fragment key={keyOf(row, i)}>
          {/* Non-sticky anchor keeps document-order coordinates monotonic for scroll anchoring and minimap jumps. */}
          <div data-item-id={id} className="h-0 scroll-mt-2" aria-hidden />
          <div className={cn("sticky top-0 z-10 bg-background pt-2 pb-2", id && id === flashItemId && "animate-quote-flash")}>
            <RowView
              row={row}
              turnIndices={turnIndices}
              highlightedItemId={highlightedItemId}
              flashItemId={flashItemId}
              forceOpenItemId={forceOpenItemId}
            />
          </div>
        </Fragment>
      );
    }
    return (
      <div
        key={keyOf(row, i)}
        className={cn(spacing[row.kind], "scroll-mt-16", id && id === flashItemId && "animate-quote-flash")}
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
            time={row.item.createTime}
          />
        )
      );
    case "subagents-finished":
      return (
        <WatchTurnRow
          row={row}
          turnIndex={turnIndices.get(row.turn)}
          forceOpen={forceOpenItemId !== undefined && rowContainsItem(row, forceOpenItemId, ctx.childrenByParent)}
        >
          {row.rows && (
            <RowList
              rows={row.rows}
              turnIndices={turnIndices}
              highlightedItemId={highlightedItemId}
              flashItemId={flashItemId}
              forceOpenItemId={forceOpenItemId}
            />
          )}
        </WatchTurnRow>
      );
    case "assistant":
      return (
        row.item.body.case === "text" && (
          <AssistantRow
            itemId={row.item.id}
            text={row.item.body.value.text}
            streaming={row.item.body.value.streaming}
            final={row.final}
            turnIndex={turnIndices.get(row.item.turn || row.item.id)}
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
      return <WorkGroup row={row} forceOpenItemId={forceOpenItemId} />;
    case "approval":
      return row.item.body.case === "prompt" && <ApprovalRow item={row.item} prompt={row.item.body.value} />;
    case "answered":
      return row.item.body.case === "prompt" && <AnsweredRow item={row.item} prompt={row.item.body.value} />;
    case "todos":
      return row.item.body.case === "todos" && <TodosCard todos={row.item.body.value.todos} />;
    case "notice":
      return row.item.body.case === "notice" && <NoticeRow notice={row.item.body.value} />;
    case "discussion-entry":
      return (
        row.item.body.case === "discussion" && (
          <DiscussionEntryRow
            itemId={row.item.id}
            entry={row.item.body.value}
            highlighted={row.item.id === highlightedItemId}
            time={row.item.createTime}
          />
        )
      );
    case "discussion-progress":
      return row.item.body.case === "discussionProgress" && <DiscussionProgressRow progress={row.item.body.value} />;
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
    case "stopped":
      return <StoppedRow end={row.end} />;
    case "working":
      return <WorkingRow phase={row.phase} />;
  }
}

const spacing: Record<Row["kind"], string> = {
  user: "pb-2",
  "subagents-finished": "pb-2",
  assistant: "pb-3",
  plan: "pb-3",
  subagent: "pb-2",
  work: "pb-1",
  approval: "pb-2",
  answered: "pb-1",
  todos: "pb-3",
  notice: "pb-3",
  "discussion-entry": "pb-3.5",
  "discussion-progress": "pb-3",
  "turn-fold": "pb-2",
  stopped: "pb-2",
  working: "pb-1",
};

function keyOf(row: Row, i: number): string {
  switch (row.kind) {
    case "work":
      return `work:${row.id}`;
    case "turn-fold":
      return `fold:${row.turn}`;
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
      return row.rows.some((r) => rowContainsItem(r, itemId, childrenByParent));
    case "subagents-finished":
      return row.item.id === itemId || (row.rows?.some((r) => rowContainsItem(r, itemId, childrenByParent)) ?? false);
    case "stopped":
    case "working":
      return false;
    default:
      return row.item.id === itemId;
  }
}
