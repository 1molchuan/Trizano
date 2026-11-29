import { timestampMs } from "@bufbuild/protobuf/wkt";
import { useMemo } from "react";
import { create } from "zustand";

import type { Pairing } from "@molchuan/proto/hub/v1/auth";
import type { Node } from "@molchuan/proto/hub/v1/node";
import type { Agent, SlashCommand } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import type { Session, Task } from "@molchuan/proto/node/v1/session";
import type { NodeSettings } from "@molchuan/proto/node/v1/system";
import type { Terminal } from "@molchuan/proto/node/v1/terminal";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

/** What the client knows about one node, all derived from the hub's API and event stream. */
export interface NodeData {
  node: Node;
  agents: Agent[];
  workspaces: Record<string, Workspace>;
  sessions: Record<string, Session>;
  terminals: Record<string, Terminal>;
  /** Tasks of every session, by Task.name. */
  tasks: Record<string, Task>;
  settings: NodeSettings | undefined;
}

/** An opened session's timeline at revision rev. */
export interface SessionTimeline {
  rev: bigint;
  items: Item[];
}

export type StreamState = "connecting" | "live" | "reconnecting";

export interface AppState {
  stream: StreamState;
  /** Node data by node id, the last segment of the node's resource name. */
  nodes: Record<string, NodeData>;
  nodeOrder: string[];
  /** Timelines of opened sessions, by timelineKey. */
  timelines: Record<string, SessionTimeline>;
  /** Slash commands of opened sessions, by timelineKey, as their agents last told. */
  commands: Record<string, SlashCommand[]>;
  /** Devices waiting for the owner to let them in. */
  pairings: Pairing[];
}

const initialState: AppState = {
  stream: "connecting",
  nodes: {},
  nodeOrder: [],
  timelines: {},
  commands: {},
  pairings: [],
};

export const useAppStore = create<AppState>(() => initialState);

/** Forgets everything the signed-out device was shown. */
export function resetAppStore() {
  useAppStore.setState(initialState);
}

export function nodeIdOf(nodeName: string): string {
  return nodeName.slice("nodes/".length);
}

export function sessionIdOf(sessionName: string): string {
  return sessionName.slice("sessions/".length);
}

export function timelineKey(nodeId: string, sessionName: string): string {
  return `${nodeId}/${sessionName}`;
}

export function useNode(nodeId: string): NodeData | undefined {
  return useAppStore((s) => s.nodes[nodeId]);
}

export function useSession(nodeId: string, sessionName: string): Session | undefined {
  return useAppStore((s) => s.nodes[nodeId]?.sessions[sessionName]);
}

export function useTimeline(nodeId: string, sessionName: string): SessionTimeline | undefined {
  return useAppStore((s) => s.timelines[timelineKey(nodeId, sessionName)]);
}

const NONE: never[] = [];

/** A session's tasks, newest first. */
export function useTasks(nodeId: string, sessionName: string): Task[] {
  const tasks = useAppStore((s) => s.nodes[nodeId]?.tasks);
  return useMemo(() => {
    const prefix = `${sessionName}/tasks/`;
    return Object.values(tasks ?? {})
      .filter((t) => t.name.startsWith(prefix))
      .sort((a, b) => timestampMs(b.createTime!) - timestampMs(a.createTime!));
  }, [tasks, sessionName]);
}

/** The conversation's slash commands, or its agent's until the agent told them. */
export function useCommands(nodeId: string, session: Session, agent: Agent | undefined): SlashCommand[] {
  const told = useAppStore((s) => s.commands[timelineKey(nodeId, session.name)]);
  return told?.length ? told : (agent?.commands ?? NONE);
}

export function useNodeSettings(nodeId: string): NodeSettings | undefined {
  return useAppStore((s) => s.nodes[nodeId]?.settings);
}
