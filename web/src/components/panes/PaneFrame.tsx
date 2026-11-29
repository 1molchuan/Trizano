import { ChevronLeftIcon, Columns2Icon, Maximize2Icon, Minimize2Icon, XIcon, type LucideIcon } from "lucide-react";
import { createContext, use, type ComponentProps, type ReactNode } from "react";

import { PANES } from "~/components/panes/registry";
import { Button } from "~/components/ui/button";
import { ContextMenu, ContextMenuItem, ContextMenuPopup, ContextMenuSeparator, ContextMenuTrigger } from "~/components/ui/context-menu";
import { Hint } from "~/components/ui/hint";
import { cn } from "~/lib/utils";
import { canMoveToOtherColumn, panes, useLayout, type PaneKind } from "~/state/panes";

/** Where PaneArea shows a pane: in columns beside the chat, in one column over it, or alone in a sheet with a way back. */
export type PanePlacement = { mode: "columns" | "overlay" } | { mode: "sheet"; onBack: () => void };

export const PanePlacementContext = createContext<PanePlacement>({ mode: "columns" });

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
 * The shell every pane draws: a 44px header with the title or tabs, the
 * pane's own actions, maximize and close; then an optional toolbar row and
 * the content, flat on the page.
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
  const maximized = layout.maximized === p.kind;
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
              onDoubleClick={(e) => {
                if (placement.mode !== "sheet" && !(e.target as Element).closest("button, input")) toggleMaximized();
              }}
              className="flex h-(--pane-header-height) shrink-0 items-center gap-1 border-divider border-b ps-3 pe-2"
            />
          }
        >
          {placement.mode === "sheet" && <PaneButton icon={ChevronLeftIcon} label="返回" className="-ms-1.5" onClick={placement.onBack} />}
          {/* Whatever a pane puts here gives way before its actions do. */}
          {p.tabs ? (
            <div className="flex min-w-0 flex-1 items-center overflow-hidden">{p.tabs}</div>
          ) : (
            <h2 className="min-w-0 flex-1 truncate font-medium text-[15px]">{p.title ?? title}</h2>
          )}
          <div className="ms-auto flex min-w-0 items-center gap-1">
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
