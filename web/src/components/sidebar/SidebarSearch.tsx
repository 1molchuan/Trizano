import { SearchIcon } from "lucide-react";
import { useEffect, useRef } from "react";

import { Kbd } from "~/components/ui/kbd";

/** Filters the sidebar's sessions by title; "/" anywhere outside a text field focuses it. */
export function SidebarSearch({ value, onChange }: { value: string; onChange: (value: string) => void }) {
  const input = useRef<HTMLInputElement>(null);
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
    <label className="mx-2 mb-1 flex h-8 shrink-0 cursor-text items-center gap-2 rounded-md px-2 text-sidebar-muted-foreground text-sm focus-within:ring-1 focus-within:ring-ring/70 focus-within:ring-inset hover:bg-sidebar-accent">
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
  );
}

function typing(target: EventTarget | null): boolean {
  return target instanceof HTMLElement && (target.isContentEditable || ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName));
}
