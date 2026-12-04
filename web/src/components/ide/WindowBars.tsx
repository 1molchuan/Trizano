// The IDE window's title bar and status bar.

import { useNavigate } from "@tanstack/react-router";
import { ArrowUpRightIcon } from "lucide-react";
import type { ReactNode } from "react";

import { agentsTarget, lastAgentsPage, type IdePlace } from "~/components/ide/route";
import { isMacDesktop, onDesktopDragMouseDown } from "~/lib/desktop";
import { cn } from "~/lib/utils";
import { useAppStore } from "~/state/store";

/**
 * The window's top row: the project, the window's own buttons, and the way
 * back to the Agents window. On a Mac's desktop app it is the title bar too.
 */
export function TitleBar({ place, children, actions }: { place: IdePlace | undefined; children: ReactNode; actions?: ReactNode }) {
  const navigate = useNavigate();
  const titleBar = isMacDesktop();
  return (
    <header
      data-tauri-drag-region={titleBar ? "" : undefined}
      onMouseDown={titleBar ? onDesktopDragMouseDown : undefined}
      className={cn("flex h-9 shrink-0 items-center gap-1 border-divider border-b bg-sidebar px-2", titleBar && "ps-[78px]")}
    >
      <img src="/favicon.svg" alt="" className="mx-1 size-4 shrink-0" />
      {children}
      <div className="flex-1" />
      {actions}
      <button
        type="button"
        onClick={() => void navigate({ href: agentsTarget(place, lastAgentsPage()) })}
        className="ms-1 inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-full bg-primary px-2.5 font-medium text-primary-foreground text-xs outline-none transition-opacity hover:opacity-90 focus-visible:ring-2 focus-visible:ring-ring"
      >
        Agents 窗口
        <ArrowUpRightIcon className="size-3.5" />
      </button>
    </header>
  );
}

/** The window's bottom row; the workbench fills it with what the open project has to say. */
export function StatusBar({ children }: { children?: ReactNode }) {
  const stream = useAppStore((s) => s.stream);
  return (
    <footer className="flex h-6 shrink-0 items-center gap-0.5 border-divider border-t bg-sidebar px-1.5 text-[12px] text-muted-foreground">
      {children ?? (
        <span className="flex items-center gap-1.5 px-1.5">
          <span className={cn("size-1.5 rounded-full", stream === "live" ? "bg-success" : "bg-warning")} />
          {stream === "live" ? "已连接" : "正在连接…"}
        </span>
      )}
    </footer>
  );
}
