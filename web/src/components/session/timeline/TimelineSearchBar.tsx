import { ChevronDownIcon, ChevronUpIcon, SearchIcon, XIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import type { Item } from "@molchuan/proto/node/v1/item";

import { Button } from "~/components/ui/button";

function searchableText(it: Item): string {
  switch (it.body.case) {
    case "user":
      return it.body.value.text;
    case "text":
      return it.body.value.text;
    case "reasoning":
      return it.body.value.text;
    case "tool": {
      const sub = it.body.value.detail.case === "subagent" ? it.body.value.detail.value : undefined;
      return `${it.body.value.title} ${it.body.value.name} ${it.body.value.output} ${sub ? `${sub.subagentType} ${sub.prompt} ${sub.progress}` : ""}`;
    }
    case "notice":
      return it.body.value.text;
    case "prompt":
      return `${it.body.value.title} ${it.body.value.body}`;
    default:
      return "";
  }
}

export function TimelineSearchBar({
  open,
  items,
  onClose,
  onSelectMatch,
}: {
  open: boolean;
  items: Item[] | undefined;
  onClose: () => void;
  onSelectMatch: (itemId: string) => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const [query, setQuery] = useState("");
  const [idx, setIdx] = useState(0);

  const matches = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q || !items) return [];
    const ids: string[] = [];
    for (const it of items) {
      if (searchableText(it).toLowerCase().includes(q)) ids.push(it.id);
    }
    return ids;
  }, [items, query]);

  useEffect(() => {
    if (open) {
      requestAnimationFrame(() => {
        inputRef.current?.focus();
        inputRef.current?.select();
      });
    }
  }, [open]);

  useEffect(() => {
    setIdx(0);
    if (open && matches.length > 0) {
      onSelectMatch(matches[0]!);
    }
  }, [query, open]);

  if (!open) return null;

  const step = (delta: number) => {
    if (matches.length === 0) return;
    const next = (idx + delta + matches.length) % matches.length;
    setIdx(next);
    onSelectMatch(matches[next]!);
  };

  return (
    <div
      role="search"
      aria-label="会话内搜索"
      className="absolute top-2 right-4 z-30 flex w-72 max-w-[calc(100%-2rem)] items-center gap-1 rounded-xl border border-border bg-card/95 px-2.5 py-1.5 shadow-panel backdrop-blur-md"
    >
      <SearchIcon className="size-3.5 shrink-0 text-muted-foreground" />
      <input
        ref={inputRef}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === "Enter") {
            e.preventDefault();
            step(e.shiftKey ? -1 : 1);
          } else if (e.key === "Escape") {
            e.preventDefault();
            onClose();
          }
        }}
        placeholder="在当前会话中查找…"
        className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-placeholder"
      />
      {query && (
        <span className="shrink-0 text-[11px] text-muted-foreground tabular-nums">
          {matches.length === 0 ? "0/0" : `${idx + 1}/${matches.length}`}
        </span>
      )}
      <Button type="button" variant="ghost" size="icon-xs" disabled={matches.length === 0} aria-label="上一处" onClick={() => step(-1)}>
        <ChevronUpIcon className="size-3.5" />
      </Button>
      <Button type="button" variant="ghost" size="icon-xs" disabled={matches.length === 0} aria-label="下一处" onClick={() => step(1)}>
        <ChevronDownIcon className="size-3.5" />
      </Button>
      <Button type="button" variant="ghost" size="icon-xs" aria-label="关闭搜索" onClick={onClose}>
        <XIcon className="size-3.5" />
      </Button>
    </div>
  );
}
