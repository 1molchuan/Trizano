import { Code, ConnectError } from "@connectrpc/connect";

import type { Event as HubEvent } from "@molchuan/proto/hub/v1/event";
import { NodeState, type Node } from "@molchuan/proto/hub/v1/node";
import type { Event as NodeEvent } from "@molchuan/proto/node/v1/event";
import type { Session } from "@molchuan/proto/node/v1/session";

import { hub, nodeApi } from "~/rpc/client";

import { useAuth } from "./auth";

import { nodeIdOf, shownSessions, timelineKey, timelineShown, useAppStore, type NodeData, type SessionTimeline } from "./store";
import { applyDelta, applyItems, newerSession, type TimelineStep } from "./timeline";
import { attempt } from "./toast";

const STALL_TIMEOUT_MS = 40_000;
/** How many of a session's last turns a view loads first; it loads the earlier ones when asked. */
const TAIL_TURNS = 2;
const MIN_BACKOFF_MS = 1_000;
const MAX_BACKOFF_MS = 10_000;

/**
 * Keeps the store in step with the hub until signal aborts: one Watch stream
 * for every node, resumed from the last seq after a reconnect, reloading
 * whatever the hub or a node says it could not replay.
 */
export async function runSync(signal: AbortSignal) {
  let since = 0n;
  let backoff = MIN_BACKOFF_MS;
  while (!signal.aborted) {
    const stalled = new AbortController();
    let stall = setTimeout(() => stalled.abort(), STALL_TIMEOUT_MS);
    try {
      for await (const res of hub.events.watch({ since }, { signal: AbortSignal.any([signal, stalled.signal]) })) {
        clearTimeout(stall);
        stall = setTimeout(() => stalled.abort(), STALL_TIMEOUT_MS);
        const ev = res.event!;
        await applyHubEvent(ev);
        since = ev.seq;
        backoff = MIN_BACKOFF_MS;
      }
    } catch (err) {
      if (signal.aborted) return;
      // A stream is refused in its body, past the interceptor that signs unary calls out.
      if (ConnectError.from(err).code === Code.Unauthenticated) return useAuth.setState({ me: null });
      console.warn("event stream ended", ConnectError.from(err).message);
    } finally {
      clearTimeout(stall);
    }
    useAppStore.setState({ stream: "reconnecting" });
    await new Promise((resolve) => setTimeout(resolve, backoff));
    backoff = Math.min(backoff * 2, MAX_BACKOFF_MS);
  }
}

async function applyHubEvent(ev: HubEvent) {
  switch (ev.kind.case) {
    case "hello":
      if (!ev.kind.value.resumed) await reloadAll();
      useAppStore.setState({ stream: "live" });
      return;
    case "node":
      nodeChanged(ev.kind.value.node!);
      return;
    case "nodeEvent":
      await applyNodeEvent(nodeIdOf(ev.kind.value.node), ev.kind.value.event!);
      return;
    case "nodeRemoved":
      nodeRemoved(nodeIdOf(ev.kind.value.name));
      return;
    case "pairings":
      useAppStore.setState({ pairings: ev.kind.value.pairings });
      return;
    case "heartbeat":
      return;
  }
}

async function reloadAll() {
  const [{ nodes }, { pairings }] = await Promise.all([hub.nodes.listNodes({}), hub.devices.listPairings({})]);
  useAppStore.setState((s) => ({
    pairings,
    nodeOrder: nodes.map((n) => nodeIdOf(n.name)),
    nodes: Object.fromEntries(
      nodes.map((n) => {
        const id = nodeIdOf(n.name);
        return [id, { ...emptyNodeData(n), ...s.nodes[id], node: n }];
      }),
    ),
  }));
  // What a node that is away has changed is found out when it is back.
  for (const n of nodes) behind.add(nodeIdOf(n.name));
  await Promise.all(nodes.filter((n) => n.state === NodeState.ONLINE).map((n) => catchUp(nodeIdOf(n.name))));
}

/**
 * Nodes the store does not reflect: all was reloaded while they were away, or
 * reloading them failed. A node says hello whenever the hub reaches it again,
 * which is when it is reloaded, whatever it could replay.
 */
const behind = new Set<string>();

/** Reloads a node. One that cannot be reached stays behind, and the stream goes on for the others. */
async function catchUp(nodeId: string) {
  behind.add(nodeId);
  await attempt("无法加载节点", async () => {
    await reloadNode(nodeId);
    behind.delete(nodeId);
  });
}

function emptyNodeData(node: Node): NodeData {
  return { node, agents: [], workspaces: {}, sessions: {}, terminals: {}, tasks: {}, settings: undefined };
}

function nodeChanged(node: Node) {
  const id = nodeIdOf(node.name);
  useAppStore.setState((s) => ({
    nodeOrder: s.nodeOrder.includes(id) ? s.nodeOrder : [...s.nodeOrder, id],
    nodes: { ...s.nodes, [id]: { ...(s.nodes[id] ?? emptyNodeData(node)), node } },
  }));
}

function nodeRemoved(id: string) {
  behind.delete(id);
  useAppStore.setState((s) => {
    const { [id]: _, ...nodes } = s.nodes;
    const kept = ([k]: [string, unknown]) => !k.startsWith(`${id}/`);
    return {
      nodes,
      timelines: Object.fromEntries(Object.entries(s.timelines).filter(kept)),
      commands: Object.fromEntries(Object.entries(s.commands).filter(kept)),
      nodeOrder: s.nodeOrder.filter((n) => n !== id),
    };
  });
}

/**
 * Replaces everything known about a node and the timelines views show of
 * the sessions it has. The other opened timelines are dropped rather than
 * fetched again, as each may be large: a view that shows one later loads it.
 */
export async function reloadNode(nodeId: string) {
  const api = nodeApi(nodeId);
  const [agents, workspaces, sessions, terminals, tasks, settings] = await Promise.all([
    api.agents.listAgents({}),
    api.workspaces.listWorkspaces({}),
    api.sessions.listSessions({}),
    api.terminals.listTerminals({}),
    api.sessions.listTasks({}),
    api.system.getSettings({}),
  ]);
  useAppStore.setState((s) => {
    const held = s.nodes[nodeId]!;
    return {
      nodes: {
        ...s.nodes,
        [nodeId]: {
          ...held,
          agents: agents.agents,
          workspaces: Object.fromEntries(workspaces.workspaces.map((w) => [w.name, w])),
          sessions: Object.fromEntries(sessions.sessions.map((x) => [x.name, x])),
          terminals: Object.fromEntries(terminals.terminals.map((t) => [t.name, t])),
          tasks: Object.fromEntries(tasks.tasks.map((t) => [t.name, t])),
          settings: settings.settings,
        },
      },
    };
  });
  const prefix = `${nodeId}/`;
  const opened = Object.keys(useAppStore.getState().timelines).filter((k) => k.startsWith(prefix));
  const hidden = new Set(opened.filter((k) => !timelineShown(k)));
  useAppStore.setState((s) => ({
    timelines: Object.fromEntries(Object.entries(s.timelines).filter(([k]) => !hidden.has(k))),
    commands: Object.fromEntries(Object.entries(s.commands).filter(([k]) => !hidden.has(k))),
  }));
  const names = new Set(sessions.sessions.map((x) => x.name));
  await Promise.all(shownSessions(nodeId).filter((name) => names.has(name)).map((name) => loadTimeline(nodeId, name)));
}

/**
 * Loads the timelines views show of a node's sessions that the store lacks,
 * like one whose loading failed while the node was away.
 */
function loadMissing(nodeId: string) {
  const sessions = useAppStore.getState().nodes[nodeId]?.sessions ?? {};
  for (const name of shownSessions(nodeId)) {
    if (sessions[name]) void attempt("无法打开会话", () => openTimeline(nodeId, name));
  }
}

/** Asks the node to probe its agents' catalogs again; the answer and later changes land in the store. */
export async function refreshAgents(nodeId: string) {
  const { agents } = await nodeApi(nodeId).agents.listAgents({ refresh: true });
  updateNode(nodeId, (n) => ({ ...n, agents }));
}

/** Takes a session snapshot an RPC answered with, unless the event stream already brought a newer one. */
export function putSession(nodeId: string, session: Session) {
  useAppStore.setState((s) => ({ nodes: withSession(s.nodes, nodeId, session) }));
}

type Step = (t: SessionTimeline) => TimelineStep;

/** Timeline events that arrived while their timeline was being fetched, by timelineKey. */
const fetching = new Map<string, Step[]>();

/**
 * Loads a session's timeline for a view unless the store holds it: the
 * event stream keeps a held timeline current.
 */
export async function openTimeline(nodeId: string, sessionName: string) {
  if (!current(timelineKey(nodeId, sessionName))) await loadTimeline(nodeId, sessionName);
}

/**
 * Fetches a session's timeline, which the event stream then keeps current:
 * all of it, or only the last turns. Unless told, it fetches what the store
 * holds, all when that is all, and the last turns when it holds none. Events
 * that arrive meanwhile are applied on top of the answer.
 */
export async function loadTimeline(nodeId: string, sessionName: string, all = current(timelineKey(nodeId, sessionName))?.earlier === 0) {
  const key = timelineKey(nodeId, sessionName);
  if (fetching.has(key)) return;
  const missed: Step[] = [];
  fetching.set(key, missed);
  const view = await nodeApi(nodeId)
    .sessions.getSessionView({ name: sessionName, lastTurns: all ? 0 : TAIL_TURNS })
    .finally(() => fetching.delete(key));
  const session = view.session!;
  let timeline: SessionTimeline = { rev: session.rev, items: view.items, earlier: view.earlierTurns, earlierChanges: view.earlierChanges };
  for (const step of missed) {
    const next = step(timeline);
    if (next === "gap") return loadTimeline(nodeId, sessionName, all);
    if (next !== "stale") timeline = next.timeline;
  }
  useAppStore.setState((s) => ({
    timelines: { ...s.timelines, [key]: timeline },
    commands: { ...s.commands, [key]: view.commands },
    nodes: withSession(s.nodes, nodeId, session),
  }));
}

function withSession(nodes: Record<string, NodeData>, nodeId: string, session: Session) {
  const held = nodes[nodeId];
  if (!held || !newerSession(held.sessions[session.name], session)) return nodes;
  return { ...nodes, [nodeId]: { ...held, sessions: { ...held.sessions, [session.name]: session } } };
}

async function applyNodeEvent(nodeId: string, ev: NodeEvent) {
  const kind = ev.kind;
  switch (kind.case) {
    case "hello":
      if (!kind.value.resumed || behind.has(nodeId)) await catchUp(nodeId);
      else loadMissing(nodeId);
      return;
    case "workspace":
      updateNode(nodeId, (n) => ({
        ...n,
        workspaces: { ...n.workspaces, [kind.value.workspace!.name]: kind.value.workspace! },
      }));
      return;
    case "workspaceRemoved":
      updateNode(nodeId, (n) => {
        const { [kind.value.name]: _, ...workspaces } = n.workspaces;
        return { ...n, workspaces };
      });
      return;
    case "session":
      putSession(nodeId, kind.value.session!);
      return;
    case "sessionRemoved":
      sessionRemoved(nodeId, kind.value.name);
      return;
    case "agents":
      updateNode(nodeId, (n) => ({ ...n, agents: kind.value.agents }));
      return;
    case "terminal":
      updateNode(nodeId, (n) => ({
        ...n,
        terminals: { ...n.terminals, [kind.value.terminal!.name]: kind.value.terminal! },
      }));
      return;
    case "terminalRemoved":
      updateNode(nodeId, (n) => {
        const { [kind.value.name]: _, ...terminals } = n.terminals;
        return { ...n, terminals };
      });
      return;
    case "items":
      await stepTimeline(nodeId, kind.value.session, (t) => applyItems(t, kind.value));
      return;
    case "delta":
      await stepTimeline(nodeId, kind.value.session, (t) => applyDelta(t, kind.value));
      return;
    case "task":
      updateNode(nodeId, (n) => ({ ...n, tasks: { ...n.tasks, [kind.value.task!.name]: kind.value.task! } }));
      return;
    case "commands":
      useAppStore.setState((s) => ({
        commands: { ...s.commands, [timelineKey(nodeId, kind.value.session)]: kind.value.commands },
      }));
      return;
    case "settings":
      updateNode(nodeId, (n) => ({ ...n, settings: kind.value.settings }));
      return;
  }
}

/** A session goes with its timeline, commands and tasks. */
function sessionRemoved(nodeId: string, name: string) {
  useAppStore.setState((s) => {
    const key = timelineKey(nodeId, name);
    const { [key]: _, ...timelines } = s.timelines;
    const { [key]: __, ...commands } = s.commands;
    const held = s.nodes[nodeId];
    if (!held) return { timelines, commands };
    const { [name]: ___, ...sessions } = held.sessions;
    const tasks = Object.fromEntries(Object.entries(held.tasks).filter(([t]) => !t.startsWith(`${name}/tasks/`)));
    return { timelines, commands, nodes: { ...s.nodes, [nodeId]: { ...held, sessions, tasks } } };
  });
}

function updateNode(nodeId: string, f: (n: NodeData) => NodeData) {
  useAppStore.setState((s) => {
    const held = s.nodes[nodeId];
    return held ? { nodes: { ...s.nodes, [nodeId]: f(held) } } : {};
  });
}

/** Applies a timeline event to an opened timeline, or holds it for one being fetched; unopened sessions have none to update. */
async function stepTimeline(nodeId: string, sessionName: string, step: Step) {
  const key = timelineKey(nodeId, sessionName);
  const missed = fetching.get(key);
  if (missed) {
    missed.push(step);
    return;
  }
  const timeline = current(key);
  if (!timeline) return;
  const next = step(timeline);
  if (next === "stale") return;
  if (next === "gap") {
    await loadTimeline(nodeId, sessionName);
    return;
  }
  useAppStore.setState((s) => ({ timelines: { ...s.timelines, [key]: next.timeline } }));
}

function current(key: string) {
  return useAppStore.getState().timelines[key];
}
