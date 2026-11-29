import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { describe, expect, it } from "vitest";

import { NodeSchema } from "@molchuan/proto/hub/v1/node";
import { SessionSchema, SessionState, type Session } from "@molchuan/proto/node/v1/session";
import { WorkspaceSchema } from "@molchuan/proto/node/v1/workspace";

import type { NodeData } from "~/state/store";

import { activitySessions, allSessions, buildDelegationIndex, byWorkspace, shelves, sidebarOrder, subtreeStats } from "./model";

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
    node: create(NodeSchema, { name: `nodes/${id}` }),
    agents: [],
    workspaces: Object.fromEntries(
      workspaces.map((w, i) => [w, create(WorkspaceSchema, { name: w, createTime: timestampFromMs(i) })]),
    ),
    sessions: Object.fromEntries(sessions.map((s) => [s.name, s])),
    terminals: {},
    tasks: {},
    settings: undefined,
  };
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

describe("sidebar model", () => {
  it("shelves pinned sessions, then running ones not pinned", () => {
    const { pinned, running } = shelves(allSessions(nodes, order), "activity", true);
    expect(ids(pinned)).toEqual(["pin", "ask"]);
    expect(ids(running)).toEqual(["busy", "wait"]);
    expect(shelves(allSessions(nodes, order), "activity", false).running).toEqual([]);
  });

  it("lists each workspace's unpinned, unarchived sessions in the chosen order", () => {
    const groups = byWorkspace(nodes.a, "activity");
    expect(groups.get("workspaces/w1")!.map((s) => s.name)).toEqual(["sessions/new", "sessions/old"]);
    expect(groups.get("workspaces/w2")!.map((s) => s.name)).toEqual(["sessions/busy"]);
    expect(byWorkspace(nodes.a, "created").get("workspaces/w1")!.map((s) => s.name)).toEqual(["sessions/old", "sessions/new"]);
  });

  const view = { query: "", folded: {}, more: {} };

  it("walks the sidebar top to bottom, each session once", () => {
    expect(ids(sidebarOrder(nodes, order, "activity", true, view))).toEqual(["pin", "ask", "busy", "wait", "new", "old"]);
    expect(ids(sidebarOrder(nodes, order, "activity", false, view))).toEqual(["pin", "ask", "new", "old", "busy", "wait"]);
  });

  it("walks only what the sidebar shows: past folded workspaces, the first six of each, or the matches of a search", () => {
    const many = { c: node("c", ["workspaces/w"], Array.from({ length: 8 }, (_, i) => session(`s${i}`, "workspaces/w", 20 - i))) };
    expect(ids(sidebarOrder(many, ["c"], "activity", true, view))).toEqual(["s0", "s1", "s2", "s3", "s4", "s5"]);
    expect(ids(sidebarOrder(many, ["c"], "activity", true, { ...view, more: { "c/workspaces/w": true } }))).toHaveLength(8);
    expect(ids(sidebarOrder(nodes, order, "activity", false, { ...view, folded: { "a/workspaces/w1": true } }))).toEqual([
      "pin",
      "ask",
      "busy",
      "wait",
    ]);
    const folded = { "c/workspaces/w": true };
    expect(ids(sidebarOrder(many, ["c"], "activity", true, { query: " S7 ", folded, more: {} }))).toEqual(["s7"]);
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
    const index = buildDelegationIndex(treeNodes, ["mac", "vps"], "activity");
    expect(ids(index.childrenByParent.get("mac/sessions/parent") ?? [])).toEqual(["localChild", "remoteChild"]);
    expect(index.nested.has("mac/sessions/pinnedChild")).toBe(false);
    expect(subtreeStats("mac/sessions/parent", index)).toEqual({ total: 2, running: 1, waiting: 1 });
  });

  it("walks unpinned children nested under a pinned parent", () => {
    const pinnedParentNodes = {
      mac: node("mac", ["workspaces/w1"], [
        session("parent", "workspaces/w1", 10, { pinned: true }),
        session("child", "workspaces/w1", 9, { parent: { nodeId: "mac", session: "sessions/parent", hopCount: 0 } }),
      ]),
    };
    expect(
      ids(
        sidebarOrder(pinnedParentNodes, ["mac"], "activity", false, {
          ...view,
          expandedParents: { "mac/sessions/parent": true },
        }),
      ),
    ).toEqual(["parent", "child"]);
  });

  it("ranks activity sessions by waiting > running > unread", () => {
    const act = activitySessions(nodes, order, "", (_n, s) => s.name === "sessions/new");
    expect(ids(act)).toEqual(["ask", "wait", "busy", "new"]);
  });
});
