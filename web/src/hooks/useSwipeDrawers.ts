import { useEffect, useState, type RefObject } from "react";

const MOBILE_MAX_PX = 640;
const LOCK_DX_PX = 14;
const OPEN_DX_PX = 68;
const OPEN_VELOCITY = 0.45; // px/ms

function shouldIgnoreTarget(target: EventTarget | null): boolean {
  const sel = window.getSelection();
  if (sel && !sel.isCollapsed) return true;
  let el = target instanceof HTMLElement ? target : null;
  while (el) {
    const tag = el.tagName;
    if (tag === "INPUT" || tag === "TEXTAREA" || tag === "SELECT" || tag === "PRE" || tag === "TABLE") return true;
    if (el.hasAttribute("data-terminal") || el.hasAttribute("data-no-swipe")) return true;
    // Yield to any horizontally scrollable container (code blocks, pill strips, tables).
    if (el.scrollWidth > el.clientWidth + 4) {
      const overflowX = getComputedStyle(el).overflowX;
      if (overflowX === "auto" || overflowX === "scroll") return true;
    }
    el = el.parentElement;
  }
  return false;
}

export interface SwipePreview {
  side: "left" | "right";
  progress: number; // 0..1
}

/**
 * 1:1 horizontal swipe gesture for mobile viewports (<640px):
 * right-swipe opens the left sidebar drawer; left-swipe opens the right pane sheet.
 * Automatically yields to horizontally scrollable code blocks and active text selection.
 */
export function useSwipeDrawers(
  ref: RefObject<HTMLElement | null>,
  opts: {
    enabled: boolean;
    onOpenLeft: () => void;
    onOpenRight: () => void;
  },
): SwipePreview | null {
  const [preview, setPreview] = useState<SwipePreview | null>(null);

  useEffect(() => {
    const el = ref.current;
    if (!el || !opts.enabled) return;

    let startX = 0;
    let startY = 0;
    let startTime = 0;
    let locked: "left" | "right" | null = null;
    let aborted = false;

    const onStart = (e: TouchEvent) => {
      if (window.innerWidth >= MOBILE_MAX_PX || e.touches.length !== 1) {
        aborted = true;
        return;
      }
      if (shouldIgnoreTarget(e.target)) {
        aborted = true;
        return;
      }
      const t = e.touches[0]!;
      startX = t.clientX;
      startY = t.clientY;
      startTime = Date.now();
      locked = null;
      aborted = false;
    };

    const onMove = (e: TouchEvent) => {
      if (aborted || e.touches.length !== 1) return;
      const t = e.touches[0]!;
      const dx = t.clientX - startX;
      const dy = t.clientY - startY;
      if (!locked) {
        if (Math.abs(dy) > Math.abs(dx) && Math.abs(dy) > 10) {
          aborted = true;
          return;
        }
        if (Math.abs(dx) < LOCK_DX_PX) return;
        locked = dx > 0 ? "left" : "right";
      }
      const dist = locked === "left" ? Math.max(0, dx) : Math.max(0, -dx);
      setPreview({ side: locked, progress: Math.min(1, dist / (OPEN_DX_PX * 1.4)) });
    };

    const onEnd = (e: TouchEvent) => {
      if (aborted || !locked) {
        setPreview(null);
        return;
      }
      const t = e.changedTouches[0];
      const dx = t ? t.clientX - startX : 0;
      const dt = Math.max(1, Date.now() - startTime);
      const dist = locked === "left" ? dx : -dx;
      const velocity = dist / dt;
      if (dist >= OPEN_DX_PX || (dist >= 32 && velocity >= OPEN_VELOCITY)) {
        if (locked === "left") opts.onOpenLeft();
        else opts.onOpenRight();
      }
      locked = null;
      setPreview(null);
    };

    const onCancel = () => {
      locked = null;
      aborted = true;
      setPreview(null);
    };

    el.addEventListener("touchstart", onStart, { passive: true });
    el.addEventListener("touchmove", onMove, { passive: true });
    el.addEventListener("touchend", onEnd, { passive: true });
    el.addEventListener("touchcancel", onCancel, { passive: true });
    return () => {
      el.removeEventListener("touchstart", onStart);
      el.removeEventListener("touchmove", onMove);
      el.removeEventListener("touchend", onEnd);
      el.removeEventListener("touchcancel", onCancel);
    };
  }, [ref, opts.enabled, opts.onOpenLeft, opts.onOpenRight]);

  return preview;
}
