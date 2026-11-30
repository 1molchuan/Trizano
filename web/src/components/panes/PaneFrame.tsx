import { ChevronLeftIcon, Columns2Icon, Maximize2Icon, Minimize2Icon, XIcon, type LucideIcon } from "lucide-react";
import { createContext, use, type ComponentProps, type ReactNode } from "react";

import { PANES } from "~/components/panes/registry";
import { StatusPill, type SessionStatus } from "~/components/SessionBits";
import { Button } from "~/components/ui/button";
import { ContextMenu, ContextMenuItem, ContextMenuPopup, ContextMenuSeparator, ContextMenuTrigger } from "~/components/ui/context-menu";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import { SidebarTrigger, useSidebar } from "~/components/ui/sidebar";
import { isMacDesktop, onDesktopDragMouseDown } from "~/lib/desktop";
import { BINDINGS } from "~/lib/keybindings";
import { cn } from "~/lib/utils";
import { canMoveToOtherColumn, panes, useLayout, type PaneKind } from "~/state/panes";

const sidebarToggleKeys = BINDINGS.find((b) => b.command === "sidebar.toggle")!.keys;

/**
 * Where PaneArea shows a pane: in columns beside the chat or in one column
 * over it, at the top of its column (so at the window's) or under another;
 * or alone in a sheet with a way back.
 */
export type PanePlacement =
  | { mode: "columns" | "overlay"; topmost: boolean; status?: SessionStatus }
  | { mode: "sheet"; onBack: () => void };

export const PanePlacementContext = createContext<PanePlacement>({ mode: "columns", topmost: true });

/** A 28px icon button for pane headers and toolbars. */
export function PaneButton({
  icon: Icon,
  label,
  className,
  ...props
}: { icon: LucideIcon; label: string } & ComponentProps<typeof Button>) {
  return (
    <Hint label={label} side="bottom">
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={label}
        className={cn("size-7 shrink-0 rounded-lg text-subtle hover:bg-accent hover:text-foreground sm:size-7 [&_svg]:size-4", className)}
        {...props}
      >
        <Icon />
      </Button>
    </Hint>
  );
}

/**
 * The shell every pane draws: a header level with the chat's, with the title
 * or tabs, the pane's own actions, maximize and close; then an optional
 * toolbar row and the content, flat on the page.
 */
export function PaneFrame(p: {
  scope: string;
  kind: PaneKind;
  title?: ReactNode;
  tabs?: ReactNode;
  actions?: ReactNode;
  toolbar?: ReactNode;
  children: ReactNode;
}) {
  const layout = useLayout(p.scope);
  const placement = use(PanePlacementContext);
  const { open: sidebarOpen, isMobile } = useSidebar();
  const maximized = layout.maximized === p.kind;
  const sidebarAway = isMobile || !sidebarOpen;
  // At the window's top the header is title bar on a Mac too; maximized with the sidebar away, it starts past the traffic lights.
  const titleBar = isMacDesktop() && placement.mode !== "sheet" && (placement.topmost || maximized);
  const toggleMaximized = () => panes.maximize(p.scope, maximized ? null : p.kind);
  // A sheet shows one pane: closing it goes back to the chat, not on to the next.
  const close = () => {
    panes.close(p.scope, p.kind);
    if (placement.mode === "sheet") placement.onBack();
  };
  const title = PANES[p.kind].title;

  return (
    <section aria-label={title} data-pane={p.kind} className="flex min-h-0 min-w-0 flex-1 flex-col bg-background">
      <ContextMenu>
        <ContextMenuTrigger
          render={
            <header
              data-tauri-drag-region={titleBar ? "" : undefined}
              onMouseDown={titleBar ? onDesktopDragMouseDown : undefined}
              onDoubleClick={(e) => {
                if (placement.mode !== "sheet" && !(e.target as Element).closest("button, input")) toggleMaximized();
              }}
              className={cn(
                "hairline-b flex h-(--pane-header-height) shrink-0 items-center gap-1 border-divider border-b ps-3 pe-2",
                titleBar && maximized && sidebarAway && "ps-[78px]",
              )}
            />
          }
        >
          {placement.mode === "sheet" && <PaneButton icon={ChevronLeftIcon} label="返回" className="-ms-1.5" onClick={placement.onBack} />}
          {placement.mode !== "sheet" && maximized && sidebarAway && (
            <Hint
              label={
                <span className="flex items-center gap-2">
                  展开侧边栏 <Kbd keys={sidebarToggleKeys} />
                </span>
              }
              side="bottom"
            >
              <SidebarTrigger className="-ms-1 size-7 shrink-0 text-muted-foreground hover:text-foreground" />
            </Hint>
          )}
          {/* Whatever a pane puts here gives way before its actions do. */}
          {p.tabs ? (
            <div className="flex min-w-0 flex-1 items-center overflow-hidden">{p.tabs}</div>
          ) : (
            <h2 className="min-w-0 flex-1 truncate font-medium text-[15px]">{p.title ?? title}</h2>
          )}
          <div className="ms-auto flex min-w-0 items-center gap-1">
            {placement.mode !== "sheet" && maximized && placement.status && (
              <Hint label="返回对话" side="bottom">
                <button
                  type="button"
                  onClick={() => panes.maximize(p.scope, null)}
                  className="me-1 inline-flex h-7 shrink-0 cursor-pointer items-center rounded-md px-1.5 outline-none transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
                >
                  <StatusPill status={placement.status} />
                </button>
              </Hint>
            )}
            {/* In a narrow column a pane's own actions give way too, so maximize and close stay in reach. */}
            {p.actions && <div className="flex min-w-0 items-center justify-end gap-1 overflow-x-clip">{p.actions}</div>}
            {placement.mode !== "sheet" && (
              <PaneButton
                icon={maximized ? Minimize2Icon : Maximize2Icon}
                label={maximized ? "还原" : "最大化"}
                onClick={toggleMaximized}
              />
            )}
            <PaneButton icon={XIcon} label="关闭窗格" onClick={close} />
          </div>
        </ContextMenuTrigger>
        <ContextMenuPopup>
          {placement.mode === "columns" && (
            <ContextMenuItem
              disabled={maximized || !canMoveToOtherColumn(layout, p.kind)}
              onClick={() => panes.moveToOtherColumn(p.scope, p.kind)}
            >
              <Columns2Icon />
              移到另一列
            </ContextMenuItem>
          )}
          {placement.mode !== "sheet" && (
            <ContextMenuItem onClick={toggleMaximized}>
              {maximized ? <Minimize2Icon /> : <Maximize2Icon />}
              {maximized ? "还原" : "最大化"}
            </ContextMenuItem>
          )}
          <ContextMenuSeparator />
          <ContextMenuItem onClick={close}>
            <XIcon />
            关闭窗格
          </ContextMenuItem>
        </ContextMenuPopup>
      </ContextMenu>
      {p.toolbar}
      <div className="relative min-h-0 flex-1">{p.children}</div>
    </section>
  );
}
