import { ActivityIcon, CircleDotIcon, SearchIcon, XIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { Hint } from "~/components/ui/hint";
import { useSidebar } from "~/components/ui/sidebar";
import { modalOpen } from "~/lib/keybindings";
import { cn, isComposing } from "~/lib/utils";

import { sidebarView, useSidebarView } from "./view";

/**
 * CodexHost-style compact "会话" section header with inline Search / Activity / Tree-style toggles.
 * Pressing "/" anywhere outside a text field opens and focuses the search bar.
 */
export function SidebarSearch({
  value,
  onChange,
  activityCount = 0,
  hasTree = false,
}: {
  value: string;
  onChange: (value: string) => void;
  activityCount?: number;
  hasTree?: boolean;
}) {
  const input = useRef<HTMLInputElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const [searchOpen, setSearchOpen] = useState(value !== "");
  const activityOnly = useSidebarView((s) => s.activityOnly);
  const treeStyle = useSidebarView((s) => s.treeStyle);
  const { state, isMobile } = useSidebar();
  // Collapsed on a desktop, the sidebar is still mounted, out of view.
  const collapsed = useRef(false);
  collapsed.current = !isMobile && state === "collapsed";

  const openAndFocus = () => {
    setSearchOpen(true);
    requestAnimationFrame(() => input.current?.focus());
  };

  useEffect(() => {
    const focus = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey || isComposing(e) || typing(e.target)) return;
      if (collapsed.current || modalOpen(root.current)) return;
      e.preventDefault();
      openAndFocus();
    };
    window.addEventListener("keydown", focus);
    return () => window.removeEventListener("keydown", focus);
  }, []);

  const showingInput = searchOpen || value !== "";

  return (
    <div ref={root} className="mx-2 mt-2 mb-1 flex shrink-0 flex-col gap-1.5">
      <div className="flex h-7 items-center gap-1 px-(--sidebar-row-content-inset)">
        <span className="font-medium text-xs text-sidebar-muted-foreground">
          {activityOnly ? "活跃与待处理" : "会话"}
        </span>
        <div className="ms-auto flex items-center gap-0.5">
          <Hint label="搜索会话 (/)">
            <button
              type="button"
              aria-pressed={showingInput}
              aria-label="搜索会话"
              onClick={() => {
                if (showingInput && value === "") setSearchOpen(false);
                else openAndFocus();
              }}
              className={cn(
                "flex size-6.5 cursor-pointer items-center justify-center rounded-md transition-colors",
                showingInput
                  ? "bg-sidebar-selected text-sidebar-foreground"
                  : "text-sidebar-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground",
              )}
            >
              <SearchIcon className="size-3.5" />
            </button>
          </Hint>
          <Hint label={activityOnly ? "返回全部会话" : "仅看活跃与待处理（Activity）"}>
            <button
              type="button"
              aria-pressed={activityOnly}
              aria-label="切换活跃会话视图"
              onClick={() => sidebarView.toggleActivity()}
              className={cn(
                "relative flex size-6.5 cursor-pointer items-center justify-center rounded-md transition-colors",
                activityOnly
                  ? "bg-sidebar-selected text-sidebar-foreground"
                  : "text-sidebar-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground",
              )}
            >
              <ActivityIcon className="size-3.5" />
              {activityCount > 0 && (
                <span className="absolute -top-0.5 -right-0.5 flex size-3.5 items-center justify-center rounded-full bg-clay font-semibold text-[9px] text-white tabular-nums">
                  {activityCount > 9 ? "9+" : activityCount}
                </span>
              )}
            </button>
          </Hint>
          {hasTree && !activityOnly && (
            <Hint label={treeStyle === "summary" ? "子会话折叠：摘要行（点击切换状态环）" : "子会话折叠：状态环（点击切换摘要行）"}>
              <button
                type="button"
                aria-label="切换子会话折叠样式"
                onClick={() => sidebarView.toggleTreeStyle()}
                className="flex size-6.5 cursor-pointer items-center justify-center rounded-md text-sidebar-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground"
              >
                <CircleDotIcon className={cn("size-3.5", treeStyle === "ring" && "text-clay")} />
              </button>
            </Hint>
          )}
        </div>
      </div>
      {showingInput && (
        <label className="flex h-8 min-w-0 cursor-text items-center gap-1.5 rounded-lg border border-sidebar-border bg-background/70 px-2.5 text-sidebar-muted-foreground text-xs transition-colors focus-within:border-ring/60 focus-within:bg-background focus-within:ring-1 focus-within:ring-ring/35">
          <SearchIcon className="size-3.5 shrink-0" />
          <input
            ref={input}
            type="search"
            value={value}
            onChange={(e) => onChange(e.target.value)}
            onKeyDown={(e) => {
              if (e.key !== "Escape" || isComposing(e.nativeEvent)) return;
              // Clears the search only; on a phone the sidebar's sheet would close on it too.
              e.stopPropagation();
              onChange("");
              setSearchOpen(false);
              e.currentTarget.blur();
            }}
            placeholder="筛选会话标题…"
            aria-label="搜索会话"
            className="min-w-0 flex-1 bg-transparent text-sidebar-foreground text-xs outline-none placeholder:text-sidebar-muted-foreground [&::-webkit-search-cancel-button]:hidden"
          />
          <button
            type="button"
            aria-label="关闭搜索"
            onClick={() => {
              onChange("");
              setSearchOpen(false);
            }}
            className="flex size-4 shrink-0 cursor-pointer items-center justify-center rounded text-sidebar-muted-foreground hover:text-sidebar-foreground"
          >
            <XIcon className="size-3" />
          </button>
        </label>
      )}
    </div>
  );
}

function typing(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName));
}
