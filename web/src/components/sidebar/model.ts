// Which sessions the sidebar lists, where and in what order: the pinned and
// running shelves across machines, delegation parent-child trees, activity
// triage list, and each workspace's own sessions.

import { timestampMs } from "@bufbuild/protobuf/wkt";

import { NodeState } from "@trizano/proto/hub/v1/node";
import { SessionState, type Session } from "@trizano/proto/node/v1/session";
import type { Terminal } from "@trizano/proto/node/v1/terminal";
import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { hasActiveParent } from "~/lib/notifications";
import type { DeviceSettings } from "~/lib/settings";
import type { NodeData } from "~/state/store";

import { folderKey, type SidebarView } from "./view";

export type SessionSort = DeviceSettings["sessionSort"];
export type SidebarGroup = DeviceSettings["sidebarGroup"];

export interface SidebarSettings {
  sessionSort: SessionSort;
  sidebarGroup: SidebarGroup;
  hideChildSessions: boolean;
}

export type SidebarViewState = Pick<
  SidebarView,
  "folded" | "more" | "expandedParents" | "nodeFolded" | "listShut" | "hiddenStatuses" | "hiddenAgents" | "hiddenNodes" | "showArchived"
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

/** A workspace lists this many top-level sessions until 显示更多 is clicked. */
export const SHOWN = 6;
/** Deepest indent of a delegated child; deeper descendants still show, at this indent. */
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

/** The shelf above the machines: pinned sessions from every machine. */
export function shelves(all: Placed[], sort: SessionSort): { pinned: Placed[] } {
  return {
    pinned: sortPlaced(
      all.filter((p) => p.session.pinned),
      sort,
    ),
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

/** The lists whose items' titles hold query, which is trimmed; the others go. */
export function matching<T extends { title: string }>(groups: Map<string, T[]>, query: string): Map<string, T[]> {
  if (!query) return groups;
  return new Map(
    [...groups]
      .map(([ws, list]) => [ws, list.filter((x) => matchesQuery(x.title, query))] as const)
      .filter(([, list]) => list.length > 0),
  );
}

/**
 * What a machine's folder lists: its top-level sessions and live terminals by
 * workspace, and the workspaces it shows. A search keeps only the matches and
 * the workspaces holding them, so a machine with none shows nothing.
 */
export function nodeFolderLists(nodeId: string, data: NodeData, sort: SessionSort, query: string, nested: Set<string>) {
  const workspaces = sortedWorkspaces(data);
  const grouped = byWorkspace(data, sort);
  const sessions = query
    ? matching(grouped, query)
    : new Map([...grouped].map(([ws, list]) => [ws, list.filter((s) => !nested.has(sessionKey(nodeId, s.name)))] as const));
  const terminals = matching(
    groupByWorkspace(
      Object.values(data.terminals)
        .filter((t) => !t.docked)
        .sort((a, b) => (a.createTime ? timestampMs(a.createTime) : 0) - (b.createTime ? timestampMs(b.createTime) : 0)),
    ),
    query,
  );
  const shown = query ? workspaces.filter((ws) => sessions.has(ws.name) || terminals.has(ws.name)) : workspaces;
  return { workspaces, sessions, terminals, shown };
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
  /** Counts over every descendant in children, however deep. */
  stats: ChildStats;
  /** The children show under it. */
  open: boolean;
}

/**
 * The tree under a session: children open on their own while any descendant
 * runs or waits, until opened or shut by hand. flat lists it alone.
 */
export function treeOf(placed: Placed, index: DelegationIndex, expanded: Record<string, boolean>, flat: boolean): TreeNode {
  const key = sessionKey(placed.nodeId, placed.session.name);
  const children = flat ? [] : (index.childrenByParent.get(key) ?? []).map((c) => treeOf(c, index, expanded, false));
  const stats = subtreeStats(key, index);
  return { placed, children, stats, open: children.length > 0 && (expanded[key] ?? (stats.running > 0 || stats.waiting > 0)) };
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

/** Aggregates total, running, and waiting counts across the whole descendant subtree, however deep. */
export function subtreeStats(parentKey: string, index: DelegationIndex): ChildStats {
  const kids = index.childrenByParent.get(parentKey);
  if (!kids || kids.length === 0) return { total: 0, running: 0, waiting: 0 };
  let total = 0;
  let running = 0;
  let waiting = 0;
  for (const k of kids) {
    total += 1;
    if (k.session.attention) waiting += 1;
    else if (k.session.state === SessionState.RUNNING) running += 1;
    const sub = subtreeStats(sessionKey(k.nodeId, k.session.name), index);
    total += sub.total;
    running += sub.running;
    waiting += sub.waiting;
  }
  return { total, running, waiting };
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

export interface ActivityGroups {
  /** Waiting for approval/input or currently running. */
  working: Placed[];
  /** Finished turns not yet viewed on this device. */
  completed: Placed[];
}

/**
 * Splits the activity view into two distinct sections — active work (waiting or
 * running) and unseen completed sessions — each ordered by urgency then recency.
 */
export function activityGroups(
  nodes: Record<string, NodeData>,
  nodeOrder: string[],
  query: string,
  isUnread?: (nodeId: string, session: Session) => boolean,
): ActivityGroups {
  const q = query.trim();
  const working: Placed[] = [];
  const completed: Placed[] = [];
  const urgency = (p: Placed): number => {
    if (p.session.attention && !hasActiveParent(p.nodeId, p.session, nodes)) return 0;
    if (p.session.attention || p.session.state === SessionState.RUNNING) return 1;
    if (isUnread?.(p.nodeId, p.session)) return 2;
    return 3;
  };
  for (const p of allSessions(nodes, nodeOrder)) {
    if (q && !matchesQuery(p.session.title, q)) continue;
    const u = urgency(p);
    if (u < 2) working.push(p);
    else if (u === 2) completed.push(p);
  }
  working.sort((a, b) => urgency(a) - urgency(b) || timeOf(b.session, "activity") - timeOf(a.session, "activity"));
  completed.sort((a, b) => timeOf(b.session, "activity") - timeOf(a.session, "activity"));
  return { working, completed };
}

/**
 * The sessions as the sidebar shows them top to bottom, each once: what the
 * previous and next session commands walk.
 */
export function sidebarOrder(
  nodes: Record<string, NodeData>,
  nodeOrder: string[],
  sort: SessionSort,
  view: Pick<SidebarView, "query" | "folded" | "more"> & Partial<Pick<SidebarView, "expandedParents">>,
  hideChildSessions = false,
): Placed[] {
  const query = view.query.trim();
  const found = (s: Session) => matchesQuery(s.title, query);
  const index = buildDelegationIndex(nodes, nodeOrder, sort);
  const { pinned } = shelves(
    allSessions(nodes, nodeOrder).filter(
      (p) => found(p.session) && (!hideChildSessions || query !== "" || !index.nested.has(sessionKey(p.nodeId, p.session.name))),
    ),
    sort,
  );
  const expanded = view.expandedParents ?? {};

  const walkTree = (placed: Placed): Placed[] => {
    const k = sessionKey(placed.nodeId, placed.session.name);
    const out: Placed[] = [placed];
    if (hideChildSessions && !query) return out;
    const kids = index.childrenByParent.get(k) ?? [];
    const stats = subtreeStats(k, index);
    const open = expanded[k] ?? (stats.running > 0 || stats.waiting > 0);
    if (!open && !query) return out;
    for (const child of kids) out.push(...walkTree(child));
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
      return shown.flatMap((session) => (query ? [{ nodeId, session }] : walkTree({ nodeId, session })));
    });
  });
  const pinnedWalk = query ? pinned : pinned.flatMap((p) => walkTree(p));
  return [...pinnedWalk, ...rest];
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
  const delegation = buildDelegationIndex(nodes, visibleNodes, sort);

  const passes = (p: Placed): boolean => {
    if (!view.showArchived && !listed(p.session)) return false;
    if (hideChildSessions && delegation.nested.has(sessionKey(p.nodeId, p.session.name))) return false;
    if (hiddenAgents.size > 0 && hiddenAgents.has(p.session.agent)) return false;
    if (hiddenStatuses.size > 0 && hiddenStatuses.has(statusCat(p.nodeId, p.session, nodes, isUnread))) return false;
    return true;
  };

  const allPassing: Placed[] = visibleNodes.flatMap((nodeId) =>
    Object.values(nodes[nodeId]!.sessions)
      .map((session) => ({ nodeId, session }))
      .filter(passes),
  );

  const flat = narrowing || hideChildSessions || grouping === "status";
  const makeTree = (p: Placed) => treeOf(p, delegation, view.expandedParents, flat);
  const pinned = sortPlaced(allPassing.filter((p) => p.session.pinned), sort).map(makeTree);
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
      const key = folderKey(nodeId, wsKey);
      const folded = Boolean(view.folded[key]);
      const more = Boolean(view.more[key]);
      const shown = (more ? sorted : sorted.slice(0, SHOWN)).map(makeTree);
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
        focusedRow: focusedPlaced
          ? { placed: focusedPlaced, children: [], stats: { total: 0, running: 0, waiting: 0 }, open: false }
          : undefined,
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
    const shown = (more ? sorted : sorted.slice(0, SHOWN)).map(makeTree);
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
      const t = timestampMs(p.session.updateTime!);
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
  for (const p of unpinned) buckets[statusCat(p.nodeId, p.session, nodes, isUnread)].push(p);
  const groups = STATUS_GROUPS.map(({ id, label }) => makeGroup("status", id, label, buckets[id], id === "idle")).filter(
    (g) => g.totalCount > 0,
  );
  return { shut: view.listShut, pinned, body: { kind: "status", groups } };
}
