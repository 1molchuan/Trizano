import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";

import { EventSchema as HubEventSchema } from "@molchuan/proto/hub/v1/event";
import { NodeSchema } from "@molchuan/proto/hub/v1/node";
import { EventSchema as NodeEventSchema } from "@molchuan/proto/node/v1/event";
import { ItemSchema } from "@molchuan/proto/node/v1/item";
import { GetSessionViewResponseSchema, SessionSchema, TaskSchema, TaskState } from "@molchuan/proto/node/v1/session";

import { showTimeline, useAppStore, type NodeData } from "./store";
import { loadTimeline, openTimeline, runSync } from "./sync";

const rpc = vi.hoisted(() => {
  let answer: (view: unknown) => void = () => {};
  return {
    view: new Promise<unknown>((resolve) => (answer = resolve)),
    answer: (view: unknown) => answer(view),
    events: [] as unknown[],
    viewed: [] as string[],
    lastTurns: [] as number[],
    sessions: [] as unknown[],
  };
});

vi.mock("~/rpc/client", () => ({
  hub: {
    events: {
      async *watch(_req: unknown, { signal }: { signal: AbortSignal }) {
        for (const event of rpc.events) yield { event };
        await new Promise((_, reject) => signal.addEventListener("abort", reject));
      },
    },
  },
  nodeApi: () => ({
    agents: { listAgents: async () => ({ agents: [] }) },
    workspaces: { listWorkspaces: async () => ({ workspaces: [] }) },
    sessions: {
      getSessionView: ({ name, lastTurns }: { name: string; lastTurns: number }) => {
        rpc.viewed.push(name);
        rpc.lastTurns.push(lastTurns);
        return rpc.view;
      },
      listSessions: async () => ({ sessions: rpc.sessions }),
      listTasks: async () => ({ tasks: [] }),
    },
    terminals: { listTerminals: async () => ({ terminals: [] }) },
    system: { getSettings: async () => ({ settings: undefined }) },
  }),
}));

const name = "sessions/s1";
const nodeData = (): NodeData => ({
  node: create(NodeSchema, { name: "nodes/n1" }),
  agents: [],
  workspaces: {},
  sessions: {},
  terminals: {},
  tasks: {},
  settings: undefined,
});
const hello = (seq: bigint) => create(HubEventSchema, { seq, kind: { case: "hello", value: { resumed: true } } });
const text = (id: string, t: string) => create(ItemSchema, { id, turn: "t1", body: { case: "text", value: { text: t } } });
const nodeEvent = (seq: bigint, kind: MessageInitShape<typeof NodeEventSchema>["kind"]) =>
  create(HubEventSchema, { seq, kind: { case: "nodeEvent", value: { node: "nodes/n1", event: create(NodeEventSchema, { kind }) } } });
/** The hello a node's events start with. */
const nodeHello = (resumed: boolean) => nodeEvent(0n, { case: "hello", value: { resumed } });

describe("loadTimeline", () => {
  it("applies the events that arrive while the timeline is fetched", async () => {
    useAppStore.setState({ nodes: { n1: nodeData() } });
    // The hello comes last, so the stream is live once both timeline events are in.
    rpc.events = [
      nodeHello(true),
      nodeEvent(2n, { case: "items", value: { session: name, rev: 2n, upsert: [text("reply", "echo: ")] } }),
      nodeEvent(3n, { case: "delta", value: { session: name, rev: 3n, item: "reply", text: "hello" } }),
      hello(4n),
    ];
    const loading = loadTimeline("n1", name);
    const sync = new AbortController();
    void runSync(sync.signal);
    await vi.waitFor(() => expect(useAppStore.getState().stream).toBe("live"));

    rpc.answer(
      create(GetSessionViewResponseSchema, {
        session: create(SessionSchema, { name, rev: 1n }),
        items: [create(ItemSchema, { id: "user", turn: "t1", body: { case: "user", value: { text: "hello" } } })],
        commands: [{ name: "compact", description: "Compact the conversation" }],
      }),
    );
    await loading;
    sync.abort();

    const timeline = useAppStore.getState().timelines[`n1/${name}`]!;
    expect(timeline.rev).toBe(3n);
    expect(timeline.items.map((it) => it.id)).toEqual(["user", "reply"]);
    expect(timeline.items[1]!.body.value).toMatchObject({ text: "echo: hello" });
    expect(useAppStore.getState().commands[`n1/${name}`]!.map((c) => c.name)).toEqual(["compact"]);
  });
});

/** Streams events and resolves once the hello after them is in. */
async function stream(...events: ReturnType<typeof nodeEvent>[]) {
  useAppStore.setState({ stream: "connecting" });
  rpc.events = [...events, hello(BigInt(events.length + 1))];
  const sync = new AbortController();
  void runSync(sync.signal);
  await vi.waitFor(() => expect(useAppStore.getState().stream).toBe("live"));
  sync.abort();
}

describe("applyNodeEvent", () => {
  const task = (id: string, state = TaskState.RUNNING) => create(TaskSchema, { name: `${name}/tasks/${id}`, title: id, state });

  it("keeps tasks, commands and settings, and forgets a removed session's", async () => {
    useAppStore.setState({ nodes: { n1: nodeData() }, timelines: {}, commands: {} });
    await stream(
      nodeHello(true),
      nodeEvent(1n, { case: "task", value: { task: task("b1") } }),
      nodeEvent(2n, { case: "task", value: { task: task("b1", TaskState.COMPLETED) } }),
      nodeEvent(3n, { case: "task", value: { task: create(TaskSchema, { name: "sessions/s2/tasks/b2" }) } }),
      nodeEvent(4n, { case: "commands", value: { session: name, commands: [{ name: "deploy", argumentHint: "<env>" }] } }),
      nodeEvent(5n, { case: "settings", value: { settings: { agents: { opencode: { disabled: true } } } } }),
    );
    let s = useAppStore.getState();
    expect(Object.keys(s.nodes.n1!.tasks)).toEqual([`${name}/tasks/b1`, "sessions/s2/tasks/b2"]);
    expect(s.nodes.n1!.tasks[`${name}/tasks/b1`]!.state).toBe(TaskState.COMPLETED);
    expect(s.commands[`n1/${name}`]!.map((c) => c.name)).toEqual(["deploy"]);
    expect(s.nodes.n1!.settings!.agents.opencode!.disabled).toBe(true);

    await stream(nodeHello(true), nodeEvent(1n, { case: "sessionRemoved", value: { name } }));
    s = useAppStore.getState();
    expect(Object.keys(s.nodes.n1!.tasks)).toEqual(["sessions/s2/tasks/b2"]);
    expect(s.commands).toEqual({});
  });
});

describe("reloadNode", () => {
  it("loads the timelines views show of the node's sessions again and drops the others", async () => {
    const shownName = "sessions/shown";
    const hiddenName = "sessions/hidden";
    useAppStore.setState({
      nodes: { n1: nodeData() },
      timelines: { [`n1/${shownName}`]: { rev: 1n, items: [], earlier: 0 }, [`n1/${hiddenName}`]: { rev: 1n, items: [], earlier: 0 } },
      commands: { [`n1/${hiddenName}`]: [] },
    });
    const unshow = showTimeline(`n1/${shownName}`);
    const unshowGone = showTimeline("n1/sessions/gone");
    rpc.sessions = [create(SessionSchema, { name: shownName }), create(SessionSchema, { name: hiddenName })];
    rpc.viewed = [];
    rpc.view = Promise.resolve(create(GetSessionViewResponseSchema, { session: create(SessionSchema, { name: shownName, rev: 5n }) }));

    await stream(nodeEvent(1n, { case: "hello", value: { resumed: false } }));
    unshow();
    unshowGone();

    expect(rpc.viewed).toEqual([shownName]);
    expect(Object.keys(useAppStore.getState().timelines)).toEqual([`n1/${shownName}`]);
    expect(useAppStore.getState().timelines[`n1/${shownName}`]!.rev).toBe(5n);
    expect(useAppStore.getState().commands[`n1/${hiddenName}`]).toBeUndefined();
  });
});

describe("loadTimeline's turns", () => {
  it("are the last ones for a timeline the store lacks or holds them of, all when asked or held", async () => {
    const whole = "sessions/whole";
    const tail = "sessions/tail";
    useAppStore.setState({
      nodes: { n1: nodeData() },
      timelines: { [`n1/${whole}`]: { rev: 1n, items: [], earlier: 0 }, [`n1/${tail}`]: { rev: 1n, items: [], earlier: 3 } },
    });
    rpc.lastTurns = [];
    rpc.view = Promise.resolve(create(GetSessionViewResponseSchema, { session: create(SessionSchema, { name, rev: 1n }) }));
    await openTimeline("n1", name);
    await loadTimeline("n1", whole);
    await loadTimeline("n1", tail);
    await loadTimeline("n1", tail, true);
    expect(rpc.lastTurns).toEqual([2, 0, 2, 0]);
  });
});

describe("openTimeline", () => {
  it("fetches only a timeline the store lacks", async () => {
    const held = "sessions/held";
    useAppStore.setState({ nodes: { n1: nodeData() }, timelines: { [`n1/${held}`]: { rev: 1n, items: [], earlier: 0 } } });
    rpc.viewed = [];
    rpc.view = Promise.resolve(create(GetSessionViewResponseSchema, { session: create(SessionSchema, { name, rev: 1n }) }));
    await openTimeline("n1", held);
    await openTimeline("n1", name);
    expect(rpc.viewed).toEqual([name]);
  });
});

describe("a node that resumes", () => {
  it("loads the timelines views show that failed to load meanwhile", async () => {
    const missing = "sessions/missing";
    const held = "sessions/held";
    const node = nodeData();
    node.sessions = {
      [missing]: create(SessionSchema, { name: missing }),
      [held]: create(SessionSchema, { name: held }),
    };
    useAppStore.setState({ nodes: { n1: node }, timelines: { [`n1/${held}`]: { rev: 1n, items: [], earlier: 0 } } });
    const unshow = [showTimeline(`n1/${missing}`), showTimeline(`n1/${held}`), showTimeline("n1/sessions/gone")];
    rpc.viewed = [];
    rpc.view = Promise.resolve(create(GetSessionViewResponseSchema, { session: create(SessionSchema, { name: missing, rev: 4n }) }));

    await stream(nodeEvent(1n, { case: "hello", value: { resumed: true } }));
    await vi.waitFor(() => expect(useAppStore.getState().timelines[`n1/${missing}`]?.rev).toBe(4n));
    for (const f of unshow) f();

    expect(rpc.viewed).toEqual([missing]);
  });
});
