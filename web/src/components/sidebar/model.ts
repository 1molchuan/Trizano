// Which sessions the sidebar lists, where and in what order: the pinned and
// running shelves across machines, then each workspace's own.

import { timestampMs } from "@bufbuild/protobuf/wkt";

import { SessionState, type Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import type { DeviceSettings } from "~/lib/settings";
import type { NodeData } from "~/state/store";

import { folderKey, type SidebarView } from "./view";

export type SessionSort = DeviceSettings["sessionSort"];

/** A workspace lists this many sessions until 显示更多 is clicked. */
export const SHOWN = 6;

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

/**
 * The sessions as the sidebar shows them top to bottom, each once: what the
 * previous and next session commands walk. A search lists every match; else a
 * folded workspace lists none and the others their first SHOWN, unless opened.
 */
export function sidebarOrder(
  nodes: Record<string, NodeData>,
  nodeOrder: string[],
  sort: SessionSort,
  runningShelf: boolean,
  view: SidebarView,
): Placed[] {
  const query = view.query.trim();
  const found = (s: Session) => matchesQuery(s.title, query);
  const { pinned, running } = shelves(
    allSessions(nodes, nodeOrder).filter((p) => found(p.session)),
    sort,
    runningShelf,
  );
  const shelved = new Set(running.map((p) => `${p.nodeId}/${p.session.name}`));
  const rest = nodeOrder.flatMap((nodeId) => {
    const data = nodes[nodeId]!;
    const groups = byWorkspace(data, sort);
    return sortedWorkspaces(data).flatMap((ws) => {
      const key = folderKey(nodeId, ws.name);
      const all = groups.get(ws.name) ?? [];
      const shown = query ? all.filter(found) : view.folded[key] ? [] : view.more[key] ? all : all.slice(0, SHOWN);
      return shown.filter((s) => !shelved.has(`${nodeId}/${s.name}`)).map((session) => ({ nodeId, session }));
    });
  });
  return [...pinned, ...running, ...rest];
}
