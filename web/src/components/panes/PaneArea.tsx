// The panes beside the chat: one column of tabs, a second beside it when
// asked for, docked beside the chat when there is room, one column floating
// over the chat when there is less, and one pane in a full-screen sheet on a
// phone. They run the full height, their headers level with the chat's,
// between the chat and the work rail that opens them. The mechanics follow
// t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/RightPanelSheet.tsx and RightPanelTabs.tsx.

import { useEffect, useLayoutEffect, useRef, type ReactNode } from "react";

import { columnRoom, columnWidths, docks, dragColumn } from "~/components/panes/paneSizes";
import { PanePlacementContext, type PanePlacement } from "~/components/panes/PaneFrame";
import { PANES, type PaneProps } from "~/components/panes/registry";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { WorkbenchColumn } from "~/components/panes/WorkbenchColumn";
import { useSessionStatus, type SessionStatus } from "~/components/SessionBits";
import { Sheet, SheetPopup, SheetTitle } from "~/components/ui/sheet";
import { useSidebar } from "~/components/ui/sidebar";
import { useIsMobile } from "~/hooks/useMediaQuery";
import { cn } from "~/lib/utils";
import { useOverlay } from "~/state/overlay";
import { columnOf, currentPane, panes, setView, useLayout, usePaneView, usePaneViewOf, type PaneKind, type PaneLayout } from "~/state/panes";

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
  const mode = phone ? "sheet" : docks(layout.columns.length, width) ? "columns" : "overlay";
  // Away, the panes stay open but off screen until the work rail, a shortcut or a link brings them back.
  const shown = measured && layout.columns.length > 0 && !away;

  // A phone opens on the conversation: the sheet waits until a pane is asked for on this page.
  useLayoutEffect(() => {
    if (!measured) return;
    if (mode === "sheet" && !(scope in usePaneView.getState())) panes.setAway(scope, true);
    setView(scope, { mode });
  }, [measured, mode, scope]);

  // Esc restores a maximized pane, or sends the floating column away, once whatever is open over them has closed.
  useOverlay("pane", shown && mode !== "sheet" && (layout.maximized !== null || mode === "overlay"), () => {
    if (layout.maximized) panes.maximize(scope, null);
    else panes.setAway(scope, true);
  });

  useFoldedSidebar(scope, shown && mode !== "sheet");

  if (!shown) return null;

  const pane = (kind: PaneKind) => {
    const Pane = PANES[kind].component;
    return <Pane {...props} />;
  };

  if (mode === "sheet") {
    const kind = currentPane(scope)!;
    const placement: PanePlacement = { mode: "sheet", onBack: () => panes.setAway(scope, true) };
    return (
      <Sheet open onOpenChange={(open) => !open && panes.setAway(scope, true)}>
        <SheetPopup data-drawer="right" side="right" showCloseButton={false} className="h-dvh w-full max-w-none rounded-none border-0 bg-background pt-safe pb-safe">
          <SheetTitle className="sr-only">{PANES[kind].title}</SheetTitle>
          <PanePlacementContext value={placement}>{pane(kind)}</PanePlacementContext>
        </SheetPopup>
      </Sheet>
    );
  }

  // A maximized column stays where it is, so nothing in it starts over, and covers the rest from there.
  if (mode === "overlay") {
    const at = layout.maximized ? columnOf(layout, layout.maximized) : layout.lastColumn;
    return (
      <>
        {!layout.maximized && <div aria-hidden className="absolute inset-0 z-20" onPointerDown={() => panes.setAway(scope, true)} />}
        <div
          className={cn(
            "absolute inset-y-0 right-0 z-30 flex flex-col bg-background",
            layout.maximized ? "left-0" : "w-[min(480px,70%)] border-divider border-l shadow-panel",
          )}
        >
          <WorkbenchColumn scope={scope} mode="overlay" layout={layout} index={at} canSplit={false} status={status} pane={pane} />
        </div>
      </>
    );
  }

  return <Columns scope={scope} layout={layout} width={width} status={status} pane={pane} />;
}

/**
 * The docked columns, each with the line to drag on its left. A drag moves
 * the columns' widths in the DOM, the chat giving or taking the room as it
 * flows; the layout keeps the widths once, when the drag ends.
 */
function Columns(p: { scope: string; layout: PaneLayout; width: number; status?: SessionStatus; pane: (kind: PaneKind) => ReactNode }) {
  const widths = columnWidths(p.layout.columns, p.width);
  const room = columnRoom(widths.length, p.width);
  const boxes = useRef<(HTMLDivElement | null)[]>([]);
  const canSplit = p.layout.columns.length === 2 || docks(2, p.width);
  return p.layout.columns.map((column, i) => (
    <div key={column.id} className="flex shrink-0">
      {/* Dragging it left widens the column, from the chat's room and then the column to its left. */}
      <ResizeHandle
        orientation="vertical"
        label="调整窗格列宽"
        onDrag={(offset) => dragColumn(widths, i, offset, room).forEach((w, j) => (boxes.current[j]!.style.width = `${w}px`))}
        onCommit={(offset) => panes.resizeColumns(p.scope, dragColumn(widths, i, offset, room))}
      />
      <div
        ref={(el) => {
          boxes.current[i] = el;
        }}
        className="flex min-h-0 flex-col"
        style={{ width: widths[i] }}
      >
        <WorkbenchColumn scope={p.scope} mode="columns" layout={p.layout} index={i} canSplit={canSplit} status={p.status} pane={p.pane} />
      </div>
    </div>
  ));
}

/** Window widths at which the panes fold the sidebar away while they show: a laptop's. */
const FOLD_FROM = 1024;
const FOLD_TO = 1360;
/** The scopes whose panes show beside or over their chat now. */
const showing = new Set<string>();
/** Whether the sidebar is folded for the panes rather than by the person, who unfolding it takes it back. */
let folded = false;
let unfold: ReturnType<typeof setTimeout> | undefined;

/**
 * On a laptop, the panes coming fold the open sidebar away, so the chat and
 * the panes both have room; the sidebar comes back when the last panes go,
 * unless the person opened or closed it meanwhile. The folding is for now
 * only: the sidebar's kept preference stays as it was.
 */
function useFoldedSidebar(scope: string, on: boolean) {
  const sidebar = useSidebar();
  // Read when the panes come and go, not followed: folding the sidebar must not start it over.
  const now = useRef(sidebar);
  now.current = sidebar;
  useEffect(() => {
    if (sidebar.open) folded = false;
  }, [sidebar.open]);
  useEffect(() => {
    if (!on || now.current.isMobile) return;
    showing.add(scope);
    clearTimeout(unfold);
    const laptop = window.innerWidth >= FOLD_FROM && window.innerWidth <= FOLD_TO;
    if (now.current.open && laptop) {
      folded = true;
      now.current.setOpen(false, false);
    }
    return () => {
      showing.delete(scope);
      // Another conversation's panes may show at once (a switch of conversation): wait for them before unfolding.
      unfold = setTimeout(() => {
        if (showing.size > 0 || !folded) return;
        folded = false;
        now.current.setOpen(true, false);
      }, 300);
    };
  }, [on, scope]);
}
