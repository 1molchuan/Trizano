import { create } from "zustand";

import type { Pairing } from "@molchuan/proto/hub/v1/auth";
import type { Node } from "@molchuan/proto/hub/v1/node";
import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import type { Session } from "@molchuan/proto/node/v1/session";
import type { Terminal } from "@molchuan/proto/node/v1/terminal";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

/** What the client knows about one node, all derived from the hub's API and event stream. */
export interface NodeData {
  node: Node;
  agents: Agent[];
  workspaces: Record<string, Workspace>;
  sessions: Record<string, Session>;
  terminals: Record<string, Terminal>;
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
  /** Devices waiting for the owner to let them in. */
  pairings: Pairing[];
}

const initialState: AppState = {
  stream: "connecting",
  nodes: {},
  nodeOrder: [],
  timelines: {},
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
