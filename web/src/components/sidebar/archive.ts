import { timestampMs } from "@bufbuild/protobuf/wkt";
import { SessionState } from "@trizano/proto/node/v1/session";

import type { NodeData } from "~/state/store";

import { allSessions, buildDelegationIndex, listed, sessionKey, sortPlaced, type Placed } from "./model";

export interface ArchivePlan {
  targets: Placed[];
  restore: Map<string, Placed[]>;
  skipped: string;
}

export const keyOf = (p: Placed) => sessionKey(p.nodeId, p.session.name);

// Walk the full delegation links, including other nodes and archived intermediates.
export function planArchive(nodes: Record<string, NodeData>, roots: Placed[], mode: "tree" | "only" | "cleanup" = "tree"): ArchivePlan {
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
      // During cleanup, detached trees have their own checkboxes.
      const detached = mode === "cleanup" && (child.session.pinned || !listed(child.session));
      const walk = mode !== "only" && !detached;
      let take = walk && listed(child.session);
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
      if (walk) visit(child, take);
    }
    if (include) targets.push(p);
  }
  for (const root of roots) visit(root, listed(root.session));
  const kept = [running && String(running) + " 个仍在运行的子会话", waiting && String(waiting) + " 个待处理的子会话"].filter(Boolean);
  return { targets, restore, skipped: kept.length ? kept.join("、") + "没有归档" : "" };
}

// A rolling week, including the exact cutoff.
export function inactiveRoots(nodes: Record<string, NodeData>, nodeId: string, workspace: string, now: number): Placed[] {
  const cutoff = now - 7 * 86_400_000;
  const { nested } = buildDelegationIndex(nodes, Object.keys(nodes), "created");
  const roots = allSessions(nodes, [nodeId]).filter((p) =>
    p.session.workspace === workspace && !nested.has(keyOf(p)) && !p.session.pinned &&
    !p.session.attention && p.session.state !== SessionState.RUNNING && timestampMs(p.session.updateTime!) <= cutoff,
  );
  return sortPlaced(roots, "activity");
}
