// Per-session LRU cache and on-demand loader for full (unabbreviated) tool items
// fetched through SessionService.GetItemDetails.

import { Code, ConnectError } from "@connectrpc/connect";
import { useSyncExternalStore } from "react";
import { createStore } from "zustand";

import { ToolStatus, type Item, type ToolCall } from "@trizano/proto/node/v1/item";

import { nodeApi } from "~/rpc/client";
import { onAppStoreReset, onTimelineEvicted, storeEpoch, timelineKey } from "~/state/store";

/** Caps hydrated tool items per session at 32: enough to revisit recent reads and commands without holding a long session's history. */
export const MAX_DETAIL_ITEMS = 32;
/** Caps hydrated tool payloads per session at 4 MiB (~16 max-sized 256 KiB outputs), bounding memory while accommodating large diffs. */
export const MAX_DETAIL_BYTES = 4 * 1024 * 1024;

export interface ItemDetailEntry {
  item?: Item;
  loading: boolean;
  error?: string;
}

interface SessionCache {
  /** Oldest (LRU) first, newest (MRU) last. */
  entries: Map<string, { item: Item; bytes: number }>;
  bytes: number;
}

const detailStore = createStore<{ byKey: Record<string, ItemDetailEntry> }>(() => ({ byKey: {} }));
const caches = new Map<string, SessionCache>();
const inflight = new Map<string, Promise<Item>>();
const expanded = new Map<string, number>();
/** Bumped when a session's cache is cleared so stale in-flight fetches do not repopulate it. */
const generations = new Map<string, number>();

function entryKey(sessionKey: string, itemId: string): string {
  return `${sessionKey}\0${itemId}`;
}

export function utf8ByteLength(s: string): number {
  let bytes = 0;
  for (let i = 0; i < s.length; i++) {
    const c = s.charCodeAt(i);
    if (c < 0x80) bytes += 1;
    else if (c < 0x800) bytes += 2;
    else if (c >= 0xd800 && c <= 0xdbff) {
      bytes += 4;
      i++;
    } else bytes += 3;
  }
  return bytes;
}

function itemDetailBytes(item: Item): number {
  if (item.body.case !== "tool") return 0;
  const t = item.body.value;
  let bytes = utf8ByteLength(t.output);
  if (t.detail.case === "fileChanges") {
    for (const c of t.detail.value.changes) bytes += utf8ByteLength(c.unifiedDiff);
  }
  return bytes;
}

export function hasBriefDiff(call: ToolCall): boolean {
  return call.detail.case === "fileChanges" && call.detail.value.changes.some((c) => c.diffBytes > 0n);
}

export function isBriefTool(call: ToolCall): boolean {
  return call.outputTotalBytes > 0n || hasBriefDiff(call);
}

/** Tracks a mounted ToolDetail so a running tool finishing as brief preserves its streamed output. */
export function trackExpandedTool(sessionKey: string, itemId: string): () => void {
  const k = entryKey(sessionKey, itemId);
  expanded.set(k, (expanded.get(k) ?? 0) + 1);
  return () => {
    const next = (expanded.get(k) ?? 0) - 1;
    if (next > 0) expanded.set(k, next);
    else expanded.delete(k);
  };
}

/** Returns the cached full item for (sessionKey, itemId) and marks it most-recently used. */
export function getCachedItemDetail(sessionKey: string, itemId: string): Item | undefined {
  const cache = caches.get(sessionKey);
  const hit = cache?.entries.get(itemId);
  if (!hit) return undefined;
  cache!.entries.delete(itemId);
  cache!.entries.set(itemId, hit);
  return hit.item;
}

/** Subscribes to the hydrated item / loading / error state for one tool item. */
export function useItemDetail(sessionKey: string, itemId: string): ItemDetailEntry | undefined {
  const k = entryKey(sessionKey, itemId);
  return useSyncExternalStore(
    detailStore.subscribe,
    () => detailStore.getState().byKey[k],
    () => detailStore.getState().byKey[k],
  );
}

/** Stores a full tool item in the session's LRU cache, evicting least-recently-used entries past the caps. */
export function putItemDetail(sessionKey: string, item: Item): void {
  let cache = caches.get(sessionKey);
  if (!cache) {
    cache = { entries: new Map(), bytes: 0 };
    caches.set(sessionKey, cache);
  }
  const bytes = itemDetailBytes(item);
  const prev = cache.entries.get(item.id);
  if (prev) {
    cache.bytes -= prev.bytes;
    cache.entries.delete(item.id);
  }
  cache.entries.set(item.id, { item, bytes });
  cache.bytes += bytes;

  const evicted: string[] = [];
  while (cache.entries.size > 1 && (cache.entries.size > MAX_DETAIL_ITEMS || cache.bytes > MAX_DETAIL_BYTES)) {
    const oldestId = cache.entries.keys().next().value!;
    const oldest = cache.entries.get(oldestId)!;
    cache.entries.delete(oldestId);
    cache.bytes -= oldest.bytes;
    evicted.push(oldestId);
  }
  detailStore.setState((s) => {
    const next = { ...s.byKey };
    for (const id of evicted) delete next[entryKey(sessionKey, id)];
    next[entryKey(sessionKey, item.id)] = { item, loading: false };
    return { byKey: next };
  });
}

export function dropItemDetail(sessionKey: string, itemId: string): void {
  const cache = caches.get(sessionKey);
  const hit = cache?.entries.get(itemId);
  if (hit) {
    cache!.bytes -= hit.bytes;
    cache!.entries.delete(itemId);
    if (cache!.entries.size === 0) caches.delete(sessionKey);
  }
  const k = entryKey(sessionKey, itemId);
  if (k in detailStore.getState().byKey) {
    detailStore.setState((s) => {
      const { [k]: _, ...byKey } = s.byKey;
      return { byKey };
    });
  }
}

/**
 * When an expanded running tool receives its terminal brief form and the local
 * streamed output already matches the full output (not capped past 256 KiB),
 * promotes it into the detail cache so the view stays complete without an RPC.
 */
export function preserveExpandedToolOutput(sessionKey: string, prev: Item, next: Item): void {
  if (prev.body.case !== "tool" || next.body.case !== "tool") return;
  const prevCall = prev.body.value;
  const nextCall = next.body.value;
  if (
    expanded.has(entryKey(sessionKey, next.id)) &&
    prevCall.status === ToolStatus.RUNNING &&
    prevCall.outputTotalBytes === 0n &&
    prevCall.output !== "" &&
    nextCall.outputTotalBytes > 0n &&
    !hasBriefDiff(nextCall) &&
    utf8ByteLength(prevCall.output) === Number(nextCall.outputTotalBytes) &&
    prevCall.output.startsWith(nextCall.output) &&
    prevCall.output.endsWith(nextCall.outputTail)
  ) {
    putItemDetail(sessionKey, {
      ...next,
      body: {
        case: "tool",
        value: { ...nextCall, output: prevCall.output, outputTail: "", outputTotalBytes: 0n },
      },
    });
    return;
  }
  dropItemDetail(sessionKey, next.id);
}

/** Returns the cached full item, joins an in-flight fetch, or fetches via SessionService.GetItemDetails. */
export function fetchItemDetail(nodeId: string, sessionName: string, itemId: string): Promise<Item> {
  const sessionKey = timelineKey(nodeId, sessionName);
  const cached = getCachedItemDetail(sessionKey, itemId);
  if (cached) return Promise.resolve(cached);

  const k = entryKey(sessionKey, itemId);
  const running = inflight.get(k);
  if (running) return running;

  const epoch = storeEpoch();
  const gen = generations.get(sessionKey) ?? 0;
  detailStore.setState((s) => ({
    byKey: { ...s.byKey, [k]: { loading: true } },
  }));

  const promise = nodeApi(nodeId)
    .sessions.getItemDetails({ session: sessionName, itemIds: [itemId] })
    .then((res) => {
      const found = res.items.find((it) => it.id === itemId);
      if (!found) throw new ConnectError("节点未返回该条目的完整内容", Code.NotFound);
      if (epoch === storeEpoch() && (generations.get(sessionKey) ?? 0) === gen) {
        putItemDetail(sessionKey, found);
      }
      return found;
    })
    .catch((err) => {
      if (epoch === storeEpoch() && (generations.get(sessionKey) ?? 0) === gen) {
        detailStore.setState((s) => ({
          byKey: { ...s.byKey, [k]: { loading: false, error: ConnectError.from(err).rawMessage } },
        }));
      }
      throw err;
    })
    .finally(() => {
      if (inflight.get(k) === promise) inflight.delete(k);
    });

  inflight.set(k, promise);
  return promise;
}

export function clearSessionItemDetails(sessionKey: string): void {
  generations.set(sessionKey, (generations.get(sessionKey) ?? 0) + 1);
  caches.delete(sessionKey);
  const prefix = `${sessionKey}\0`;
  for (const k of [...inflight.keys()]) if (k.startsWith(prefix)) inflight.delete(k);
  detailStore.setState((s) => {
    const entries = Object.entries(s.byKey);
    const kept = entries.filter(([k]) => !k.startsWith(prefix));
    return kept.length === entries.length ? s : { byKey: Object.fromEntries(kept) };
  });
}

export function clearNodeItemDetails(nodeId: string): void {
  const prefix = `${nodeId}/`;
  const keys = new Set<string>();
  for (const k of caches.keys()) if (k.startsWith(prefix)) keys.add(k);
  for (const k of inflight.keys()) if (k.startsWith(prefix)) keys.add(k.slice(0, k.indexOf("\0")));
  for (const k of Object.keys(detailStore.getState().byKey)) if (k.startsWith(prefix)) keys.add(k.slice(0, k.indexOf("\0")));
  for (const sessionKey of keys) clearSessionItemDetails(sessionKey);
}

export function resetItemDetails(): void {
  caches.clear();
  inflight.clear();
  expanded.clear();
  generations.clear();
  detailStore.setState({ byKey: {} });
}

onAppStoreReset(resetItemDetails);
onTimelineEvicted(clearSessionItemDetails);
