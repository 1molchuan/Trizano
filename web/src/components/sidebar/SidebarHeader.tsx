import { Link } from "@tanstack/react-router";

import { Hint } from "~/components/ui/hint";
import { SidebarHeader as SidebarHeaderSlot, SidebarTrigger } from "~/components/ui/sidebar";
import { isMacDesktop, onDesktopDragMouseDown } from "~/lib/desktop";
import { cn } from "~/lib/utils";

export function SidebarHeader() {
  const macDesktop = isMacDesktop();
  return (
    <SidebarHeaderSlot
      data-tauri-drag-region={macDesktop ? "" : undefined}
      onMouseDown={macDesktop ? onDesktopDragMouseDown : undefined}
      className={cn(
        "h-(--workspace-topbar-height) shrink-0 flex-row items-center justify-between gap-2 px-3 py-0",
        macDesktop && "ps-[78px]",
      )}
    >
      <Link
        to="/"
        className="flex min-w-0 items-center gap-2 rounded-lg px-1 py-1 outline-none transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring"
      >
        <img src="/favicon.svg" alt="" className="size-5 shrink-0" />
        <span className="truncate font-semibold text-[15px] tracking-tight text-sidebar-foreground">1molchuan</span>
        <span className="rounded border border-sidebar-border bg-card/80 px-1.5 py-0.5 font-mono font-medium text-[9px] text-sidebar-muted-foreground tracking-wider">
          CODE
        </span>
      </Link>
      <Hint label="收起侧边栏 (⌘B)" side="bottom">
        <SidebarTrigger className="size-7 text-sidebar-muted-foreground hover:text-sidebar-foreground" />
      </Hint>
    </SidebarHeaderSlot>
  );
}
