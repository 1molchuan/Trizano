// Which sessions the sidebar lists, where and in what order: the pinned shelf,
// delegation parent-child trees, groupings, filters, and flat screen-order walk.

import { timestampMs } from "@bufbuild/protobuf/wkt";

import { NodeState } from "@trizano/proto/hub/v1/node";
import { SessionState, type Session } from "@trizano/proto/node/v1/session";
import type { Terminal } from "@trizano/proto/node/v1/terminal";
import type { Workspace } from "@trizano/proto/node/v1/workspace";

import type { DeviceSettings } from "~/lib/settings";
import type { NodeData } from "~/state/store";

import { folderKey, type SidebarView } from "./view";

export type SessionSort = DeviceSettings["sessionSort"];
export type SidebarGroup = DeviceSettings["sidebarGroup"];

export interface SidebarSettings {
  sessionSort: SessionSort;
  sidebarGroup: SidebarGroup;
  hideChildSessions: boolean;
  sidebarShowChildren: DeviceSettings["sidebarShowChildren"];
}

export type SidebarViewState = Pick<
  SidebarView,
  | "order"
  | "folded"
  | "more"
  | "expandedParents"
  | "extraChildren"
  | "nodeFolded"
  | "listShut"
  | "hiddenStatuses"
  | "hiddenAgents"
  | "hiddenNodes"
  | "showArchived"
>;

export interface FocusedSession {
  nodeId: string;
  sessionName: string;
}

export interface SidebarInput {
  nodes: Record<string, NodeData>;
  nodeOrder: string[];
  settings: SidebarSettings;
  view: SidebarViewState;
  focused?: FocusedSession;
  isUnread: (nodeId: string, session: Session) => boolean;
  now: number;
}

export interface FolderSection {
  key: string;
  nodeId: string;
  /** Undefined for the synthetic "已移除的工作区" folder holding archived sessions whose workspace was deleted. */
  workspace?: Workspace;
  title: string;
  /** Set in workspace grouping when another listed machine has a workspace with the same title. */
  nodeSuffix?: string;
  folded: boolean;
  more: boolean;
  terminals: Terminal[];
  roots: TreeNode[];
  hiddenCount: number;
  totalCount: number;
  /** Focused session shown as a standalone depth-0 row while this folder is folded. */
  focusedRow?: TreeNode;
  aggregate?: AggregateStatus;
}

export interface MachineSection {
  nodeId: string;
  folded: boolean;
  folders: FolderSection[];
  hasWorkspaces: boolean;
  aggregate?: AggregateStatus;
}

export interface SessionGroup {
  id: string;
  key: string;
  label: string;
  folded: boolean;
  more: boolean;
  roots: TreeNode[];
  hiddenCount: number;
  totalCount: number;
}

export type SidebarBody =
  | { kind: "machine"; nodes: MachineSection[] }
  | { kind: "workspace"; folders: FolderSection[] }
  | { kind: "time"; groups: SessionGroup[] }
  | { kind: "status"; groups: SessionGroup[] };

export interface SidebarModel {
  shut: boolean;
  pinned: TreeNode[];
  body: SidebarBody;
}

export const REMOVED_WORKSPACE = "__removed__";
const REMOVED_WORKSPACE_TITLE = "已移除的工作区";
const DAY_MS = 86_400_000;
const STATUS_GROUPS: readonly { id: StatusCat; label: string }[] = [
  { id: "attn", label: "需要处理" },
  { id: "working", label: "工作中" },
  { id: "unread", label: "未读" },
  { id: "idle", label: "空闲" },
];

/** Keep the first six roots before any important exceptions. */
export const SHOWN = 6;
/** Deepest indent of a delegated child; deeper descendants still show, at this indent. */
export const MAX_TREE_DEPTH = 3;

export const sessionKey = (nodeId: string, sessionName: string) => `${nodeId}/${sessionName}`;

/** A session with the machine it lives on. */
export interface Placed {
  nodeId: string;
  session: Session;
}

/** Side conversations belong to their host's history, including in archive view. */
export function listed(session: Session): boolean {
  return !session.sideSessionOf && session.archiveTime === undefined;
}

function timeOf(s: Session, sort: SessionSort): number {
  if (sort === "prompt") return timestampMs((s.lastPromptTime ?? s.createTime)!);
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

/** Sessions or terminals by workspace, keeping their order. */
export function groupByWorkspace<T extends { workspace: string }>(list: T[]): Map<string, T[]> {
  const groups = new Map<string, T[]>();
  for (const x of list) groups.set(x.workspace, [...(groups.get(x.workspace) ?? []), x]);
  return groups;
}

/** Every listed session not already open in the split tree, most recently active first. */
export function splitCandidates(nodes: Record<string, NodeData>, nodeOrder: string[], openKeys: ReadonlySet<string>): Placed[] {
  return sortPlaced(
    allSessions(nodes, nodeOrder).filter((p) => !openKeys.has(sessionKey(p.nodeId, p.session.name))),
    "activity",
  );
}

export interface ChildStats {
  total: number;
  running: number;
  waiting: number;
  failed: number;
  unread: number;
}

/** The dot for descendants hidden behind a session. */
export function childPriority(stats: ChildStats) {
  if (stats.waiting) return "waiting";
  if (stats.failed) return "failed";
  if (stats.running) return "working";
  if (stats.unread) return "completed";
}

/** The sidebar's status buckets, for its filter and its status grouping. */
export type StatusCat = "attn" | "working" | "unread" | "idle";

/**
 * A session's status bucket: attn waits on the person or failed, working runs
 * or waits on a running parent that handles it, unread finished unseen, idle
 * the rest.
 */
export function statusCat(
  nodeId: string,
  session: Session,
  nodes: Record<string, NodeData>,
  isUnread: (nodeId: string, session: Session) => boolean,
): StatusCat {
  if (session.attention) {
    const parent = session.parent?.session ? nodes[session.parent.nodeId || nodeId]?.sessions[session.parent.session] : undefined;
    return parent?.state === SessionState.RUNNING ? "working" : "attn";
  }
  if (session.state === SessionState.RUNNING) return "working";
  if (session.state === SessionState.FAILED) return "attn";
  return isUnread(nodeId, session) ? "unread" : "idle";
}

/** A session as the sidebar lists it, with the delegated children it shows. */
export interface TreeNode {
  placed: Placed;
  /** Its listed children, in order; none when child sessions are hidden or the list is flat. */
  children: TreeNode[];
  hiddenCount: number;
  /** Keep the collapse action after the last page. */
  paged: boolean;
  /** Counts over every descendant in children, however deep. */
  stats: ChildStats;
  /** The children show under it. */
  open: boolean;
}

/** Keep a whole branch reachable when a session in it needs attention. */
function important(t: TreeNode, index: DelegationIndex, isUnread: SidebarInput["isUnread"]) {
  const { nodeId, session } = t.placed;
  return index.focusPath.has(sessionKey(nodeId, session.name)) || childPriority(t.stats) !== undefined ||
    session.attention || session.state === SessionState.RUNNING || session.state === SessionState.FAILED || isUnread(nodeId, session);
}

/**
 * The tree under a session: children open on their own while any descendant
 * runs or waits, until opened or shut by hand. flat lists it alone.
 */
export function treeOf(placed: Placed, index: DelegationIndex, input: SidebarInput, flat: boolean): TreeNode {
  const key = sessionKey(placed.nodeId, placed.session.name);
  const stats = subtreeStats(key, index, input.isUnread);
  const children: TreeNode[] = [];
  const limit = input.settings.sidebarShowChildren;
  const extra = input.view.extraChildren[key] ?? 0;
  let ordinary = 0;
  let hiddenCount = 0;
  for (const c of flat ? [] : index.childrenByParent.get(key) ?? []) {
    const child = treeOf(c, index, input, false);
    if (limit > 0 && !important(child, index, input.isUnread)) {
      ordinary++;
      if (ordinary > limit + extra) {
        hiddenCount++;
        continue;
      }
    }
    children.push(child);
  }
  const focusedBelow = index.focusPath.has(key) &&
    (placed.nodeId !== input.focused?.nodeId || placed.session.name !== input.focused.sessionName);
  const open = input.view.expandedParents[key] ?? (stats.running > 0 || stats.waiting > 0 || focusedBelow);
  return { placed, children, stats, hiddenCount, paged: ordinary > limit, open: children.length > 0 && open };
}

export interface DelegationIndex {
  /** Children grouped by parent sessionKey ("parentNodeId/sessions/parentId"), sorted. */
  childrenByParent: Map<string, Placed[]>;
  /** Keys ("nodeId/sessions/id") of unpinned sessions nested under an existing listed parent. */
  nested: Set<string>;
  focusPath: Set<string>;
}

/**
 * Indexes parent → child delegation links across all nodes (supporting both
 * same-node and cross-node children). Pinned children lift cleanly to top-level
 * shelves rather than staying buried in a collapsed tree.
 */
export function buildDelegationIndex(
  nodes: Record<string, NodeData>,
  nodeOrder: string[],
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
  for (const list of childrenByParent.values()) sortPlaced(list, "created");
  return { childrenByParent, nested, focusPath: new Set() };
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

/** Aggregates counts by status across the whole descendant subtree, however deep. */
export function subtreeStats(parentKey: string, index: DelegationIndex, isUnread: SidebarInput["isUnread"]): ChildStats {
  let total = 0;
  let running = 0;
  let waiting = 0;
  let failed = 0;
  let unread = 0;
  for (const k of index.childrenByParent.get(parentKey) ?? []) {
    total += 1;
    if (k.session.attention) waiting += 1;
    else if (k.session.state === SessionState.RUNNING) running += 1;
    else if (k.session.state === SessionState.FAILED) failed += 1;
    else if (isUnread(k.nodeId, k.session)) unread += 1;
    const sub = subtreeStats(sessionKey(k.nodeId, k.session.name), index, isUnread);
    failed += sub.failed;
    unread += sub.unread;
    total += sub.total;
    running += sub.running;
    waiting += sub.waiting;
  }
  return { total, running, waiting, failed, unread };
}

export type AggregateStatus = "attention" | "working" | "unseen";

/** Highest-priority status for a collapsed folder header: attention > working > unseen. */
export function aggregateStatus(
  sessions: readonly Placed[],
  isUnread: (nodeId: string, session: Session) => boolean,
): AggregateStatus | undefined {
  let best: AggregateStatus | undefined;
  for (const { nodeId, session } of sessions) {
    if (session.attention) return "attention";
    if (session.state === SessionState.RUNNING) best = "working";
    else if (best === undefined && isUnread(nodeId, session)) best = "unseen";
  }
  return best;
}

/** Top-level sessions together with all delegated descendants beneath them. */
export function collectSubtreePlaced(roots: readonly Placed[], delegation: DelegationIndex): Placed[] {
  const out: Placed[] = [];
  const walk = (p: Placed) => {
    out.push(p);
    for (const child of delegation.childrenByParent.get(sessionKey(p.nodeId, p.session.name)) ?? []) walk(child);
  };
  for (const r of roots) walk(r);
  return out;
}

function walkTrees(trees: readonly TreeNode[], out: Placed[]) {
  for (const t of trees) {
    out.push(t.placed);
    if (t.open) walkTrees(t.children, out);
  }
}

function walkFolders(folders: readonly FolderSection[], out: Placed[]) {
  for (const f of folders) {
    if (f.folded) {
      if (f.focusedRow) out.push(f.focusedRow.placed);
    } else {
      walkTrees(f.roots, out);
    }
  }
}

/**
 * The sessions as the sidebar shows them top to bottom, each once: pre-order
 * flattening of buildSidebar, used by the previous and next session commands.
 */
export function sidebarOrder(input: SidebarInput): Placed[] {
  const model = buildSidebar(input);
  if (model.shut) return [];
  const out: Placed[] = [];
  walkTrees(model.pinned, out);
  switch (model.body.kind) {
    case "machine":
      for (const m of model.body.nodes) {
        if (!m.folded) walkFolders(m.folders, out);
      }
      break;
    case "workspace":
      walkFolders(model.body.folders, out);
      break;
    case "time":
    case "status":
      for (const g of model.body.groups) {
        if (!g.folded) walkTrees(g.roots, out);
      }
      break;
  }
  return out;
}

/** Builds the complete sidebar render structure: pinned trees plus the active grouping's sections. */
export function buildSidebar(input: SidebarInput): SidebarModel {
  const { nodes, nodeOrder, settings, view, focused, isUnread, now } = input;
  const { sessionSort: sort, sidebarGroup: grouping, hideChildSessions } = settings;
  const hiddenNodes = new Set(view.hiddenNodes);
  const hiddenStatuses = new Set(view.hiddenStatuses);
  const hiddenAgents = new Set(view.hiddenAgents);
  const narrowing = hiddenStatuses.size > 0 || hiddenAgents.size > 0;
  const visibleNodes = nodeOrder.filter((id) => !hiddenNodes.has(id));
  const delegation = buildDelegationIndex(nodes, visibleNodes);
  if (focused) {
    let { nodeId, sessionName } = focused;
    let key = sessionKey(nodeId, sessionName);
    delegation.focusPath.add(key);
    while (delegation.nested.has(key)) {
      const parent = nodes[nodeId]!.sessions[sessionName]!.parent!;
      nodeId = parent.nodeId || nodeId;
      sessionName = parent.session;
      key = sessionKey(nodeId, sessionName);
      delegation.focusPath.add(key);
    }
  }

  const passes = (p: Placed): boolean => {
    if (p.session.sideSessionOf || (!view.showArchived && p.session.archiveTime)) return false;
    if (hiddenAgents.size > 0 && hiddenAgents.has(p.session.agent)) return false;
    const status = statusCat(p.nodeId, p.session, nodes, isUnread);
    if (hideChildSessions && delegation.nested.has(sessionKey(p.nodeId, p.session.name)) && !(grouping === "status" && status === "attn")) return false;
    return !hiddenStatuses.has(status);
  };

  const allPassing: Placed[] = visibleNodes.flatMap((nodeId) =>
    Object.values(nodes[nodeId]!.sessions)
      .map((session) => ({ nodeId, session }))
      .filter(passes),
  );

  const flat = narrowing || hideChildSessions || grouping === "status";
  const makeTree = (p: Placed) => treeOf(p, delegation, input, flat);
  const visibleRoots = (sorted: Placed[], more: boolean) =>
    sorted.map(makeTree).filter((t, i) => more || i < SHOWN || important(t, delegation, isUnread));
  const pinned = heldPlaced(sortPlaced(allPassing.filter((p) => p.session.pinned), sort), view.order).map(makeTree);
  const unpinned = allPassing.filter((p) => !p.session.pinned);

  const buildFoldersForNode = (nodeId: string) => {
    const data = nodes[nodeId]!;
    const online = data.node.state === NodeState.ONLINE;
    const workspaces = sortedWorkspaces(data);
    const nodeUnpinned = unpinned.filter(
      (p) => p.nodeId === nodeId && (flat || !delegation.nested.has(sessionKey(p.nodeId, p.session.name))),
    );
    const byWs = new Map<string, Placed[]>();
    const removed: Placed[] = [];
    for (const p of nodeUnpinned) {
      if (data.workspaces[p.session.workspace]) {
        const list = byWs.get(p.session.workspace) ?? [];
        list.push(p);
        byWs.set(p.session.workspace, list);
      } else {
        removed.push(p);
      }
    }
    const termsByWs = narrowing
      ? new Map<string, Terminal[]>()
      : groupByWorkspace(
          Object.values(data.terminals)
            .filter((t) => !t.docked)
            .sort((a, b) => (a.createTime ? timestampMs(a.createTime) : 0) - (b.createTime ? timestampMs(b.createTime) : 0)),
        );

    const allPlaced: Placed[] = [];
    const makeFolder = (wsKey: string, title: string, list: Placed[], workspace?: Workspace): FolderSection => {
      const sorted = sortPlaced(list, sort);
      heldPlaced(sorted, view.order);
      const key = folderKey(nodeId, wsKey);
      const folded = Boolean(view.folded[key]);
      const more = Boolean(view.more[key]);
      const shown = visibleRoots(sorted, more);
      const allInFolder = flat ? sorted : collectSubtreePlaced(sorted, delegation);
      allPlaced.push(...allInFolder);
      const focusedPlaced =
        folded && focused
          ? allInFolder.find((p) => p.nodeId === focused.nodeId && p.session.name === focused.sessionName)
          : undefined;
      return {
        key,
        nodeId,
        workspace,
        title,
        folded,
        more,
        terminals: workspace ? (termsByWs.get(workspace.name) ?? []) : [],
        roots: shown,
        hiddenCount: sorted.length - shown.length,
        totalCount: sorted.length,
        focusedRow: focusedPlaced ? treeOf(focusedPlaced, delegation, input, true) : undefined,
        aggregate: folded && online ? aggregateStatus(allInFolder.filter((p) => listed(p.session)), isUnread) : undefined,
      };
    };

    const folders = workspaces.map((ws) => makeFolder(ws.name, ws.title, byWs.get(ws.name) ?? [], ws));
    if (removed.length > 0) folders.push(makeFolder(REMOVED_WORKSPACE, REMOVED_WORKSPACE_TITLE, removed));
    return { folders, allPlaced, hasWorkspaces: workspaces.length > 0 };
  };

  if (grouping === "machine") {
    const machineNodes: MachineSection[] = visibleNodes.map((nodeId) => {
      const folded = Boolean(view.nodeFolded[nodeId]);
      const online = nodes[nodeId]!.node.state === NodeState.ONLINE;
      const { folders, allPlaced, hasWorkspaces } = buildFoldersForNode(nodeId);
      return {
        nodeId,
        folded,
        folders: narrowing ? folders.filter((f) => f.totalCount > 0) : folders,
        hasWorkspaces,
        aggregate: folded && online ? aggregateStatus(allPlaced.filter((p) => listed(p.session)), isUnread) : undefined,
      };
    });
    return { shut: view.listShut, pinned, body: { kind: "machine", nodes: machineNodes } };
  }

  if (grouping === "workspace") {
    const allFolders = visibleNodes.flatMap((nodeId) => buildFoldersForNode(nodeId).folders);
    const titleNodes = new Map<string, Set<string>>();
    for (const f of allFolders) {
      let set = titleNodes.get(f.title);
      if (!set) titleNodes.set(f.title, (set = new Set()));
      set.add(f.nodeId);
    }
    for (const f of allFolders) {
      if (titleNodes.get(f.title)!.size > 1) f.nodeSuffix = nodes[f.nodeId]!.node.title;
    }
    return {
      shut: view.listShut,
      pinned,
      body: { kind: "workspace", folders: narrowing ? allFolders.filter((f) => f.totalCount > 0) : allFolders },
    };
  }

  const makeGroup = (prefix: "time" | "status", id: string, label: string, list: Placed[], defaultFolded = false): SessionGroup => {
    const key = `${prefix}/${id}`;
    const folded = view.folded[key] ?? defaultFolded;
    const more = Boolean(view.more[key]);
    const sorted = sortPlaced(list, sort);
    heldPlaced(sorted, view.order);
    const shown = visibleRoots(sorted, more);
    return { id, key, label, folded, more, roots: shown, hiddenCount: sorted.length - shown.length, totalCount: sorted.length };
  };

  if (grouping === "time") {
    const d = new Date(now);
    const todayStart = new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
    const weekStart = todayStart - 7 * DAY_MS;
    const roots = flat ? unpinned : unpinned.filter((p) => !delegation.nested.has(sessionKey(p.nodeId, p.session.name)));
    const today: Placed[] = [];
    const week: Placed[] = [];
    const older: Placed[] = [];
    for (const p of roots) {
      const t = view.order?.get(sessionKey(p.nodeId, p.session.name))?.activity ?? timestampMs(p.session.updateTime!);
      if (t >= todayStart) today.push(p);
      else if (t >= weekStart) week.push(p);
      else older.push(p);
    }
    const groups = [
      makeGroup("time", "today", "今天", today),
      makeGroup("time", "week", "最近 7 天", week),
      makeGroup("time", "older", "更早", older),
    ].filter((g) => g.totalCount > 0);
    return { shut: view.listShut, pinned, body: { kind: "time", groups } };
  }

  const buckets: Record<StatusCat, Placed[]> = { attn: [], working: [], unread: [], idle: [] };
  for (const p of unpinned) {
    const held = view.order?.get(sessionKey(p.nodeId, p.session.name));
    buckets[held?.status ?? statusCat(p.nodeId, p.session, nodes, isUnread)].push(p);
  }
  const groups = STATUS_GROUPS.map(({ id, label }) => makeGroup("status", id, label, buckets[id], id === "idle")).filter(
    (g) => g.totalCount > 0,
  );
  return { shut: view.listShut, pinned, body: { kind: "status", groups } };
}

// Capture top-level ranks before folding or truncation. The rows themselves always use live data.
// Children are always in creation order, so they need no hold.
export type HeldOrder = Map<string, { rank: number; activity: number; status: StatusCat }>;

export function holdOrder(nodes: Record<string, NodeData>, nodeOrder: string[], sort: SessionSort, unread: SidebarInput["isUnread"]): HeldOrder {
  const order: HeldOrder = new Map();
  const all = nodeOrder.flatMap((nodeId) => Object.values(nodes[nodeId]!.sessions).map((session) => ({ nodeId, session })));
  sortPlaced(all, sort).forEach(({ nodeId, session }, rank) => {
    order.set(sessionKey(nodeId, session.name), {
      rank,
      activity: timestampMs(session.updateTime!),
      status: statusCat(nodeId, session, nodes, unread),
    });
  });
  return order;
}

function heldPlaced(list: Placed[], order: HeldOrder | undefined): Placed[] {
  if (!order) return list;
  return list.sort((a, b) => {
    const x = order.get(sessionKey(a.nodeId, a.session.name));
    const y = order.get(sessionKey(b.nodeId, b.session.name));
    if (!x && !y) return timestampMs(b.session.createTime!) - timestampMs(a.session.createTime!);
    if (!x) return -1;
    if (!y) return 1;
    return x.rank - y.rank;
  });
}
