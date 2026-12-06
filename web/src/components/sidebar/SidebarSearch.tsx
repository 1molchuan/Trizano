import { SearchIcon, SlidersHorizontalIcon, XIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import { Hint } from "~/components/ui/hint";
import {
  Menu,
  MenuGroup,
  MenuGroupLabel,
  MenuItem,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuTrigger,
} from "~/components/ui/menu";
import { useSidebar } from "~/components/ui/sidebar";
import { modalOpen } from "~/lib/keybindings";
import { setSetting, useSetting } from "~/lib/settings";
import { cn, isComposing } from "~/lib/utils";
import { useAppStore } from "~/state/store";

import type { SessionSort } from "./model";
import { folderKey, sidebarView, useSidebarView } from "./view";

/**
 * Compact "会话" section header with inline Search toggle and View dropdown;
 * folding every folder and marking everything read are in the dropdown.
 * Pressing "/" anywhere outside a text field opens and focuses the search bar.
 */
export function SidebarSearch({
  value,
  onChange,
  activityCount = 0,
  completedCount = 0,
  onMarkAllRead,
}: {
  value: string;
  onChange: (value: string) => void;
  activityCount?: number;
  completedCount?: number;
  onMarkAllRead?: () => void;
}) {
  const input = useRef<HTMLInputElement>(null);
  const root = useRef<HTMLDivElement>(null);
  const [searchOpen, setSearchOpen] = useState(value !== "");
  const activityOnly = useSidebarView((s) => s.activityOnly);
  const sessionSort = useSetting("sessionSort");
  const hideChildSessions = useSetting("hideChildSessions");
  const folded = useSidebarView((s) => s.folded);
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const folders = useMemo(
    () => nodeOrder.flatMap((id) => Object.keys(nodes[id]!.workspaces).map((ws) => folderKey(id, ws))),
    [nodes, nodeOrder],
  );
  const allFolded = folders.length > 0 && folders.every((k) => folded[k]);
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
          <Menu>
            <Hint label="视图">
              <MenuTrigger
                aria-label="视图"
                className={cn(
                  "relative flex size-6.5 cursor-pointer items-center justify-center rounded-md outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-sidebar-accent",
                  activityOnly
                    ? "bg-sidebar-selected text-sidebar-foreground"
                    : "text-sidebar-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground",
                )}
              >
                <SlidersHorizontalIcon className="size-3.5" />
                {(activityOnly || hideChildSessions) && <span className="absolute top-0.5 right-0.5 size-1.5 rounded-full bg-clay" />}
              </MenuTrigger>
            </Hint>
            <MenuPopup align="end" className="w-48">
              <MenuGroup>
                <MenuGroupLabel>筛选</MenuGroupLabel>
                <MenuRadioGroup
                  value={activityOnly ? "activity" : "all"}
                  onValueChange={(v) => sidebarView.setActivityOnly(v === "activity")}
                >
                  <MenuRadioItem value="all" closeOnClick>
                    全部会话
                  </MenuRadioItem>
                  <MenuRadioItem value="activity" closeOnClick>
                    <span className="flex w-full items-center justify-between gap-2">
                      <span>活跃与待处理</span>
                      {activityCount > 0 && (
                        <span className="rounded-full bg-clay/15 px-1.5 font-medium text-[11px] text-clay tabular-nums">
                          {activityCount}
                        </span>
                      )}
                    </span>
                  </MenuRadioItem>
                </MenuRadioGroup>
              </MenuGroup>
              <MenuSeparator />
              <MenuGroup>
                <MenuGroupLabel>排序</MenuGroupLabel>
                <MenuRadioGroup
                  value={sessionSort}
                  onValueChange={(v) => setSetting("sessionSort", v as SessionSort)}
                >
                  <MenuRadioItem value="activity" closeOnClick>
                    最近活跃
                  </MenuRadioItem>
                  <MenuRadioItem value="created" closeOnClick>
                    创建时间
                  </MenuRadioItem>
                </MenuRadioGroup>
              </MenuGroup>
              <MenuSeparator />
              <MenuGroup>
                <MenuGroupLabel>子会话</MenuGroupLabel>
                <MenuRadioGroup
                  value={hideChildSessions ? "hide" : "show"}
                  onValueChange={(v) => setSetting("hideChildSessions", v === "hide")}
                >
                  <MenuRadioItem value="show" closeOnClick>
                    显示子会话
                  </MenuRadioItem>
                  <MenuRadioItem value="hide" closeOnClick>
                    隐藏子会话
                  </MenuRadioItem>
                </MenuRadioGroup>
              </MenuGroup>
              <MenuSeparator />
              <MenuItem onClick={() => sidebarView.setAllFolded(folders, !allFolded)}>{allFolded ? "全部展开" : "全部收起"}</MenuItem>
              {completedCount > 0 && onMarkAllRead && (
                <MenuItem onClick={onMarkAllRead}>
                  <span className="flex w-full items-center justify-between gap-2">
                    <span>全部标为已读</span>
                    <span className="text-muted-foreground text-xs tabular-nums">{completedCount}</span>
                  </span>
                </MenuItem>
              )}
            </MenuPopup>
          </Menu>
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
