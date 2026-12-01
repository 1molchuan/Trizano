import { CheckIcon, MessageSquarePlusIcon, QuoteIcon, XIcon } from "lucide-react";
import { useEffect, useRef, useState, type RefObject } from "react";

import { Button } from "~/components/ui/button";
import { isComposing } from "~/lib/utils";

interface SelectionTarget {
  itemId: string;
  quote: string;
  x: number;
  y: number;
  below: boolean;
}

function findAssistantItemId(node: Node | null): string | null {
  let cur: Node | null = node;
  while (cur) {
    if (cur instanceof HTMLElement) {
      const id = cur.getAttribute("data-assistant-item-id");
      if (id) return id;
    }
    cur = cur.parentNode;
  }
  return null;
}

/**
 * Floating action bar shown when selecting text inside an assistant response:
 * sits above the selection on desktop and below on coarse touch screens to
 * avoid the OS native copy menu.
 */
export function SelectionMenu({
  containerRef,
  onAdd,
}: {
  containerRef: RefObject<HTMLDivElement | null>;
  onAdd?: (itemId: string, quote: string, note: string) => void;
}) {
  const [target, setTarget] = useState<SelectionTarget | null>(null);
  const [annotating, setAnnotating] = useState(false);
  const [note, setNote] = useState("");
  const menuRef = useRef<HTMLDivElement>(null);
  const inputRef = useRef<HTMLInputElement>(null);

  useEffect(() => {
    if (!onAdd) return;
    const readSelection = () => {
      const container = containerRef.current;
      const sel = window.getSelection();
      if (!container || !sel || sel.isCollapsed || sel.rangeCount === 0) {
        if (!annotating) setTarget(null);
        return;
      }
      const quote = sel.toString().trim();
      if (quote.length < 2) {
        if (!annotating) setTarget(null);
        return;
      }
      const range = sel.getRangeAt(0);
      if (!container.contains(range.commonAncestorContainer)) {
        if (!annotating) setTarget(null);
        return;
      }
      const itemId = findAssistantItemId(range.startContainer) ?? findAssistantItemId(range.commonAncestorContainer);
      if (!itemId) {
        if (!annotating) setTarget(null);
        return;
      }
      const rect = range.getBoundingClientRect();
      if (rect.width === 0 && rect.height === 0) return;
      const coarse = window.matchMedia("(pointer: coarse)").matches;
      const below = coarse || rect.top < 72;
      const x = Math.min(window.innerWidth - 140, Math.max(140, rect.left + rect.width / 2));
      const y = below ? Math.min(window.innerHeight - 64, rect.bottom + 10) : Math.max(12, rect.top - 44);
      setTarget({ itemId, quote, x, y, below });
    };

    const onPointerUp = () => requestAnimationFrame(readSelection);
    const onSelectionChange = () => {
      const sel = window.getSelection();
      if ((!sel || sel.isCollapsed) && !annotating) setTarget(null);
    };
    const onPointerDown = (e: PointerEvent) => {
      if (menuRef.current?.contains(e.target as Node)) return;
      setAnnotating(false);
      setNote("");
      setTarget(null);
    };
    // The bar sits where the selection was, so the timeline scrolling it away closes the bar. A note being
    // written outlives the scroll: output streaming in, a terminal or another pane scrolling leave it be.
    const scroller = containerRef.current!;
    const onScroll = () => {
      if (!annotating) setTarget(null);
    };

    document.addEventListener("pointerup", onPointerUp);
    document.addEventListener("selectionchange", onSelectionChange);
    document.addEventListener("pointerdown", onPointerDown);
    scroller.addEventListener("scroll", onScroll, { passive: true });
    return () => {
      document.removeEventListener("pointerup", onPointerUp);
      document.removeEventListener("selectionchange", onSelectionChange);
      document.removeEventListener("pointerdown", onPointerDown);
      scroller.removeEventListener("scroll", onScroll);
    };
  }, [containerRef, onAdd, annotating]);

  useEffect(() => {
    if (annotating) inputRef.current?.focus();
  }, [annotating]);

  if (!target || !onAdd) return null;

  const commit = (text: string) => {
    onAdd(target.itemId, target.quote, text.trim());
    window.getSelection()?.removeAllRanges();
    setAnnotating(false);
    setNote("");
    setTarget(null);
  };

  const half = annotating ? 168 : 116;
  const clampedX =
    window.innerWidth <= half * 2 + 24
      ? window.innerWidth / 2
      : Math.min(window.innerWidth - half - 12, Math.max(half + 12, target.x));

  return (
    <div
      ref={menuRef}
      role="toolbar"
      aria-label="划词操作"
      style={{ left: clampedX, top: target.y }}
      onPointerDown={(e) => {
        // Keep selection intact when clicking buttons inside the toolbar.
        if ((e.target as HTMLElement).tagName !== "INPUT") e.preventDefault();
      }}
      className="glass-surface fixed z-40 flex max-w-[calc(100vw-24px)] -translate-x-1/2 items-center gap-1 rounded-full border border-border/80 p-1 shadow-panel"
    >
      {annotating ? (
        <form
          className="flex items-center gap-1 ps-2 pe-0.5"
          onSubmit={(e) => {
            e.preventDefault();
            commit(note);
          }}
        >
          <input
            ref={inputRef}
            value={note}
            onChange={(e) => setNote(e.target.value)}
            onKeyDown={(e) => {
              // Enter and Esc while picking a word belong to the IME: the form's submit waits for the note.
              if (isComposing(e.nativeEvent)) {
                if (e.key === "Enter") e.preventDefault();
                return;
              }
              if (e.key === "Escape") {
                setAnnotating(false);
                setNote("");
              }
            }}
            placeholder="输入批注，回车确认…"
            className="h-7 w-48 bg-transparent text-foreground text-xs outline-none placeholder:text-muted-foreground sm:w-60"
          />
          <Button type="submit" size="icon-xs" variant="ghost" aria-label="确认批注">
            <CheckIcon className="size-3.5 text-success-foreground" />
          </Button>
          <Button
            type="button"
            size="icon-xs"
            variant="ghost"
            aria-label="取消批注"
            onClick={() => {
              setAnnotating(false);
              setNote("");
            }}
          >
            <XIcon className="size-3.5" />
          </Button>
        </form>
      ) : (
        <>
          <button
            type="button"
            onClick={() => commit("")}
            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-3 text-foreground text-xs font-medium transition-colors hover:bg-accent"
          >
            <QuoteIcon className="size-3.5 text-clay" />
            <span>加入对话</span>
          </button>
          <span className="h-4 w-px bg-divider" aria-hidden />
          <button
            type="button"
            onClick={() => setAnnotating(true)}
            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-3 text-foreground text-xs font-medium transition-colors hover:bg-accent"
          >
            <MessageSquarePlusIcon className="size-3.5 text-info-foreground" />
            <span>添加批注</span>
          </button>
        </>
      )}
    </div>
  );
}
