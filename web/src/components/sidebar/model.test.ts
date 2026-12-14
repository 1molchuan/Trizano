import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";

import { NodeSchema } from "@trizano/proto/hub/v1/node";
import { SessionSchema, SessionState, type Session } from "@trizano/proto/node/v1/session";
import { TerminalSchema } from "@trizano/proto/node/v1/terminal";
import { WorkspaceSchema } from "@trizano/proto/node/v1/workspace";

import type { NodeData } from "~/state/store";

import { inactiveRoots, planArchive } from "./archive";
import { archiveUndo } from "./archiveUndo";

import {
  MAX_TREE_DEPTH,
  REMOVED_WORKSPACE,
  aggregateStatus,
  buildDelegationIndex,
  buildSidebar,
  childPriority,
  holdOrder,
  sidebarOrder,
  splitCandidates,
  subtreeStats,
  type SidebarInput,
  type SidebarSettings,
  type SidebarViewState,
  type TreeNode,
} from "./model";
import { sidebarView, useSidebarView } from "./view";

function session(id: string, workspace: string, updated: number, more: MessageInitShape<typeof SessionSchema> = {}): Session {
  return create(SessionSchema, {
    name: `sessions/${id}`,
    title: id,
    workspace,
    state: SessionState.IDLE,
    createTime: timestampFromMs(100 - updated),
    updateTime: timestampFromMs(updated),
    ...more,
  });
}

function node(id: string, workspaces: string[], sessions: Session[]): NodeData {
  return {
    node: create(NodeSchema, { name: `nodes/${id}`, title: id }),
    agents: [],
    workspaces: Object.fromEntries(
      workspaces.map((w, i) => [w, create(WorkspaceSchema, { name: w, title: w.slice("workspaces/".length), createTime: timestampFromMs(i) })]),
    ),
    sessions: Object.fromEntries(sessions.map((s) => [s.name, s])),
    terminals: {},
    browserTabs: {},
    tasks: {},
    settings: undefined,
    rateLimits: {},
  };
}

const defaultSettings: SidebarSettings = { sessionSort: "activity", sidebarGroup: "machine", hideChildSessions: false, sidebarShowChildren: 5 };
const emptyView: SidebarViewState = {
  folded: {},
  more: {},
  expandedParents: {},
  extraChildren: {},
  nodeFolded: {},
  listShut: false,
  hiddenStatuses: [],
  hiddenAgents: [],
  hiddenNodes: [],
  showArchived: false,
};
const neverUnread = () => false;
const treeIds = (list: TreeNode[]) => list.map((n) => n.placed.session.name.slice("sessions/".length));

function sidebar(
  input: Partial<Omit<SidebarInput, "settings" | "view">> & {
    nodes: Record<string, NodeData>;
    nodeOrder: string[];
    settings?: Partial<SidebarSettings>;
    view?: Partial<SidebarViewState>;
  },
) {
  return buildSidebar({
    nodes: input.nodes,
    nodeOrder: input.nodeOrder,
    settings: { ...defaultSettings, ...input.settings },
    view: { ...emptyView, ...input.view },
    focused: input.focused,
    isUnread: input.isUnread ?? neverUnread,
    now: input.now ?? 0,
  });
}

const archived = { archiveTime: timestampFromMs(1) };
const nodes = {
  a: node(
    "a",
    ["workspaces/w1", "workspaces/w2"],
    [
      session("old", "workspaces/w1", 1),
      session("new", "workspaces/w1", 9),
      session("pin", "workspaces/w2", 5, { pinned: true }),
      session("gone", "workspaces/w2", 7, archived),
      session("busy", "workspaces/w2", 3, { state: SessionState.RUNNING }),
    ],
  ),
  b: node("b", ["workspaces/w1"], [session("ask", "workspaces/w1", 4, { attention: true, pinned: true }), session("wait", "workspaces/w1", 2, { attention: true })]),
};
const order = ["a", "b"];
const ids = (list: { session: Session }[]) => list.map((p) => p.session.name.slice("sessions/".length));

function orderOf(
  input: Partial<Omit<SidebarInput, "settings" | "view">> & {
    nodes: Record<string, NodeData>;
    nodeOrder: string[];
    settings?: Partial<SidebarSettings>;
    view?: Partial<SidebarViewState>;
  },
) {
  return ids(
    sidebarOrder({
      nodes: input.nodes,
      nodeOrder: input.nodeOrder,
      settings: { ...defaultSettings, ...input.settings },
      view: { ...emptyView, ...input.view },
      focused: input.focused,
      isUnread: input.isUnread ?? neverUnread,
      now: input.now ?? 0,
    }),
  );
}

describe("sidebar model", () => {
  it("keeps side chats out of every grouping, including archived and pinned rows", () => {
    const ws = "workspaces/w";
    const data = { a: node("a", [ws], [
      session("host", ws, 1, { state: SessionState.RUNNING }),
      session("side", ws, 3, { sideSessionOf: "sessions/host", attention: true, pinned: true }),
      session("archived", ws, 2, { sideSessionOf: "sessions/host", ...archived }),
    ]) };
    for (const sidebarGroup of ["machine", "workspace", "time", "status"] as const) {
      expect(orderOf({ nodes: data, nodeOrder: ["a"], settings: { sidebarGroup }, view: { showArchived: true } })).toEqual(["host"]);
    }
    expect(ids(splitCandidates(data, ["a"], new Set()))).toEqual(["host"]);
  });

  it("walks the sidebar top to bottom, each session once", () => {
    expect(orderOf({ nodes, nodeOrder: order })).toEqual(["pin", "ask", "new", "old", "busy", "wait"]);
  });

  it("nests same-node and cross-node delegated children under their parent while lifting pinned children", () => {
    const treeNodes = {
      mac: node("mac", ["workspaces/w1"], [
        session("parent", "workspaces/w1", 10),
        session("localChild", "workspaces/w1", 9, { parent: { nodeId: "mac", session: "sessions/parent", hopCount: 0 }, state: SessionState.RUNNING }),
        session("pinnedChild", "workspaces/w1", 8, { parent: { nodeId: "mac", session: "sessions/parent", hopCount: 0 }, pinned: true }),
      ]),
      vps: node("vps", ["workspaces/w2"], [
        session("remoteChild", "workspaces/w2", 7, { parent: { nodeId: "mac", session: "sessions/parent", hopCount: 1 }, attention: true }),
      ]),
    };
    const index = buildDelegationIndex(treeNodes, ["mac", "vps"]);
    expect(ids(index.childrenByParent.get("mac/sessions/parent") ?? [])).toEqual(["remoteChild", "localChild"]);
    expect(index.nested.has("mac/sessions/pinnedChild")).toBe(false);
    expect(subtreeStats("mac/sessions/parent", index, neverUnread)).toEqual({ failed: 0, unread: 0, total: 2, running: 1, waiting: 1 });
  });

  it("keeps children newest created first under either top-level sort", () => {
    const parent = { session: "sessions/parent" };
    const mac = node("mac", ["workspaces/w"], [
      session("parent", "workspaces/w", 10),
      session("older", "workspaces/w", 9, { parent, state: SessionState.RUNNING }),
      session("newer", "workspaces/w", 7, { parent }),
      session("other", "workspaces/w", 6),
    ]);
    const input = { nodes: { mac }, nodeOrder: ["mac"] };
    expect(orderOf(input)).toEqual(["parent", "newer", "older", "other"]);
    expect(orderOf({ ...input, settings: { sessionSort: "created" } })).toEqual(["other", "parent", "newer", "older"]);
  });

  it("walks unpinned children nested under a pinned parent", () => {
    const pinnedParentNodes = {
      mac: node("mac", ["workspaces/w1"], [
        session("parent", "workspaces/w1", 10, { pinned: true }),
        session("child", "workspaces/w1", 9, { parent: { nodeId: "mac", session: "sessions/parent", hopCount: 0 } }),
      ]),
    };
    expect(
      orderOf({
        nodes: pinnedParentNodes,
        nodeOrder: ["mac"],
        view: { expandedParents: { "mac/sessions/parent": true } },
      }),
    ).toEqual(["parent", "child"]);
  });

  it("keeps delegated descendants deeper than the indent cap, in the walk and in the counts", () => {
    const chain = Array.from({ length: MAX_TREE_DEPTH + 3 }, (_, i) =>
      session(`d${i}`, "workspaces/w1", 50 - i, {
        state: i === MAX_TREE_DEPTH + 2 ? SessionState.RUNNING : SessionState.IDLE,
        ...(i > 0 ? { parent: { nodeId: "mac", session: `sessions/d${i - 1}`, hopCount: 0 } } : {}),
      }),
    );
    const deep = { mac: node("mac", ["workspaces/w1"], chain) };
    const index = buildDelegationIndex(deep, ["mac"]);
    // The running leaf at depth 5 opens every parent above it and counts towards the root.
    expect(subtreeStats("mac/sessions/d0", index, neverUnread)).toEqual({ failed: 0, unread: 0, total: MAX_TREE_DEPTH + 2, running: 1, waiting: 0 });
    expect(orderOf({ nodes: deep, nodeOrder: ["mac"] })).toEqual(chain.map((s) => s.title));
  });

  it("excludes docked terminals from sidebar folder lists", () => {
    const withTerminals: NodeData = {
      ...nodes.a,
      terminals: {
        "terminals/standalone": create(TerminalSchema, { name: "terminals/standalone", title: "zsh", workspace: "workspaces/w1" }),
        "terminals/docked": create(TerminalSchema, { name: "terminals/docked", title: "pane-zsh", workspace: "workspaces/w2", docked: true }),
      },
    };
    const res = sidebar({ nodes: { a: withTerminals }, nodeOrder: ["a"] });
    if (res.body.kind !== "machine") return;
    expect(res.body.nodes[0]!.folders[0]!.terminals.map((t) => t.name)).toEqual(["terminals/standalone"]);
    expect(res.body.nodes[0]!.folders[1]!.terminals).toEqual([]);
  });

  it("offers every listed session not already open in the split tree, most recently active first", () => {
    const many = {
      c: node("c", ["workspaces/w"], Array.from({ length: 20 }, (_, i) => session(`s${i}`, "workspaces/w", i))),
      d: node("d", ["workspaces/w"], [session("remote", "workspaces/w", 30), session("hidden", "workspaces/w", 40, archived)]),
    };
    const offered = splitCandidates(many, ["c", "d"], new Set(["c/sessions/s19", "d/sessions/remote"]));
    expect(offered).toHaveLength(19);
    expect(ids(offered).slice(0, 3)).toEqual(["s18", "s17", "s16"]);
    expect(offered.at(-1)!.session.title).toBe("s0");
  });

  it("picks collapsed folder aggregate dot priority: attention > working > unseen > none", () => {
    const idle = { nodeId: "a", session: session("idle", "workspaces/w1", 1) };
    const unseen = { nodeId: "a", session: session("unseen", "workspaces/w1", 2) };
    const working = { nodeId: "a", session: session("working", "workspaces/w1", 3, { state: SessionState.RUNNING }) };
    const attention = { nodeId: "a", session: session("ask", "workspaces/w1", 4, { attention: true }) };
    const isUnread = (_nodeId: string, s: Session) => s.name === "sessions/unseen";

    expect(aggregateStatus([], isUnread)).toBeUndefined();
    expect(aggregateStatus([idle], isUnread)).toBeUndefined();
    expect(aggregateStatus([idle, unseen], isUnread)).toBe("unseen");
    expect(aggregateStatus([unseen, working, idle], isUnread)).toBe("working");
    expect(aggregateStatus([unseen, working, attention], isUnread)).toBe("attention");
    expect(aggregateStatus([idle, attention], isUnread)).toBe("attention");
  });

  it("reports hidden descendants on the parent and lists those needing attention", () => {
    const parent = { session: "sessions/parent" };
    const ask = { session: "sessions/ask" };
    const a = node("a", ["workspaces/w"], [
      session("parent", "workspaces/w", 10),
      session("ask", "workspaces/w", 9, { parent, attention: true }),
      session("error", "workspaces/w", 8, { parent: ask, state: SessionState.FAILED }),
      session("busy", "workspaces/w", 7, { parent, state: SessionState.RUNNING }),
      session("new", "workspaces/w", 6, { parent: ask }),
    ]);
    const input = {
      nodes: { a }, nodeOrder: ["a"], settings: { hideChildSessions: true },
      isUnread: (_: string, s: Session) => s.title === "new",
    };
    const { body } = sidebar(input);
    if (body.kind !== "machine") throw new Error(body.kind);
    const root = body.nodes[0]!.folders[0]!.roots[0]!;
    expect(root.children).toHaveLength(0);
    const stats = { ...root.stats };
    expect(stats).toEqual({ total: 4, waiting: 1, failed: 1, running: 1, unread: 1 });
    expect(childPriority(stats)).toBe("waiting");
    stats.waiting = 0;
    expect(childPriority(stats)).toBe("failed");
    stats.failed = 0;
    expect(childPriority(stats)).toBe("working");
    stats.running = 0;
    expect(childPriority(stats)).toBe("completed");

    const status = sidebar({ ...input, settings: { ...input.settings, sidebarGroup: "status" } }).body;
    if (status.kind !== "status") throw new Error(status.kind);
    expect(status.groups[0]!.label).toBe("需要处理");
    expect(treeIds(status.groups[0]!.roots)).toEqual(["ask", "error"]);
  });

  it("pages the crowd's 28 children by 20 and walks just the visible rows", () => {
    const children = Array.from({ length: 28 }, (_, i) =>
      session(String(i), "workspaces/w", i, {
        parent: { session: "sessions/root" },
        state: i < 2 ? SessionState.RUNNING : SessionState.IDLE,
        attention: i === 2,
      }),
    );
    const list = [session("root", "workspaces/w", 90), ...children];
    const nodes = { mac: node("mac", ["workspaces/w"], list) };
    const input = (sidebarShowChildren: 3 | 5 | 0) => ({
      nodes, nodeOrder: ["mac"], settings: { sidebarShowChildren }, view: useSidebarView.getState(),
    });
    const root = (limit: 3 | 5 | 0) => {
      const { body } = sidebar(input(limit));
      if (body.kind !== "machine") throw new Error(body.kind);
      return body.nodes[0]!.folders[0]!.roots[0]!;
    };
    expect(root(3).hiddenCount).toBe(22);
    expect(orderOf(input(3))).toEqual(["root", "0", "1", "2", "3", "4", "5"]);
    sidebarView.showChildren("mac/sessions/root", true);
    expect(root(3).hiddenCount).toBe(2);
    expect(orderOf(input(3))).toHaveLength(27);
    sidebarView.showChildren("mac/sessions/root", true);
    expect(root(3)).toMatchObject({ hiddenCount: 0, paged: true });
    expect(orderOf(input(3))).toEqual(list.map((s) => s.title));
    sidebarView.showChildren("mac/sessions/root", false);
    expect(root(3).hiddenCount).toBe(22);
    expect(root(5).hiddenCount).toBe(20);
    expect(root(0).paged).toBe(false);
    expect(orderOf(input(0))).toEqual(list.map((s) => s.title));
  });

  it("keeps important branches at each level including the focused path", () => {
    const list = [session("root", "workspaces/w", 50)];
    for (const p of ["root", "root7"]) {
      for (let i = 0; i < 8; i++) {
        list.push(session(p + i, "workspaces/w", i, { parent: { session: "sessions/" + p } }));
      }
    }
    list[5]!.state = SessionState.FAILED;
    list.push(session("wait", "workspaces/w", 8, { parent: { session: "sessions/root5" }, attention: true }));
    const input = {
      nodes: { a: node("a", ["workspaces/w"], list) },
      nodeOrder: ["a"],
      focused: { nodeId: "a", sessionName: "sessions/root77" },
      settings: { sidebarShowChildren: 3 as const },
      isUnread: (_: string, s: Session) => s.title === "root6",
    };
    expect(orderOf(input)).toEqual(["root", "root0", "root1", "root2", "root4", "root5", "wait", "root6", "root7", "root70", "root71", "root72", "root77"]);
    const { body } = sidebar(input);
    if (body.kind !== "machine") throw new Error(body.kind);
    const root = body.nodes[0]!.folders[0]!.roots[0]!;
    expect(root.hiddenCount).toBe(1);
    expect(root.children[6]!.hiddenCount).toBe(4);
  });

  it("machine: keeps nested children out of roots, caps at six with hidden count, and lists all when more is open", () => {
    const many = {
      a: node("a", ["workspaces/w1"], [
        ...Array.from({ length: 8 }, (_, i) => session(`r${i}`, "workspaces/w1", 20 - i)),
        session("child", "workspaces/w1", 99, { parent: { nodeId: "a", session: "sessions/r0", hopCount: 0 } }),
      ]),
    };
    const capped = sidebar({ nodes: many, nodeOrder: ["a"] });
    expect(capped.body.kind).toBe("machine");
    if (capped.body.kind !== "machine") return;
    const folder = capped.body.nodes[0]!.folders[0]!;
    expect(treeIds(folder.roots)).toEqual(["r0", "r1", "r2", "r3", "r4", "r5"]);
    expect(folder.hiddenCount).toBe(2);
    expect(treeIds(folder.roots[0]!.children)).toEqual(["child"]);

    const expanded = sidebar({ nodes: many, nodeOrder: ["a"], view: { more: { "a/workspaces/w1": true } } });
    if (expanded.body.kind !== "machine") return;
    expect(treeIds(expanded.body.nodes[0]!.folders[0]!.roots)).toEqual(["r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7"]);
    expect(expanded.body.nodes[0]!.folders[0]!.hiddenCount).toBe(0);
  });

  it("keeps important roots past six in order and counts only hidden rows", () => {
    const list = Array.from({ length: 14 }, (_, i) => session(String(i), "workspaces/w", 30 - i));
    list[6]!.state = SessionState.RUNNING;
    list[8]!.attention = true;
    list[9]!.state = SessionState.FAILED;
    list.push(
      session("child", "workspaces/w", 1, { parent: { session: "sessions/12" } }),
      session("error", "workspaces/w", 2, { parent: { session: "sessions/13" }, state: SessionState.FAILED }),
    );
    const input = {
      nodes: { a: node("a", ["workspaces/w"], list) },
      nodeOrder: ["a"],
      isUnread: (_: string, s: Session) => s.title === "10",
    };
    const { body } = sidebar({ ...input, focused: { nodeId: "a", sessionName: "sessions/11" } });
    if (body.kind !== "machine") throw new Error(body.kind);
    const folder = body.nodes[0]!.folders[0]!;
    expect(folder.hiddenCount).toBe(2);
    expect(treeIds(folder.roots)).toEqual(["0", "1", "2", "3", "4", "5", "6", "8", "9", "10", "11", "13"]);

    const time = {
      ...input, settings: { sidebarGroup: "time" as const },
      focused: { nodeId: "a", sessionName: "sessions/child" },
    };
    const groups = sidebar(time).body;
    if (groups.kind !== "time") throw new Error(groups.kind);
    expect(groups.groups[0]!.hiddenCount).toBe(2);
    expect(orderOf(time)).toEqual(["0", "1", "2", "3", "4", "5", "6", "8", "9", "10", "12", "child", "13"]);
  });

  it("workspace: suffixes workspaces whose title appears on another listed machine, leaving unique titles bare", () => {
    const res = sidebar({
      nodes: {
        kvm: node("kvm", ["workspaces/demo", "workspaces/notes"], []),
        mac: node("mac", ["workspaces/trizano", "workspaces/notes"], []),
      },
      nodeOrder: ["kvm", "mac"],
      settings: { sidebarGroup: "workspace" },
    });
    expect(res.body.kind).toBe("workspace");
    if (res.body.kind !== "workspace") return;
    expect(res.body.folders.map((f) => [f.nodeId, f.title, f.nodeSuffix])).toEqual([
      ["kvm", "demo", undefined],
      ["kvm", "notes", "kvm"],
      ["mac", "trizano", undefined],
      ["mac", "notes", "mac"],
    ]);
  });

  it("time: buckets root sessions against local midnight and seven days prior", () => {
    const now = new Date(2026, 4, 15, 14, 30, 0).getTime();
    const midnight = new Date(2026, 4, 15, 0, 0, 0).getTime();
    const day = 86_400_000;
    const timeNodes = {
      a: node("a", ["workspaces/w1"], [
        session("justAfter", "workspaces/w1", midnight + 1),
        session("atMidnight", "workspaces/w1", midnight),
        session("justBefore", "workspaces/w1", midnight - 1),
        session("within7d", "workspaces/w1", midnight - 7 * day),
        session("past7d", "workspaces/w1", midnight - 7 * day - 1),
      ]),
    };
    const res = sidebar({ nodes: timeNodes, nodeOrder: ["a"], settings: { sidebarGroup: "time" }, now });
    expect(res.body.kind).toBe("time");
    if (res.body.kind !== "time") return;
    expect(res.body.groups.map((g) => [g.id, treeIds(g.roots)])).toEqual([
      ["today", ["justAfter", "atMidnight"]],
      ["week", ["justBefore", "within7d"]],
      ["older", ["past7d"]],
    ]);
  });

  it("status: buckets every session flatly by its statusCat and folds idle by default", () => {
    const statusNodes = {
      a: node("a", ["workspaces/w1"], [
        session("runParent", "workspaces/w1", 10, { state: SessionState.RUNNING }),
        session("childAttnUnderRun", "workspaces/w1", 9, {
          attention: true,
          parent: { nodeId: "a", session: "sessions/runParent", hopCount: 0 },
        }),
        session("topAttn", "workspaces/w1", 8, { attention: true }),
        session("childFailed", "workspaces/w1", 7, {
          state: SessionState.FAILED,
          parent: { nodeId: "a", session: "sessions/runParent", hopCount: 0 },
        }),
        session("childUnread", "workspaces/w1", 6, {
          parent: { nodeId: "a", session: "sessions/runParent", hopCount: 0 },
        }),
        session("idle", "workspaces/w1", 5),
      ]),
    };
    const res = sidebar({
      nodes: statusNodes,
      nodeOrder: ["a"],
      settings: { sidebarGroup: "status" },
      isUnread: (_n, s) => s.name === "sessions/childUnread",
    });
    expect(res.body.kind).toBe("status");
    if (res.body.kind !== "status") return;
    expect(res.body.groups.map((g) => [g.id, g.folded, treeIds(g.roots)])).toEqual([
      ["attn", false, ["topAttn", "childFailed"]],
      ["working", false, ["runParent", "childAttnUnderRun"]],
      ["unread", false, ["childUnread"]],
      ["idle", true, ["idle"]],
    ]);
  });

  it("filters: flattens on status filter, hides hidden machines, and puts orphaned archived sessions in removed workspace", () => {
    const filterNodes = {
      a: node("a", ["workspaces/w1"], [
        session("idleParent", "workspaces/w1", 10),
        session("runChild", "workspaces/w1", 9, {
          state: SessionState.RUNNING,
          parent: { nodeId: "a", session: "sessions/idleParent", hopCount: 0 },
        }),
        session("keptArchived", "workspaces/w1", 8, archived),
        session("orphanArchived", "workspaces/deleted", 7, archived),
      ]),
      b: node("b", ["workspaces/w2"], [session("bRun", "workspaces/w2", 6, { state: SessionState.RUNNING })]),
    };

    const statusFiltered = sidebar({
      nodes: filterNodes,
      nodeOrder: ["a", "b"],
      view: { hiddenStatuses: ["idle"] },
    });
    expect(statusFiltered.body.kind).toBe("machine");
    if (statusFiltered.body.kind !== "machine") return;
    expect(treeIds(statusFiltered.body.nodes[0]!.folders[0]!.roots)).toEqual(["runChild"]);
    expect(statusFiltered.body.nodes[0]!.folders[0]!.roots[0]!.children).toEqual([]);

    const nodeHidden = sidebar({
      nodes: filterNodes,
      nodeOrder: ["a", "b"],
      view: { hiddenNodes: ["b"] },
    });
    if (nodeHidden.body.kind !== "machine") return;
    expect(nodeHidden.body.nodes.map((m) => m.nodeId)).toEqual(["a"]);

    const withArchived = sidebar({
      nodes: filterNodes,
      nodeOrder: ["a"],
      view: { showArchived: true },
    });
    if (withArchived.body.kind !== "machine") return;
    expect(
      withArchived.body.nodes[0]!.folders.map((f) => [f.key, f.title, treeIds(f.roots)]),
    ).toEqual([
      ["a/workspaces/w1", "w1", ["idleParent", "keptArchived"]],
      [`a/${REMOVED_WORKSPACE}`, "已移除的工作区", ["orphanArchived"]],
    ]);
  });

  it("sidebarOrder: matches screen order across parent collapse, folded workspace focused row, and listShut", () => {
    const orderNodes = {
      a: node("a", ["workspaces/w1", "workspaces/w2"], [
        session("parent", "workspaces/w1", 20),
        session("child", "workspaces/w1", 19, { parent: { nodeId: "a", session: "sessions/parent", hopCount: 0 } }),
        session("other", "workspaces/w1", 18),
        session("w2s", "workspaces/w2", 10),
      ]),
    };

    // Collapsed parent skips child; expanded parent includes child right after parent.
    expect(orderOf({ nodes: orderNodes, nodeOrder: ["a"] })).toEqual(["parent", "other", "w2s"]);
    expect(
      orderOf({
        nodes: orderNodes,
        nodeOrder: ["a"],
        view: { expandedParents: { "a/sessions/parent": true } },
      }),
    ).toEqual(["parent", "child", "other", "w2s"]);

    // Folded workspace contributes nothing when unfocused, and only the focused session (even nested) when focused.
    expect(
      orderOf({
        nodes: orderNodes,
        nodeOrder: ["a"],
        view: { folded: { "a/workspaces/w1": true } },
      }),
    ).toEqual(["w2s"]);
    expect(
      orderOf({
        nodes: orderNodes,
        nodeOrder: ["a"],
        view: { folded: { "a/workspaces/w1": true } },
        focused: { nodeId: "a", sessionName: "sessions/child" },
      }),
    ).toEqual(["child", "w2s"]);

    // Shut list contributes nothing.
    expect(orderOf({ nodes: orderNodes, nodeOrder: ["a"], view: { listShut: true } })).toEqual([]);
  });
});

it("orders by human prompt, using creation when absent", () => {
  const ws = "workspaces/w";
  const a = node("a", [ws], [session("older", ws, 90), session("sent", ws, 80, { lastPromptTime: timestampFromMs(150) }), session("newer", ws, 30)]);
  const rows = sidebarOrder({ nodes: { a }, nodeOrder: ["a"], settings: { ...defaultSettings, sessionSort: "prompt" }, view: emptyView, isUnread: neverUnread, now: 0 });
  expect(rows.map((p) => p.session.title)).toEqual(["sent", "newer", "older"]);
});

it("holds ranks with live content, adds new sessions, drops missing ones and releases", () => {
  const ws = "workspaces/w";
  const b = session("b", ws, 20);
  const initial = node("a", [ws], [session("a", ws, 10), b, session("gone", ws, 5)]);
  const order = holdOrder({ a: initial }, ["a"], "activity", neverUnread);
  const a = node("a", [ws], [session("a", ws, 70, { state: SessionState.RUNNING }), b, session("new", ws, 40)]);
  const input = { nodes: { a }, nodeOrder: ["a"], settings: defaultSettings, view: emptyView, isUnread: neverUnread, now: 0 };
  const rows = sidebarOrder({ ...input, view: { ...emptyView, order } });
  expect(rows.map((p) => p.session.title)).toEqual(["new", "b", "a"]);
  expect(rows[2]!.session.state).toBe(SessionState.RUNNING);
  expect(sidebarOrder(input).map((p) => p.session.title)).toEqual(["a", "new", "b"]);
});

it("archives a tree as one undo, skipping running descendants, or just the parent", () => {
  const ws = "workspaces/w";
  const root = session("root", ws, 10);
  const parent = { session: root.name };
  const nodes = {
    a: node("a", [ws], [root, session("child", ws, 10, { parent }), session("busy", ws, 10, { parent, state: SessionState.RUNNING })]),
    b: node("b", [ws], [session("deep", ws, 10, { parent: { nodeId: "a", session: "sessions/child" } })]),
  };
  const roots = [{ nodeId: "a", session: root }];
  const plan = planArchive(nodes, roots);
  expect(plan.targets.map((p) => p.session.title)).toEqual(["deep", "child", "root"]);
  expect(plan.skipped).toContain("1 个仍在运行");
  expect(planArchive(nodes, roots, "only").targets).toEqual(roots);
  archiveUndo.offerBatch(plan.targets);
  expect(archiveUndo.take()?.batch).toEqual(plan.targets);
  expect(archiveUndo.take()).toBeNull();
});

it("includes exactly seven days of inactivity but excludes running, waiting, pinned and nested sessions", () => {
  const ws = "workspaces/w";
  const a = node("a", [ws], [
    session("week", ws, 100),
    session("recent", ws, 101),
    session("running", ws, 1, { state: SessionState.RUNNING }),
    session("waiting", ws, 2, { attention: true }),
    session("pinned", ws, 3, { pinned: true }),
    session("child", ws, 4, { parent: { session: "sessions/week" } }),
    session("old", ws, 5),
  ]);
  expect(inactiveRoots({ a }, "a", ws, 100 + 7 * 86_400_000).map((p) => p.session.title)).toEqual(["week", "old"]);
});
