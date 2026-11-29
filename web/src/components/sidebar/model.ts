// Which sessions the sidebar lists, where and in what order: the pinned and
// running shelves across machines, delegation parent-child trees, activity
// triage list, and each workspace's own sessions.

import { timestampMs } from "@bufbuild/protobuf/wkt";

import { SessionState, type Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import type { DeviceSettings } from "~/lib/settings";
import type { NodeData } from "~/state/store";

import { folderKey, type SidebarView } from "./view";

export type SessionSort = DeviceSettings["sessionSort"];

/** A workspace lists this many top-level sessions until 显示更多 is clicked. */
export const SHOWN = 6;
/** Maximum nested child depth rendered under a parent session. */
export const MAX_TREE_DEPTH = 3;

export const sessionKey = (nodeId: string, sessionName: string) => `${nodeId}/${sessionName}`;

/** Whether a title holds the search, which is trimmed. */
export function matchesQuery(title: string, query: string): boolean {
  return title.toLowerCase().includes(query.toLowerCase());
}

/** A session with the machine it lives on. */
export interface Placed {
  nodeId: string;
  session: Session;
}

/** Archived sessions are kept but out of the lists. */
export function listed(session: Session): boolean {
  return session.archiveTime === undefined;
}

export function isRunning(session: Session): boolean {
  return session.state === SessionState.RUNNING || session.attention;
}

function timeOf(s: Session, sort: SessionSort): number {
  return timestampMs((sort === "created" ? s.createTime : s.updateTime)!);
}

/** Newest first, by last activity or by creation. */
export function sortSessions(list: Session[], sort: SessionSort): Session[] {
  return list.sort((a, b) => timeOf(b, sort) - timeOf(a, sort));
}

export function sortPlaced(list: Placed[], sort: SessionSort): Placed[] {
  return list.sort((a, b) => timeOf(b.session, sort) - timeOf(a.session, sort));
}

export function sortedWorkspaces(data: NodeData): Workspace[] {
  return Object.values(data.workspaces).sort((a, b) => timestampMs(a.createTime!) - timestampMs(b.createTime!));
}

/** Every listed session of every machine, in machine order. */
export function allSessions(nodes: Record<string, NodeData>, nodeOrder: string[]): Placed[] {
  return nodeOrder.flatMap((nodeId) =>
    Object.values(nodes[nodeId]!.sessions)
      .filter(listed)
      .map((session) => ({ nodeId, session })),
  );
}

/** The shelves above the machines: pinned sessions, then the running ones not pinned. */
export function shelves(all: Placed[], sort: SessionSort, runningShelf: boolean): { pinned: Placed[]; running: Placed[] } {
  return {
    pinned: sortPlaced(
      all.filter((p) => p.session.pinned),
      sort,
    ),
    running: runningShelf
      ? sortPlaced(
          all.filter((p) => !p.session.pinned && isRunning(p.session)),
          sort,
        )
      : [],
  };
}

/** Sessions or terminals by workspace, keeping their order. */
export function groupByWorkspace<T extends { workspace: string }>(list: T[]): Map<string, T[]> {
  const groups = new Map<string, T[]>();
  for (const x of list) groups.set(x.workspace, [...(groups.get(x.workspace) ?? []), x]);
  return groups;
}

/** A machine's listed, unpinned sessions by workspace, each list sorted. */
export function byWorkspace(data: NodeData, sort: SessionSort): Map<string, Session[]> {
  return groupByWorkspace(sortSessions(Object.values(data.sessions).filter((s) => listed(s) && !s.pinned), sort));
}

export interface ChildStats {
  total: number;
  running: number;
  waiting: number;
}

export interface DelegationIndex {
  /** Children grouped by parent sessionKey ("parentNodeId/sessions/parentId"), sorted. */
  childrenByParent: Map<string, Placed[]>;
  /** Keys ("nodeId/sessions/id") of unpinned sessions nested under an existing listed parent. */
  nested: Set<string>;
}

/**
 * Indexes parent → child delegation links across all nodes (supporting both
 * same-node and cross-node children). Pinned children lift cleanly to top-level
 * shelves rather than staying buried in a collapsed tree.
 */
export function buildDelegationIndex(
  nodes: Record<string, NodeData>,
  nodeOrder: string[],
  sort: SessionSort,
): DelegationIndex {
  const all = allSessions(nodes, nodeOrder);
  const byKey = new Map<string, Placed>();
  for (const p of all) byKey.set(sessionKey(p.nodeId, p.session.name), p);

  const childrenByParent = new Map<string, Placed[]>();
  const nested = new Set<string>();

  for (const p of all) {
    if (p.session.pinned) continue;
    const parent = p.session.parent;
    if (!parent?.session) continue;
    const parentNodeId = parent.nodeId || p.nodeId;
    const pKey = sessionKey(parentNodeId, parent.session);
    const selfKey = sessionKey(p.nodeId, p.session.name);
    if (pKey === selfKey || !byKey.has(pKey)) continue;
    // Guard against cyclic parent pointers.
    if (wouldCycle(selfKey, pKey, byKey)) continue;

    const list = childrenByParent.get(pKey) ?? [];
    list.push(p);
    childrenByParent.set(pKey, list);
    nested.add(selfKey);
  }
  for (const list of childrenByParent.values()) sortPlaced(list, sort);
  return { childrenByParent, nested };
}

function wouldCycle(childKey: string, startParentKey: string, byKey: Map<string, Placed>): boolean {
  let cur: string | undefined = startParentKey;
  for (let i = 0; i < 64 && cur; i++) {
    if (cur === childKey) return true;
    const placed = byKey.get(cur);
    const p = placed?.session.parent;
    cur = p?.session ? sessionKey(p.nodeId || placed!.nodeId, p.session) : undefined;
  }
  return false;
}

/** Aggregates total, running, and waiting counts across the whole descendant subtree. */
export function subtreeStats(parentKey: string, index: DelegationIndex, depth = 0): ChildStats {
  const kids = index.childrenByParent.get(parentKey);
  if (!kids || kids.length === 0 || depth >= MAX_TREE_DEPTH) return { total: 0, running: 0, waiting: 0 };
  let total = 0;
  let running = 0;
  let waiting = 0;
  for (const k of kids) {
    total += 1;
    if (k.session.attention) waiting += 1;
    else if (k.session.state === SessionState.RUNNING) running += 1;
    const sub = subtreeStats(sessionKey(k.nodeId, k.session.name), index, depth + 1);
    total += sub.total;
    running += sub.running;
    waiting += sub.waiting;
  }
  return { total, running, waiting };
}

/**
 * Activity view list: sessions waiting for approval, currently running, or
 * matching the unread predicate, ordered strictly by urgency then recency.
 */
export function activitySessions(
  nodes: Record<string, NodeData>,
  nodeOrder: string[],
  query: string,
  isUnread?: (nodeId: string, session: Session) => boolean,
): Placed[] {
  const q = query.trim();
  const urgency = (p: Placed): number => {
    if (p.session.attention) return 0;
    if (p.session.state === SessionState.RUNNING) return 1;
    if (isUnread?.(p.nodeId, p.session)) return 2;
    return 3;
  };
  return allSessions(nodes, nodeOrder)
    .filter((p) => urgency(p) < 3 && (!q || matchesQuery(p.session.title, q)))
    .sort((a, b) => urgency(a) - urgency(b) || timeOf(b.session, "activity") - timeOf(a.session, "activity"));
}

/**
 * The sessions as the sidebar shows them top to bottom, each once: what the
 * previous and next session commands walk.
 */
export function sidebarOrder(
  nodes: Record<string, NodeData>,
  nodeOrder: string[],
  sort: SessionSort,
  runningShelf: boolean,
  view: Pick<SidebarView, "query" | "folded" | "more"> & Partial<Pick<SidebarView, "expandedParents">>,
): Placed[] {
  const query = view.query.trim();
  const found = (s: Session) => matchesQuery(s.title, query);
  const { pinned, running } = shelves(
    allSessions(nodes, nodeOrder).filter((p) => found(p.session)),
    sort,
    runningShelf,
  );
  const shelved = new Set(running.map((p) => sessionKey(p.nodeId, p.session.name)));
  const index = buildDelegationIndex(nodes, nodeOrder, sort);
  const expanded = view.expandedParents ?? {};

  const walkTree = (placed: Placed, depth: number): Placed[] => {
    const k = sessionKey(placed.nodeId, placed.session.name);
    const out: Placed[] = shelved.has(k) ? [] : [placed];
    if (depth >= MAX_TREE_DEPTH) return out;
    const kids = index.childrenByParent.get(k) ?? [];
    const stats = subtreeStats(k, index, depth);
    const open = expanded[k] ?? (stats.running > 0 || stats.waiting > 0);
    if (!open && !query) return out;
    for (const child of kids) out.push(...walkTree(child, depth + 1));
    return out;
  };

  const rest = nodeOrder.flatMap((nodeId) => {
    const data = nodes[nodeId]!;
    const groups = byWorkspace(data, sort);
    return sortedWorkspaces(data).flatMap((ws) => {
      const key = folderKey(nodeId, ws.name);
      const raw = groups.get(ws.name) ?? [];
      const roots = query ? raw.filter(found) : raw.filter((s) => !index.nested.has(sessionKey(nodeId, s.name)));
      const shown = query ? roots : view.folded[key] ? [] : view.more[key] ? roots : roots.slice(0, SHOWN);
      return shown.flatMap((session) => (query ? (shelved.has(sessionKey(nodeId, session.name)) ? [] : [{ nodeId, session }]) : walkTree({ nodeId, session }, 0)));
    });
  });
  const pinnedWalk = query ? pinned : pinned.flatMap((p) => walkTree(p, 0));
  return [...pinnedWalk, ...running, ...rest];
}
