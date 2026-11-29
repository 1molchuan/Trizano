// Which revision of each session this device last showed, to tell finished
// work nobody has looked at yet.

import { useSyncExternalStore } from "react";

import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

const listeners = new Set<() => void>();
let revision = 0;

function key(nodeId: string, sessionName: string): string {
  return `molchuan:seen:${nodeId}/${sessionName.slice("sessions/".length)}`;
}

function seenRev(nodeId: string, sessionName: string): bigint | undefined {
  const raw = window.localStorage.getItem(key(nodeId, sessionName));
  return raw === null ? undefined : BigInt(raw);
}

export function markSeen(nodeId: string, sessionName: string, rev: bigint) {
  const k = key(nodeId, sessionName);
  if (window.localStorage.getItem(k) === String(rev)) return;
  window.localStorage.setItem(k, String(rev));
  revision += 1;
  for (const listener of listeners) listener();
}

/**
 * The session finished a turn after this device last showed it. A session
 * this device never opened counts as seen, so old history is not flagged.
 */
export function isUnseenCompletion(nodeId: string, session: Session): boolean {
  const seen = seenRev(nodeId, session.name);
  return session.state === SessionState.IDLE && seen !== undefined && session.rev > seen;
}

function subscribe(listener: () => void) {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function useUnseenCompletion(nodeId: string, session: Session): boolean {
  return useSyncExternalStore(subscribe, () => isUnseenCompletion(nodeId, session));
}

export function useSeenRevision(): number {
  return useSyncExternalStore(subscribe, () => revision);
}
