import { MessageCircleIcon, QuoteIcon, XIcon } from "lucide-react";
import { useCallback, useEffect, useLayoutEffect, useRef, useState, type RefObject } from "react";

import { Button } from "~/components/ui/button";
import { isMac } from "~/lib/platform";
import { isComposing } from "~/lib/utils";
import { useOverlay } from "~/state/overlay";

interface SelectionRect {
  top: number;
  bottom: number;
  centerX: number;
}

interface SelectionTarget {
  itemId: string;
  quote: string;
  rect: SelectionRect;
  coarse: boolean;
}

const CARD_GAP = 8;
const VIEWPORT_PAD = 12;

function placeCard(rect: SelectionRect, cardW: number, cardH: number): { left: number; top: number } {
  const vv = window.visualViewport;
  const vw = vv?.width ?? window.innerWidth;
  const vh = vv?.height ?? window.innerHeight;
  const ox = vv?.offsetLeft ?? 0;
  const oy = vv?.offsetTop ?? 0;

  const left = Math.max(ox + VIEWPORT_PAD, Math.min(ox + vw - cardW - VIEWPORT_PAD, rect.centerX - cardW / 2));
  const above = rect.top - cardH - CARD_GAP;
  const below = rect.bottom + CARD_GAP;
  const rawTop = above >= oy + VIEWPORT_PAD ? above : below + cardH <= oy + vh - VIEWPORT_PAD ? below : above;
  const top = Math.max(oy + VIEWPORT_PAD, Math.min(oy + vh - cardH - VIEWPORT_PAD, rawTop));
  return { left, top };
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
 * avoid the OS native copy menu. Clicking annotate turns it into an inline
 * note card before sending the quote and optional note to the composer.
 */
export function SelectionMenu({
  containerRef,
  onQuote,
  onAskSide,
}: {
  containerRef: RefObject<HTMLDivElement | null>;
  onQuote?: (itemId: string, quote: string, note: string) => void;
  onAskSide?: (itemId: string, quote: string) => void;
}) {
  const [target, setTarget] = useState<SelectionTarget | null>(null);
  const [annotating, setAnnotating] = useState(false);
  const [note, setNote] = useState("");
  const [cardPos, setCardPos] = useState<{ left: number; top: number } | null>(null);
  const menuRef = useRef<HTMLDivElement>(null);
  const noteRef = useRef<HTMLTextAreaElement>(null);
  const annotatingRef = useRef(false);
  annotatingRef.current = annotating;
  const onQuoteRef = useRef(onQuote);
  onQuoteRef.current = onQuote;
  const enabled = Boolean(onQuote);

  const close = useCallback(() => {
    annotatingRef.current = false;
    setAnnotating(false);
    setNote("");
    setCardPos(null);
    setTarget(null);
  }, []);

  useOverlay("bar", annotating && enabled, close);

  useEffect(() => {
    if (!enabled) return;
    const readSelection = () => {
      if (annotatingRef.current) return;
      const container = containerRef.current;
      const sel = window.getSelection();
      if (!container || !sel || sel.isCollapsed || sel.rangeCount === 0) {
        setTarget(null);
        return;
      }
      const quote = sel.toString().trim();
      if (quote.length < 2) {
        setTarget(null);
        return;
      }
      const range = sel.getRangeAt(0);
      if (!container.contains(range.commonAncestorContainer)) {
        setTarget(null);
        return;
      }
      const itemId = findAssistantItemId(range.startContainer) ?? findAssistantItemId(range.commonAncestorContainer);
      if (!itemId) {
        setTarget(null);
        return;
      }
      const r = range.getBoundingClientRect();
      if (r.width === 0 && r.height === 0) return;
      setTarget({
        itemId,
        quote,
        rect: { top: r.top, bottom: r.bottom, centerX: r.left + r.width / 2 },
        coarse: window.matchMedia("(pointer: coarse)").matches,
      });
    };

    const onPointerUp = (e: PointerEvent) => {
      if (annotatingRef.current || menuRef.current?.contains(e.target as Node)) return;
      requestAnimationFrame(readSelection);
    };
    const onSelectionChange = () => {
      if (annotatingRef.current) return;
      const sel = window.getSelection();
      if (!sel || sel.isCollapsed) setTarget(null);
    };
    const onPointerDown = (e: PointerEvent) => {
      if (menuRef.current?.contains(e.target as Node)) return;
      close();
    };
    // The bar sits where the selection was, so scrolling closes it, while an open note card stays put.
    const scroller = containerRef.current!;
    const onScroll = () => {
      if (!annotatingRef.current) setTarget(null);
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
  }, [containerRef, enabled, close]);

  useLayoutEffect(() => {
    if (!annotating || !target || !enabled) return;
    const update = () => {
      const el = menuRef.current!;
      const next = placeCard(target.rect, el.offsetWidth, el.offsetHeight);
      setCardPos((prev) => (prev && prev.left === next.left && prev.top === next.top ? prev : next));
    };
    update();
    const vv = window.visualViewport;
    vv?.addEventListener("resize", update);
    window.addEventListener("resize", update);
    return () => {
      vv?.removeEventListener("resize", update);
      window.removeEventListener("resize", update);
    };
  }, [annotating, target, enabled]);

  useEffect(() => {
    if (annotating) noteRef.current?.focus({ preventScroll: true });
  }, [annotating]);

  if (!target || !onQuote) return null;

  if (annotating) {
    const submit = () => {
      onQuoteRef.current!(target.itemId, target.quote, note.trim());
      window.getSelection()?.removeAllRanges();
      close();
    };
    const pos = cardPos ?? placeCard(target.rect, Math.min(352, window.innerWidth - 24), 180);

    return (
      <div
        ref={menuRef}
        role="dialog"
        aria-label="批注并加入对话"
        style={{ left: pos.left, top: pos.top }}
        className="fixed z-40 w-88 max-w-[calc(100vw-24px)] rounded-xl border border-border bg-popover p-3 text-popover-foreground shadow-panel"
      >
        <div className="mb-2 flex items-start justify-between gap-2">
          <div className="flex min-w-0 items-start gap-1.5">
            <QuoteIcon className="mt-0.5 size-3.5 shrink-0 text-clay" />
            <div className="max-h-20 overflow-y-auto whitespace-pre-wrap break-words text-xs leading-relaxed text-foreground">
              {target.quote}
            </div>
          </div>
          <button
            type="button"
            aria-label="取消批注"
            onClick={close}
            className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            <XIcon className="size-3.5" />
          </button>
        </div>
        <textarea
          ref={noteRef}
          rows={2}
          value={note}
          onChange={(e) => setNote(e.target.value)}
          onKeyDown={(e) => {
            if (isComposing(e.nativeEvent)) return;
            if (e.key === "Escape") {
              e.preventDefault();
              close();
              return;
            }
            if (e.key === "Enter" && (isMac ? e.metaKey : e.ctrlKey)) {
              e.preventDefault();
              submit();
            }
          }}
          placeholder={`写下批注…（${isMac ? "⌘" : "Ctrl"}+Enter 加入对话）`}
          className="w-full resize-none rounded-lg border border-border bg-card px-2.5 py-1.5 text-xs text-foreground outline-none focus:border-border-strong focus:ring-2 focus:ring-ring/25"
        />
        <div className="mt-2 flex items-center justify-end gap-1.5">
          <Button type="button" variant="ghost" size="xs" onClick={close}>
            取消
          </Button>
          <Button type="button" size="xs" onClick={submit}>
            加入对话
          </Button>
        </div>
      </div>
    );
  }

  const half = onAskSide ? 152 : 76;
  const clampedX =
    window.innerWidth <= half * 2 + 24
      ? window.innerWidth / 2
      : Math.min(window.innerWidth - half - 12, Math.max(half + 12, target.rect.centerX));
  const below = target.coarse || target.rect.top < 72;
  const y = below ? Math.min(window.innerHeight - 64, target.rect.bottom + 10) : Math.max(12, target.rect.top - 44);

  return (
    <div
      ref={menuRef}
      role="toolbar"
      aria-label="划词操作"
      style={{ left: clampedX, top: y }}
      // Keep the selection intact when clicking the buttons.
      onPointerDown={(e) => e.preventDefault()}
      className="glass-surface fixed z-40 flex max-w-[calc(100vw-24px)] -translate-x-1/2 items-center gap-1 rounded-full border border-border/80 p-1 shadow-panel"
    >
      <button
        type="button"
        onClick={() => {
          annotatingRef.current = true;
          setAnnotating(true);
        }}
        className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-3 text-foreground text-xs font-medium transition-colors hover:bg-accent"
      >
        <QuoteIcon className="size-3.5 text-clay" />
        <span>批注并加入对话</span>
      </button>
      {onAskSide && (
        <>
          <span className="h-4 w-px bg-divider" aria-hidden />
          <button
            type="button"
            onClick={() => {
              onAskSide(target.itemId, target.quote);
              window.getSelection()?.removeAllRanges();
              close();
            }}
            className="inline-flex h-8 cursor-pointer items-center gap-1.5 rounded-full px-3 text-foreground text-xs font-medium transition-colors hover:bg-accent"
          >
            <MessageCircleIcon className="size-3.5 text-info-foreground" />
            <span>在侧栏对话中提问</span>
          </button>
        </>
      )}
    </div>
  );
}
