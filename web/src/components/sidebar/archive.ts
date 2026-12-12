import { SessionState } from "@trizano/proto/node/v1/session";

import type { NodeData } from "~/state/store";

import { listed, sessionKey, type Placed } from "./model";

export interface ArchivePlan {
  targets: Placed[];
  restore: Map<string, Placed[]>;
  skipped: string;
}

export const keyOf = (p: Placed) => sessionKey(p.nodeId, p.session.name);

// Walk the full delegation links, including other nodes and archived intermediates.
export function planArchive(nodes: Record<string, NodeData>, roots: Placed[], only = false): ArchivePlan {
  const children = new Map<string, Placed[]>();
  for (const [nodeId, node] of Object.entries(nodes)) {
    for (const session of Object.values(node.sessions)) {
      const parent = session.parent;
      if (!parent?.session) continue;
      const key = sessionKey(parent.nodeId || nodeId, parent.session);
      const list = children.get(key) ?? [];
      list.push({ nodeId, session });
      children.set(key, list);
    }
  }
  const targets: Placed[] = [];
  const restore = new Map<string, Placed[]>();
  let running = 0;
  let waiting = 0;
  const visited = new Set<string>();
  function visit(p: Placed, include: boolean) {
    const key = keyOf(p);
    if (visited.has(key)) return;
    visited.add(key);
    const room = include && p.session.discussion && p.session.state !== SessionState.RUNNING;
    for (const child of children.get(key) ?? []) {
      let take = !only && listed(child.session);
      if (take && child.session.attention) {
        waiting++;
        take = false;
      } else if (take && child.session.state === SessionState.RUNNING) {
        running++;
        take = false;
      }
      // Idle discussion rooms also archive their local participants on the node.
      if (room && !take && listed(child.session) && child.nodeId === p.nodeId) {
        restore.set(key, [...(restore.get(key) ?? []), child]);
      }
      if (!only) visit(child, take);
    }
    if (include) targets.push(p);
  }
  for (const root of roots) visit(root, listed(root.session));
  const kept = [running && String(running) + " 个仍在运行的子会话", waiting && String(waiting) + " 个待处理的子会话"].filter(Boolean);
  return { targets, restore, skipped: kept.length ? kept.join("、") + "没有归档" : "" };
}
