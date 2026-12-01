import { useEffect, useLayoutEffect, useRef, useState } from "react";

const KEY_STEP = 16;
const KEYS: Record<"vertical" | "horizontal", Record<string, number>> = {
  vertical: { ArrowLeft: -KEY_STEP, ArrowRight: KEY_STEP },
  horizontal: { ArrowUp: -KEY_STEP, ArrowDown: KEY_STEP },
};

/**
 * A 1px dividing line with a 7px grip (after Orca's PaneSplitResizeHandle).
 * While it is dragged, onDrag gets how far it is from where the drag began,
 * in px, once per animation frame (right or down is positive): the caller
 * moves the DOM itself, so nothing renders during the drag. Releasing it, or
 * losing the pointer or the window, commits once with the final offset. The
 * arrow keys move it 16px at a time, each a drag of its own.
 */
export function ResizeHandle(p: {
  orientation: "vertical" | "horizontal";
  label: string;
  onDrag: (offset: number) => void;
  onCommit: (offset: number) => void;
}) {
  const [dragging, setDragging] = useState(false);
  const drag = useRef({ start: 0, offset: 0, frame: 0, release: () => {} });
  // A frame flushes into the callbacks of the latest render.
  const latest = useRef(p);
  useLayoutEffect(() => {
    latest.current = p;
  });
  // Unmounted mid-drag (the layout changed under it), the pending frame is dropped.
  useEffect(() => {
    const d = drag.current;
    return () => {
      cancelAnimationFrame(d.frame);
      d.release();
    };
  }, []);
  const vertical = p.orientation === "vertical";
  const at = (e: React.PointerEvent) => (vertical ? e.clientX : e.clientY);

  const end = () => {
    const d = drag.current;
    cancelAnimationFrame(d.frame);
    d.frame = 0;
    d.release();
    d.release = () => {};
    document.body.style.removeProperty("cursor");
    setDragging(false);
    // The frame cancelled may have held the last move: what shows matches what is kept.
    latest.current.onDrag(d.offset);
    latest.current.onCommit(d.offset);
  };

  return (
    <div
      role="separator"
      aria-orientation={p.orientation}
      aria-label={p.label}
      tabIndex={0}
      data-orientation={p.orientation}
      data-dragging={dragging || undefined}
      className="group relative z-10 shrink-0 touch-none bg-divider outline-none hover:bg-ring/60 focus-visible:bg-ring data-[orientation=horizontal]:h-px data-[orientation=vertical]:w-px data-[orientation=horizontal]:cursor-row-resize data-[orientation=vertical]:cursor-col-resize data-dragging:bg-ring"
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.preventDefault();
        const el = e.currentTarget;
        const id = e.pointerId;
        el.setPointerCapture(id);
        // Leaving the window mid-drag (a switch of apps) may keep the capture: let it go, which ends the drag.
        const blur = () => el.hasPointerCapture(id) && el.releasePointerCapture(id);
        window.addEventListener("blur", blur);
        drag.current = { start: at(e), offset: 0, frame: 0, release: () => window.removeEventListener("blur", blur) };
        document.body.style.cursor = vertical ? "col-resize" : "row-resize";
        setDragging(true);
      }}
      onPointerMove={(e) => {
        if (!dragging) return;
        const d = drag.current;
        d.offset = at(e) - d.start;
        d.frame ||= requestAnimationFrame(() => {
          d.frame = 0;
          latest.current.onDrag(d.offset);
        });
      }}
      // Releasing ends the drag, and so does losing the pointer to the browser (a touch it takes for a gesture, the window left).
      onLostPointerCapture={() => dragging && end()}
      onKeyDown={(e) => {
        const step = KEYS[p.orientation][e.key];
        if (step === undefined) return;
        e.preventDefault();
        p.onDrag(step);
        p.onCommit(step);
      }}
    >
      <span className="absolute group-data-[orientation=horizontal]:inset-x-0 group-data-[orientation=vertical]:inset-y-0 group-data-[orientation=horizontal]:-inset-y-[3px] group-data-[orientation=vertical]:-inset-x-[3px]" />
    </div>
  );
}
