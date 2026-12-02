import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { Code, ConnectError } from "@connectrpc/connect";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { EventSchema as HubEventSchema } from "@molchuan/proto/hub/v1/event";
import { NodeSchema, NodeState, type Node } from "@molchuan/proto/hub/v1/node";
import { EventSchema as NodeEventSchema } from "@molchuan/proto/node/v1/event";
import { SessionSchema } from "@molchuan/proto/node/v1/session";

import { resetAppStore, useAppStore } from "./store";
import { runSync } from "./sync";

/** A hub that sends its events after `since` as they come, and nodes that hold one session each unless away. */
const rpc = vi.hoisted(() => ({ events: [] as { seq: bigint }[], nodes: [] as unknown[], away: new Set<string>(), watched: [] as bigint[] }));

vi.mock("~/rpc/client", async () => {
  const { create } = await import("@bufbuild/protobuf");
  const { SessionSchema } = await import("@molchuan/proto/node/v1/session");
  return {
    hub: {
      events: {
        async *watch({ since }: { since: bigint }, { signal }: { signal: AbortSignal }) {
          rpc.watched.push(since);
          for (let sent = 0; !signal.aborted; await new Promise((resolve) => setTimeout(resolve, 2))) {
            while (sent < rpc.events.length) {
              const event = rpc.events[sent++]!;
              if (event.seq > since) yield { event };
            }
          }
        },
      },
      nodes: {
        listNodes: async () => ({ nodes: rpc.nodes }),
        listNodeEnrollments: async () => ({ enrollments: [] }),
      },
      devices: { listPairings: async () => ({ pairings: [] }) },
    },
    nodeApi: (nodeId: string) => {
      const answer = <T>(value: T) => async () => {
        if (rpc.away.has(nodeId)) throw new ConnectError(`${nodeId} 不在线`, Code.Unavailable);
        return value;
      };
      return {
        agents: { listAgents: answer({ agents: [] }) },
        workspaces: { listWorkspaces: answer({ workspaces: [] }) },
        sessions: {
          listSessions: answer({ sessions: [create(SessionSchema, { name: "sessions/held", title: `held by ${nodeId}` })] }),
          listTasks: answer({ tasks: [] }),
        },
        terminals: { listTerminals: answer({ terminals: [] }) },
        system: { getSettings: answer({ settings: undefined }) },
      };
    },
  };
});

const node = (id: string, state: NodeState): Node => create(NodeSchema, { name: `nodes/${id}`, state });
const hubEvent = (seq: bigint, kind: MessageInitShape<typeof HubEventSchema>["kind"]) => create(HubEventSchema, { seq, kind });
const nodeEvent = (seq: bigint, id: string, kind: MessageInitShape<typeof NodeEventSchema>["kind"]) =>
  hubEvent(seq, { case: "nodeEvent", value: { node: `nodes/${id}`, event: create(NodeEventSchema, { kind }) } });
const sessions = (id: string) => Object.values(useAppStore.getState().nodes[id]?.sessions ?? {}).map((s) => s.title);

describe("a node the store is behind", () => {
  beforeEach(() => {
    resetAppStore();
    rpc.away.clear();
    rpc.watched = [];
  });

  it("does not hold up the other nodes' events when it cannot be reloaded", async () => {
    // The vps daemon restarted, so it is to be reloaded, but it is away again by then.
    rpc.away.add("vps");
    rpc.events = [
      hubEvent(1n, { case: "hello", value: { resumed: true } }),
      hubEvent(2n, { case: "node", value: { node: node("local", NodeState.ONLINE) } }),
      hubEvent(3n, { case: "node", value: { node: node("vps", NodeState.ONLINE) } }),
      nodeEvent(4n, "vps", { case: "hello", value: { resumed: false } }),
      hubEvent(5n, { case: "node", value: { node: node("vps", NodeState.OFFLINE) } }),
      nodeEvent(6n, "local", { case: "session", value: { session: create(SessionSchema, { name: "sessions/s1", title: "local work" }) } }),
    ];
    const sync = new AbortController();
    void runSync(sync.signal);
    await vi.waitFor(() => expect(sessions("local")).toEqual(["local work"]));
    expect(rpc.watched).toEqual([0n]);

    // Back, it says hello: whatever it could replay, the store never had its state.
    rpc.away.clear();
    rpc.events.push(
      hubEvent(7n, { case: "node", value: { node: node("vps", NodeState.ONLINE) } }),
      nodeEvent(8n, "vps", { case: "hello", value: { resumed: true } }),
    );
    await vi.waitFor(() => expect(sessions("vps")).toEqual(["held by vps"]));
    expect(rpc.watched).toEqual([0n]);
    sync.abort();
  });

  it("is loaded once it is back, when all was reloaded while it was away", async () => {
    rpc.nodes = [node("vps", NodeState.CONNECTING)];
    rpc.events = [
      hubEvent(10n, { case: "hello", value: { resumed: false } }),
      hubEvent(11n, { case: "node", value: { node: node("vps", NodeState.ONLINE) } }),
      nodeEvent(12n, "vps", { case: "hello", value: { resumed: true } }),
    ];
    const sync = new AbortController();
    void runSync(sync.signal);
    await vi.waitFor(() => expect(sessions("vps")).toEqual(["held by vps"]));
    sync.abort();
  });
});
