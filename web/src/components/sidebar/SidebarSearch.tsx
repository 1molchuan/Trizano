import { ActivityIcon, CircleDotIcon, SearchIcon } from "lucide-react";
import { useEffect, useRef } from "react";

import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import { cn } from "~/lib/utils";

import { sidebarView, useSidebarView } from "./view";

/** Filters the sidebar's sessions by title; "/" anywhere outside a text field focuses it. */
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
  const activityOnly = useSidebarView((s) => s.activityOnly);
  const treeStyle = useSidebarView((s) => s.treeStyle);

  useEffect(() => {
    const focus = (e: KeyboardEvent) => {
      if (e.key !== "/" || e.ctrlKey || e.metaKey || e.altKey || typing(e.target)) return;
      e.preventDefault();
      input.current?.focus();
    };
    window.addEventListener("keydown", focus);
    return () => window.removeEventListener("keydown", focus);
  }, []);

  return (
    <div className="mx-2 mb-1 flex shrink-0 items-center gap-1">
      <label className="flex h-8 min-w-0 flex-1 cursor-text items-center gap-2 rounded-md px-2 text-sidebar-muted-foreground text-sm focus-within:ring-1 focus-within:ring-ring/70 focus-within:ring-inset hover:bg-sidebar-accent">
        <SearchIcon className="size-4 shrink-0" />
        <input
          ref={input}
          type="search"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key !== "Escape") return;
            onChange("");
            e.currentTarget.blur();
          }}
          placeholder="搜索会话"
          aria-label="搜索会话"
          className="min-w-0 flex-1 bg-transparent text-sidebar-foreground outline-none placeholder:text-sidebar-muted-foreground [&::-webkit-search-cancel-button]:hidden"
        />
        {value === "" && <Kbd className="bg-transparent pointer-coarse:hidden">/</Kbd>}
      </label>
      <Hint label={activityOnly ? "返回全部会话" : "仅看活跃与待处理（Activity）"}>
        <button
          type="button"
          aria-pressed={activityOnly}
          aria-label="切换活跃会话视图"
          onClick={() => sidebarView.toggleActivity()}
          className={cn(
            "relative flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-md transition-colors",
            activityOnly
              ? "bg-sidebar-selected text-sidebar-foreground ring-1 ring-sidebar-border/80 ring-inset"
              : "text-sidebar-muted-foreground hover:bg-sidebar-accent hover:text-sidebar-foreground",
          )}
        >
          <ActivityIcon className="size-4" />
          {activityCount > 0 && (
            <span className="absolute top-1 right-1 flex size-3.5 items-center justify-center rounded-full bg-primary font-medium text-[9px] text-primary-foreground tabular-nums">
              {activityCount > 9 ? "9+" : activityCount}
            </span>
          )}
        </button>
      </Hint>
      {hasTree && !activityOnly && (
        <Hint label={treeStyle === "summary" ? "子会话折叠样式：摘要行（点击切换状态环）" : "子会话折叠样式：图标状态环（点击切换摘要行）"}>
          <button
            type="button"
            aria-label="切换子会话折叠样式"
            onClick={() => sidebarView.toggleTreeStyle()}
            className="flex size-8 shrink-0 cursor-pointer items-center justify-center rounded-md text-sidebar-muted-foreground transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground"
          >
            <CircleDotIcon className={cn("size-3.5", treeStyle === "ring" && "text-primary")} />
          </button>
        </Hint>
      )}
    </div>
  );
}

function typing(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName));
}
