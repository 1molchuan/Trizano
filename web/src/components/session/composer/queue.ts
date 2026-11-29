// Messages written while the agent works, held per session until its turn
// ends. sessionStorage keeps them across a reload of this tab only: another
// tab does not send them twice.

import { useSyncExternalStore } from "react";

import { SessionState } from "@molchuan/proto/node/v1/session";

import type { UploadedAttachment } from "~/lib/uploads";

export interface QueuedMessage {
  text: string;
  attachments?: UploadedAttachment[];
}

const queues = new Map<string, QueuedMessage[]>();
const listeners = new Set<() => void>();

const storageKey = (scope: string) => `molchuan:queue:${scope}`;

function normalize(raw: unknown): QueuedMessage[] {
  if (!Array.isArray(raw)) return [];
  return raw.map((item) => (typeof item === "string" ? { text: item } : (item as QueuedMessage)));
}

export function queueOf(scope: string): QueuedMessage[] {
  let items = queues.get(scope);
  if (!items) {
    items = normalize(JSON.parse(sessionStorage.getItem(storageKey(scope)) ?? "[]"));
    queues.set(scope, items);
  }
  return items;
}

export function setQueue(scope: string, items: QueuedMessage[]) {
  queues.set(scope, items);
  if (items.length > 0) sessionStorage.setItem(storageKey(scope), JSON.stringify(items));
  else sessionStorage.removeItem(storageKey(scope));
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export function useQueue(scope: string): QueuedMessage[] {
  const get = () => queueOf(scope);
  return useSyncExternalStore(subscribe, get, get);
}

/**
 * A turn that ended well lets the first queued message go; a failed one, or
 * one stopped here, leaves the queue for the person to reconsider.
 */
export function releases(prev: SessionState, next: SessionState, stopped: boolean): boolean {
  return prev === SessionState.RUNNING && next === SessionState.IDLE && !stopped;
}
