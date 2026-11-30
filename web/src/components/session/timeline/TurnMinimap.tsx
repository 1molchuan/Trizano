import { useRef, useState } from "react";

import { TurnOutcome, type Item } from "@molchuan/proto/node/v1/item";

import { cn } from "~/lib/utils";

export interface MinimapTurn {
  index: number;
  turnId: string;
  anchorItemId: string;
  userSnippet: string;
  assistantSnippet: string;
  failed: boolean;
}

function snippetOf(text: string, maxChars = 72): string {
  const line = text
    .split("\n")
    .map((l) => l.trim())
    .find(Boolean);
  if (!line) return "";
  return line.length > maxChars ? `${line.slice(0, maxChars - 1)}…` : line;
}

/** Extracts chronological turns from timeline items for the left floating minimap rail. */
/** The turns of the items, numbered on from the earlier turns not among them. */
export function extractMinimapTurns(items: Item[], earlier = 0): MinimapTurn[] {
  const byTurn = new Map<string, MinimapTurn>();
  const order: MinimapTurn[] = [];
  for (const it of items) {
    if (it.parentToolId) continue;
    if (!it.turn && it.body.case === "notice") continue;
    const tid = it.turn || it.id;
    let entry = byTurn.get(tid);
    if (!entry) {
      entry = {
        index: earlier + order.length + 1,
        turnId: tid,
        anchorItemId: it.id,
        userSnippet: "",
        assistantSnippet: "",
        failed: false,
      };
      byTurn.set(tid, entry);
      order.push(entry);
    }
    switch (it.body.case) {
      case "user":
        entry.anchorItemId = it.id;
        if (it.body.value.watchCallbacks.length > 0) {
          entry.userSnippet = `回调：${it.body.value.watchCallbacks.map((c) => c.title || c.session).join("、")}`;
        } else if (!entry.userSnippet) {
          entry.userSnippet = snippetOf(it.body.value.text);
        }
        break;
      case "text":
        if (it.body.value.text) {
          entry.assistantSnippet = snippetOf(it.body.value.text, 96);
        }
        break;
      case "turnEnd":
        if (it.body.value.outcome === TurnOutcome.FAILED) {
          entry.failed = true;
        }
        break;
    }
  }
  return order;
}

/**
 * Floating left-edge turn tick rail for multi-turn conversations:
 * hover reveals a frosted turn preview card; click or vertical pointer-drag scrubs to any turn.
 */
export function TurnMinimap({
  turns,
  activeIndex,
  onJump,
}: {
  turns: MinimapTurn[];
  activeIndex: number;
  onJump: (itemId: string, index: number) => void;
}) {
  const railRef = useRef<HTMLDivElement>(null);
  const [hovered, setHovered] = useState<number | null>(null);
  const dragging = useRef(false);
  const lastJumped = useRef<number | null>(null);

  if (turns.length < 2) return null;

  const indexFromClientY = (clientY: number): number => {
    const rect = railRef.current?.getBoundingClientRect();
    if (!rect || rect.height <= 0) return 0;
    const pad = 10; // matches py-2.5
    const innerH = Math.max(1, rect.height - pad * 2);
    const ratio = Math.min(1, Math.max(0, (clientY - rect.top - pad) / innerH));
    return Math.min(turns.length - 1, Math.floor(ratio * turns.length));
  };

  const previewTurn = hovered !== null ? turns[hovered] : undefined;

  return (
    <div
      className="pointer-events-none absolute top-1/2 left-2 z-20 hidden -translate-y-1/2 items-center xl:flex"
      aria-label="对话轮次导航"
    >
      <div
        ref={railRef}
        role="slider"
        tabIndex={0}
        aria-label="跳转对话轮次"
        aria-valuemin={1}
        aria-valuemax={turns.length}
        aria-valuenow={activeIndex + 1}
        onPointerDown={(e) => {
          dragging.current = true;
          e.currentTarget.setPointerCapture(e.pointerId);
          const idx = indexFromClientY(e.clientY);
          setHovered(idx);
          lastJumped.current = idx;
          const t = turns[idx];
          if (t) onJump(t.anchorItemId, idx);
        }}
        onPointerMove={(e) => {
          const idx = indexFromClientY(e.clientY);
          setHovered(idx);
          if (dragging.current && idx !== lastJumped.current) {
            lastJumped.current = idx;
            const t = turns[idx];
            if (t) onJump(t.anchorItemId, idx);
          }
        }}
        onPointerUp={(e) => {
          dragging.current = false;
          lastJumped.current = null;
          if (e.currentTarget.hasPointerCapture(e.pointerId)) {
            e.currentTarget.releasePointerCapture(e.pointerId);
          }
        }}
        onPointerCancel={() => {
          dragging.current = false;
          lastJumped.current = null;
        }}
        onPointerLeave={() => {
          if (!dragging.current) setHovered(null);
        }}
        onKeyDown={(e) => {
          if (e.key === "ArrowDown" && activeIndex < turns.length - 1) {
            e.preventDefault();
            const next = turns[activeIndex + 1]!;
            onJump(next.anchorItemId, activeIndex + 1);
          } else if (e.key === "ArrowUp" && activeIndex > 0) {
            e.preventDefault();
            const prev = turns[activeIndex - 1]!;
            onJump(prev.anchorItemId, activeIndex - 1);
          }
        }}
        className="pointer-events-auto flex max-h-[55vh] cursor-pointer flex-col justify-center gap-1.5 rounded-full px-1.5 py-2.5 outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        {turns.map((t, idx) => {
          const isActive = idx === activeIndex;
          const isHover = idx === hovered;
          return (
            <span
              key={t.turnId}
              aria-hidden
              className="flex h-2 w-5 items-center py-0.5"
            >
              <span
                className={cn(
                  "block h-[2px] rounded-full transition-all duration-150",
                  t.failed
                    ? "bg-destructive/80"
                    : isActive || isHover
                      ? "bg-clay"
                      : "bg-muted-foreground/35",
                  isHover ? "w-5" : isActive ? "w-4" : "w-2.5",
                )}
              />
            </span>
          );
        })}
      </div>

      {previewTurn && (
        <div className="glass-surface pointer-events-none ms-2 w-64 rounded-xl border border-border/80 px-3 py-2 text-xs shadow-panel">
          <div className="mb-1 flex items-center justify-between gap-2">
            <span className="font-medium text-foreground tabular-nums">第 {previewTurn.index} 轮</span>
            {previewTurn.failed && <span className="text-destructive text-[11px]">失败</span>}
          </div>
          {previewTurn.userSnippet && (
            <p className="line-clamp-2 font-medium text-foreground/90">{previewTurn.userSnippet}</p>
          )}
          {previewTurn.assistantSnippet && (
            <p className="mt-1 line-clamp-2 text-muted-foreground">{previewTurn.assistantSnippet}</p>
          )}
        </div>
      )}
    </div>
  );
}
