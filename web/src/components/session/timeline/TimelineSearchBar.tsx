import { Code, ConnectError } from "@connectrpc/connect";
import { ChevronDownIcon, ChevronUpIcon, SearchIcon, XIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import type { Item } from "@trizano/proto/node/v1/item";

import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { useSetting } from "~/lib/settings";
import { isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { useOverlay } from "~/state/overlay";
import { useChatFocused } from "~/components/session/chatFocus";

/** Debounces remote SearchItems RPCs by 200ms so fast typing does not flood the node while keeping full-output hits responsive. */
export const SEARCH_DEBOUNCE_MS = 200;

const EMPTY_ITEMS: Item[] = [];
const EMPTY_IDS: string[] = [];

function searchableText(it: Item): string {
  switch (it.body.case) {
    case "user":
      return it.body.value.text;
    case "text":
      return it.body.value.text;
    case "reasoning":
      return it.body.value.text;
    case "tool": {
      const t = it.body.value;
      const sh = t.detail.case === "shell" ? t.detail.value.command : "";
      const sub = t.detail.case === "subagent" ? t.detail.value : undefined;
      return `${t.title} ${t.name} ${t.output} ${t.outputTail} ${sh} ${sub ? `${sub.subagentType} ${sub.prompt} ${sub.progress}` : ""}`;
    }
    case "notice":
      return it.body.value.text;
    case "prompt":
      return `${it.body.value.title} ${it.body.value.body}`;
    case "discussion":
      return `${it.body.value.participantName} ${it.body.value.stance} ${it.body.value.text}`;
    default:
      return "";
  }
}

/**
 * The items holding the query, in timeline order. Thoughts the timeline leaves out are not searched: a match
 * there could not be shown. A subagent's own thoughts stay, as its card shows them.
 */
export function searchMatches(items: Item[], query: string, showReasoning: boolean): string[] {
  const q = query.trim().toLowerCase();
  if (!q) return [];
  const ids: string[] = [];
  for (const it of items) {
    if (!showReasoning && !it.parentToolId && it.body.case === "reasoning") continue;
    if (searchableText(it).toLowerCase().includes(q)) ids.push(it.id);
  }
  return ids;
}

export interface MergedSearch {
  /** Earlier unloaded hits followed by loaded hits, in full-timeline order. */
  all: string[];
  /** Loaded item ids matching locally or on the node, in timeline order. */
  matches: string[];
  /** Node-reported matching item ids in earlier unloaded turns, in timeline order. */
  earlierIds: string[];
}

/** Merges local matches and node SearchItems ids into full-timeline order (unloaded earlier turns first). */
export function mergeSearchMatches(items: Item[], localIds: string[], remoteIds: string[], earlier = 0): MergedSearch {
  const loaded = new Set(items.map((it) => it.id));
  const matched = new Set(localIds);
  const earlierIds: string[] = [];
  for (const id of remoteIds) {
    if (loaded.has(id)) matched.add(id);
    else if (earlier > 0) earlierIds.push(id);
  }
  const matches = items.filter((it) => matched.has(it.id)).map((it) => it.id);
  return { all: [...earlierIds, ...matches], matches, earlierIds };
}

export interface SearchStep {
  id: string;
  index: number;
  /** True when the target lives in an earlier unloaded turn and requires loading earlier turns first. */
  needsLoad: boolean;
}

/** Computes the next/prev target across all matches (earlier unloaded turns + loaded timeline). */
export function stepSearch(merged: MergedSearch, idx: number, delta: number): SearchStep | undefined {
  const total = merged.all.length;
  if (total === 0) return undefined;
  const index = idx < 0 ? (delta > 0 ? 0 : total - 1) : (idx + delta + total) % total;
  return { id: merged.all[index]!, index, needsLoad: index < merged.earlierIds.length };
}

/** The selected match's place among the matches; once it is gone, the place it had, kept within them. -1 for none. */
export function matchIndex(matches: string[], selected: { id: string; at: number } | undefined): number {
  if (!selected || matches.length === 0) return -1;
  const at = matches.indexOf(selected.id);
  return at >= 0 ? at : Math.min(selected.at, matches.length - 1);
}

export function TimelineSearchBar({
  open,
  nodeId,
  sessionName,
  items,
  earlier = 0,
  onLoadEarlier,
  paneId,
  onClose,
  onSelectMatch,
}: {
  open: boolean;
  nodeId: string;
  sessionName: string;
  items: Item[] | undefined;
  earlier?: number;
  onLoadEarlier?: () => Promise<unknown>;
  paneId?: string;
  onClose: () => void;
  onSelectMatch: (itemId: string) => void;
}) {
  const inputRef = useRef<HTMLInputElement>(null);
  const showReasoning = useSetting("showReasoning");
  const [query, setQuery] = useState("");
  // Selected by item, so earlier turns loading in front of it keep it selected at its new place.
  const [selected, setSelected] = useState<{ id: string; at: number }>();
  const [loadingEarlier, setLoadingEarlier] = useState(false);
  const [loadError, setLoadError] = useState<string>();
  const pendingEarlierJump = useRef<string | undefined>(undefined);
  const onSelectRef = useRef(onSelectMatch);
  onSelectRef.current = onSelectMatch;

  const trimmed = query.trim();
  const [remote, setRemote] = useState<{
    query: string;
    reasoning: boolean;
    ids: string[];
    loading: boolean;
    error?: string;
  }>({ query: "", reasoning: showReasoning, ids: EMPTY_IDS, loading: false });

  useEffect(() => {
    if (!open || !trimmed) {
      setRemote({ query: "", reasoning: showReasoning, ids: EMPTY_IDS, loading: false });
      return;
    }
    const ac = new AbortController();
    setRemote({ query: trimmed, reasoning: showReasoning, ids: EMPTY_IDS, loading: true });
    const timer = setTimeout(() => {
      void nodeApi(nodeId)
        .sessions.searchItems({ session: sessionName, query: trimmed, reasoning: showReasoning }, { signal: ac.signal })
        .then((res) => {
          if (ac.signal.aborted) return;
          setRemote({ query: trimmed, reasoning: showReasoning, ids: res.itemIds, loading: false });
        })
        .catch((err) => {
          if (ac.signal.aborted || ConnectError.from(err).code === Code.Canceled) return;
          setRemote({
            query: trimmed,
            reasoning: showReasoning,
            ids: EMPTY_IDS,
            loading: false,
            error: ConnectError.from(err).rawMessage,
          });
        });
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      clearTimeout(timer);
      ac.abort();
    };
  }, [open, trimmed, showReasoning, nodeId, sessionName]);

  const localMatches = useMemo(() => (items ? searchMatches(items, query, showReasoning) : EMPTY_IDS), [items, query, showReasoning]);
  const remoteCurrent = remote.query === trimmed && remote.reasoning === showReasoning;
  const remoteIds = remoteCurrent ? remote.ids : EMPTY_IDS;
  const remoteError = remoteCurrent ? remote.error : undefined;
  const remoteLoading = remoteCurrent && remote.loading;
  const merged = useMemo(
    () => mergeSearchMatches(items ?? EMPTY_ITEMS, localMatches, remoteIds, earlier),
    [items, localMatches, remoteIds, earlier],
  );
  const { all, matches, earlierIds } = merged;
  const idx = matches.length === 0 ? -1 : matchIndex(all, selected);

  useEffect(() => {
    if (open) {
      requestAnimationFrame(() => {
        inputRef.current?.focus();
        inputRef.current?.select();
      });
    }
  }, [open]);

  useEffect(() => {
    pendingEarlierJump.current = undefined;
    setLoadError(undefined);
    const first = matches[0];
    setSelected(first === undefined ? undefined : { id: first, at: all.indexOf(first) });
    if (open && first !== undefined) onSelectRef.current(first);
  }, [query, open]);

  useEffect(() => {
    if (!open) return;
    const target = pendingEarlierJump.current;
    if (target && matches.includes(target)) {
      pendingEarlierJump.current = undefined;
      setSelected({ id: target, at: all.indexOf(target) });
      onSelectRef.current(target);
      return;
    }
    if (!selected && matches.length > 0) {
      const first = matches[0]!;
      setSelected({ id: first, at: all.indexOf(first) });
      onSelectRef.current(first);
    }
  }, [all, matches, open, selected]);

  // Esc closes the bar from anywhere in the focused pane, once whatever is open over it has closed.
  const focused = useChatFocused(paneId);
  useOverlay("bar", open, onClose, () => focused);

  if (!open) return null;

  const loadAndJump = async (targetId: string) => {
    if (!onLoadEarlier || loadingEarlier) return;
    pendingEarlierJump.current = targetId;
    setLoadError(undefined);
    setLoadingEarlier(true);
    try {
      await onLoadEarlier();
    } catch (err) {
      pendingEarlierJump.current = undefined;
      setLoadError(ConnectError.from(err).rawMessage);
    } finally {
      setLoadingEarlier(false);
    }
  };

  const step = (delta: number) => {
    if (loadingEarlier) return;
    const next = stepSearch(merged, idx, delta);
    if (!next) return;
    setLoadError(undefined);
    if (next.needsLoad) {
      void loadAndJump(next.id);
      return;
    }
    setSelected({ id: next.id, at: next.index });
    onSelectMatch(next.id);
  };

  const handleLoadEarlier = () => {
    if (earlierIds.length === 0) return;
    void loadAndJump(earlierIds.at(-1)!);
  };

  return (
    <div
      role="search"
      aria-label="会话内搜索"
      className="absolute top-2 right-4 z-30 flex w-72 max-w-[calc(100%-2rem)] flex-col rounded-xl border border-border bg-card/95 shadow-panel backdrop-blur-md"
    >
      <div className="flex items-center gap-1 px-2.5 py-1.5">
        <SearchIcon className="size-3.5 shrink-0 text-muted-foreground" />
        <input
          ref={inputRef}
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          onKeyDown={(e) => {
            if (isComposing(e.nativeEvent)) return;
            if (e.key === "Enter") {
              e.preventDefault();
              step(e.shiftKey ? -1 : 1);
            }
          }}
          placeholder="在当前会话中查找…"
          className="min-w-0 flex-1 bg-transparent text-xs outline-none placeholder:text-placeholder"
        />
        {(remoteLoading || loadingEarlier) && <Spinner className="size-3 shrink-0 text-muted-foreground" />}
        {query && (
          <span className="shrink-0 text-[11px] text-muted-foreground tabular-nums">
            {`${idx + 1}/${all.length}`}
          </span>
        )}
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={all.length === 0 || loadingEarlier}
          aria-label="上一处"
          onClick={() => step(-1)}
        >
          <ChevronUpIcon className="size-3.5" />
        </Button>
        <Button
          type="button"
          variant="ghost"
          size="icon-xs"
          disabled={all.length === 0 || loadingEarlier}
          aria-label="下一处"
          onClick={() => step(1)}
        >
          <ChevronDownIcon className="size-3.5" />
        </Button>
        <Button type="button" variant="ghost" size="icon-xs" aria-label="关闭搜索" onClick={onClose}>
          <XIcon className="size-3.5" />
        </Button>
      </div>
      {earlierIds.length > 0 && (
        <div className="border-divider/60 border-t px-2.5 py-1">
          <button
            type="button"
            disabled={loadingEarlier}
            onClick={handleLoadEarlier}
            className="flex w-full min-w-0 cursor-pointer items-center gap-1.5 rounded text-left text-muted-foreground text-xs hover:text-foreground disabled:cursor-default"
          >
            {loadingEarlier ? (
              <>
                <Spinner className="size-3 shrink-0" />
                <span className="truncate">正在加载更早的轮次…</span>
              </>
            ) : (
              <span className="truncate">更早的轮次里还有 {earlierIds.length} 处</span>
            )}
          </button>
        </div>
      )}
      {remoteError && (
        <div className="border-divider/60 border-t px-2.5 py-1 text-destructive-foreground text-[11px] break-words">
          全文搜索失败：{remoteError}
        </div>
      )}
      {loadError && (
        <div className="border-divider/60 border-t px-2.5 py-1 text-destructive-foreground text-[11px] break-words">
          加载更早的轮次失败：{loadError}
        </div>
      )}
    </div>
  );
}
