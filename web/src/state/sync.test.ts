import { create, type MessageInitShape } from "@bufbuild/protobuf";
import { describe, expect, it, vi } from "vitest";

import { EventSchema as HubEventSchema } from "@molchuan/proto/hub/v1/event";
import { NodeSchema } from "@molchuan/proto/hub/v1/node";
import { EventSchema as NodeEventSchema } from "@molchuan/proto/node/v1/event";
import { ItemSchema } from "@molchuan/proto/node/v1/item";
import { GetSessionViewResponseSchema, SessionSchema, TaskSchema, TaskState } from "@molchuan/proto/node/v1/session";

import { useAppStore, type NodeData } from "./store";
import { loadTimeline, runSync } from "./sync";

const rpc = vi.hoisted(() => {
  let answer: (view: unknown) => void = () => {};
  return {
    view: new Promise<unknown>((resolve) => (answer = resolve)),
    answer: (view: unknown) => answer(view),
    events: [] as unknown[],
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
  nodeApi: () => ({ sessions: { getSessionView: () => rpc.view } }),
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

describe("loadTimeline", () => {
  it("applies the events that arrive while the timeline is fetched", async () => {
    useAppStore.setState({ nodes: { n1: nodeData() } });
    // The hello comes last, so the stream is live once both timeline events are in.
    rpc.events = [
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

    await stream(nodeEvent(1n, { case: "sessionRemoved", value: { name } }));
    s = useAppStore.getState();
    expect(Object.keys(s.nodes.n1!.tasks)).toEqual(["sessions/s2/tasks/b2"]);
    expect(s.commands).toEqual({});
  });
});
