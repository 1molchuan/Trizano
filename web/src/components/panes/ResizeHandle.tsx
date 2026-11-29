import { useRef, useState } from "react";

const KEY_STEP = 16;
const KEYS: Record<"vertical" | "horizontal", Record<string, number>> = {
  vertical: { ArrowLeft: -KEY_STEP, ArrowRight: KEY_STEP },
  horizontal: { ArrowUp: -KEY_STEP, ArrowDown: KEY_STEP },
};

/**
 * A 1px dividing line with a 6px grip that reports how far it is dragged,
 * one call per animation frame, in px since the last call (right or down is
 * positive). The arrow keys move it 16px at a time.
 */
export function ResizeHandle(p: {
  orientation: "vertical" | "horizontal";
  label: string;
  onDrag: (delta: number) => void;
  onEnd?: () => void;
}) {
  const [dragging, setDragging] = useState(false);
  const drag = useRef({ last: 0, pending: 0, frame: 0 });
  const vertical = p.orientation === "vertical";
  const at = (e: React.PointerEvent) => (vertical ? e.clientX : e.clientY);

  const flush = () => {
    const d = drag.current;
    d.frame = 0;
    if (d.pending !== 0) p.onDrag(d.pending);
    d.pending = 0;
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
        e.currentTarget.setPointerCapture(e.pointerId);
        drag.current.last = at(e);
        setDragging(true);
      }}
      onPointerMove={(e) => {
        if (!dragging) return;
        const d = drag.current;
        d.pending += at(e) - d.last;
        d.last = at(e);
        d.frame ||= requestAnimationFrame(flush);
      }}
      // Releasing ends the drag, and so does losing the pointer to the browser (a touch it takes for a gesture, the window left).
      onLostPointerCapture={() => {
        cancelAnimationFrame(drag.current.frame);
        flush();
        setDragging(false);
        p.onEnd?.();
      }}
      onKeyDown={(e) => {
        const step = KEYS[p.orientation][e.key];
        if (step === undefined) return;
        e.preventDefault();
        p.onDrag(step);
        p.onEnd?.();
      }}
    >
      <span className="absolute group-data-[orientation=horizontal]:inset-x-0 group-data-[orientation=vertical]:inset-y-0 group-data-[orientation=horizontal]:-inset-y-[3px] group-data-[orientation=vertical]:-inset-x-[3px]" />
    </div>
  );
}
