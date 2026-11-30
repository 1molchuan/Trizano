// The panes beside the chat, laid out as Claude Desktop does
// (research2/desktop-panes.md §1): columns of stacked panes when there is
// room, one column floating over the chat when there is less, and one pane
// in a full-screen sheet on a phone. They run the full height, their headers
// level with the chat's, between the chat and the work rail that opens them.
// The mechanics follow t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/RightPanelSheet.tsx.

import { Fragment, useEffect, useLayoutEffect, useRef, type ReactNode } from "react";

import { PanePlacementContext, type PanePlacement } from "~/components/panes/PaneFrame";
import { PANES, type PaneProps } from "~/components/panes/registry";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { useSessionStatus, type SessionStatus } from "~/components/SessionBits";
import { Sheet, SheetPopup, SheetTitle } from "~/components/ui/sheet";
import { useIsMobile } from "~/hooks/useMediaQuery";
import { cn } from "~/lib/utils";
import {
  columnOf,
  currentPane,
  panes,
  setView,
  useLayout,
  usePaneView,
  usePaneViewOf,
  type PaneColumn,
  type PaneKind,
  type PaneLayout,
} from "~/state/panes";

const WIDE = 1100;
const COLUMN_MIN = 280;
const CHAT_MIN = 360;
const PANE_MIN = 140; // a 48px header and some content

/** The columns' widths: as set or 2/5 of the room split evenly, at least COLUMN_MIN each, narrowed from the left to leave the chat CHAT_MIN. */
export function columnWidths(columns: PaneColumn[], main: number): number[] {
  const room = main - CHAT_MIN - columns.length;
  const wanted = columns.map((c) => Math.max(COLUMN_MIN, c.width || Math.round((main * 0.4) / columns.length)));
  let over = wanted.reduce((a, b) => a + b, 0) - room;
  return wanted.map((w) => {
    const cut = Math.max(0, Math.min(over, w - COLUMN_MIN));
    over -= cut;
    return w - cut;
  });
}

/** width is the room for the chat and the panes together. */
export function PaneArea({ width, ...props }: PaneProps & { width: number }) {
  const { scope } = props;
  const layout = useLayout(scope);
  const { away } = usePaneViewOf(scope);
  const status = useSessionStatus(props.nodeId, props.session);
  // Nothing shows before the area is laid out, so a pane never mounts in the wrong place first.
  const measured = width > 0;
  // The sheet is a phone's; a narrow area on a wider screen (a split view, the sidebar open) floats the column instead.
  const phone = useIsMobile();
  const mode = phone ? "sheet" : width >= WIDE ? "columns" : "overlay";
  // Away, the panes stay open but off screen until the work rail, a shortcut or a link brings them back.
  const shown = measured && layout.columns.length > 0 && !away;

  // A phone opens on the conversation: the sheet waits until a pane is asked for on this page.
  useLayoutEffect(() => {
    if (!measured) return;
    if (mode === "sheet" && !(scope in usePaneView.getState())) panes.setAway(scope, true);
    setView(scope, { mode });
  }, [measured, mode, scope]);

  const escapes = shown && mode !== "sheet" && (layout.maximized !== null || mode === "overlay");

  // Esc restores a maximized pane, or sends the floating column away. Menus
  // close on Esc first, a terminal keeps its Esc, and listening on the
  // document comes before the composer's Esc on the window, which would stop the turn.
  useEffect(() => {
    if (!escapes) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape" || e.defaultPrevented || document.activeElement?.closest("[data-terminal]")) return;
      e.preventDefault();
      if (layout.maximized) panes.maximize(scope, null);
      else panes.setAway(scope, true);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [escapes, layout.maximized, scope]);

  if (!shown) return null;

  const pane = (kind: PaneKind) => {
    const Pane = PANES[kind].component;
    return <Pane key={kind} {...props} />;
  };

  if (mode === "sheet") {
    const kind = currentPane(scope)!;
    const placement: PanePlacement = { mode: "sheet", onBack: () => panes.setAway(scope, true) };
    return (
      <Sheet open onOpenChange={(open) => !open && panes.setAway(scope, true)}>
        <SheetPopup side="right" showCloseButton={false} className="h-dvh w-full max-w-none rounded-none border-0 bg-background">
          <SheetTitle className="sr-only">{PANES[kind].title}</SheetTitle>
          <PanePlacementContext value={placement}>{pane(kind)}</PanePlacementContext>
        </SheetPopup>
      </Sheet>
    );
  }

  // A maximized pane stays where it is, so nothing in it starts over, and covers the rest from there.
  if (mode === "overlay") {
    const index = layout.maximized ? columnOf(layout, layout.maximized) : layout.lastColumn;
    return (
      <>
        {!layout.maximized && <div aria-hidden className="absolute inset-0 z-20" onPointerDown={() => panes.setAway(scope, true)} />}
        <div
          className={cn(
            "absolute inset-y-0 right-0 z-30 flex flex-col bg-background",
            layout.maximized ? "left-0" : "w-[min(480px,70%)] border-divider border-l shadow-panel",
          )}
        >
          <Column scope={scope} mode={mode} index={index} column={layout.columns[index]!} maximized={layout.maximized} status={status} pane={pane} />
        </div>
      </>
    );
  }

  return <Columns scope={scope} layout={layout} width={width} status={status} pane={pane} />;
}

function Columns(p: { scope: string; layout: PaneLayout; width: number; status?: SessionStatus; pane: (kind: PaneKind) => ReactNode }) {
  const widths = columnWidths(p.layout.columns, p.width);
  const room = p.width - CHAT_MIN - widths.length;
  return p.layout.columns.map((column, i) => (
    <div key={column.id} className="flex shrink-0">
      {/* On the column's left: dragging it left widens the column. */}
      <ResizeHandle
        orientation="vertical"
        label="调整窗格列宽"
        onDrag={(delta) => {
          const others = widths.reduce((a, b) => a + b, 0) - widths[i]!;
          panes.resizeColumn(p.scope, i, Math.min(Math.max(widths[i]! - delta, COLUMN_MIN), room - others));
        }}
      />
      <div className="flex min-h-0 flex-col" style={{ width: widths[i] }}>
        <Column scope={p.scope} mode="columns" index={i} column={column} maximized={p.layout.maximized} status={p.status} pane={p.pane} />
      </div>
    </div>
  ));
}

/**
 * A column's panes, stacked by their height fractions, with a line to drag
 * between each two. The maximized one is lifted out to cover the chat and the
 * other panes: its nearest positioned ancestor is the area between the
 * sidebar and the work rail, or the floating column.
 */
function Column(p: {
  scope: string;
  mode: "columns" | "overlay";
  index: number;
  column: PaneColumn;
  maximized: PaneKind | null;
  status?: SessionStatus;
  pane: (kind: PaneKind) => ReactNode;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const { panes: kinds, heights } = p.column;
  return (
    <div ref={ref} className="flex min-h-0 flex-1 flex-col">
      {kinds.map((kind, j) => (
        <Fragment key={kind}>
          {j > 0 && (
            <ResizeHandle
              orientation="horizontal"
              label="调整窗格行高"
              onDrag={(delta) => {
                const min = PANE_MIN / ref.current!.clientHeight;
                const fraction = Math.min(Math.max(delta / ref.current!.clientHeight, min - heights[j - 1]!), heights[j]! - min);
                panes.resizeRow(p.scope, p.index, j, fraction);
              }}
            />
          )}
          <div
            className={cn("flex min-h-0 basis-0", p.maximized === kind && "absolute inset-0 z-30 bg-background")}
            style={{ flexGrow: heights[j] }}
          >
            <PanePlacementContext value={{ mode: p.mode, topmost: j === 0, status: p.status }}>{p.pane(kind)}</PanePlacementContext>
          </div>
        </Fragment>
      ))}
    </div>
  );
}
