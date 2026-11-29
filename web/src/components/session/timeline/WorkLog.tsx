// Work-log row primitives. Adapted from t3code apps/web/src/components/chat/WorkLog.tsx
// and TimelineRowParts.tsx (MIT, see web/LICENSE-t3code).

import { timestampDate, type Timestamp } from "@bufbuild/protobuf/wkt";
import { ChevronRightIcon } from "lucide-react";
import { useState, type ReactNode } from "react";

import { formatClock } from "~/lib/format";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";

export interface LineProps {
  icon?: ReactNode;
  label: ReactNode;
  trailing?: ReactNode;
  /** Wrap the label instead of truncating it to one line. */
  wrap?: boolean;
}

export function WorkLine({ icon, label, trailing, wrap }: LineProps) {
  return (
    <div className={cn("flex min-h-6 min-w-0 gap-1.5 text-sm leading-relaxed", wrap ? "items-start" : "items-center")}>
      <span className="flex size-6 shrink-0 items-center justify-center text-muted-foreground [&_svg]:size-4">{icon}</span>
      <div className={cn("min-w-0 flex-1 text-subtle", !wrap && "truncate")}>{label}</div>
      {trailing}
    </div>
  );
}

const rowClass = "group/timeline-row relative w-full min-w-0 rounded-md px-0.5 py-0.5 text-left";
const focusRing = "focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70";

/** A work line; with details it toggles them open below itself. */
export function LogRow({ details, chevron, ...line }: LineProps & { details?: ReactNode; chevron?: boolean }) {
  const [open, setOpen] = useState(false);
  if (details === undefined) {
    return (
      <div className={rowClass}>
        <WorkLine {...line} />
      </div>
    );
  }
  return (
    <div className={rowClass}>
      <button type="button" aria-expanded={open} onClick={() => setOpen(!open)} className={cn("w-full cursor-pointer rounded-md text-left", focusRing)}>
        <WorkLine
          {...line}
          trailing={
            <>
              {line.trailing}
              {chevron && <Chevron open={open} />}
            </>
          }
        />
      </button>
      {open && details}
    </div>
  );
}

export function Chevron({ open, className }: { open: boolean; className?: string }) {
  return (
    <ChevronRightIcon
      className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform duration-150", open && "rotate-90", className)}
    />
  );
}

/** Expanded content under a work line, indented past its icon. */
export function WorkDetails({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn("ms-7 max-h-96 overflow-auto px-0.5 py-1 select-text", className)}>{children}</div>;
}

/** The row's time, shown while the row is hovered or focused. */
export function RowTime({ time, className }: { time: Timestamp | undefined; className?: string }) {
  // formatClock reads the time format; the rows stay on screen when it changes.
  useSetting("timeFormat");
  if (!time) return null;
  const date = timestampDate(time);
  return (
    <time
      dateTime={date.toISOString()}
      title={date.toLocaleString()}
      className={cn(
        "shrink-0 whitespace-nowrap text-muted-foreground text-xs tabular-nums opacity-0 transition-opacity group-hover/timeline-row:opacity-100 group-focus-within/timeline-row:opacity-100 pointer-coarse:opacity-100",
        className,
      )}
    >
      {formatClock(date)}
    </time>
  );
}

/**
 * Chrome under a message that appears while the row is hovered or focused.
 * Touch screens have no hover: there it takes no room until a tap focuses
 * the row, which therefore takes tabIndex -1.
 */
export const hoverReveal =
  "flex items-center gap-1 opacity-0 transition-opacity duration-200 group-hover/timeline-row:opacity-100 group-focus-within/timeline-row:opacity-100 pointer-coarse:not-group-focus-within/timeline-row:hidden";
