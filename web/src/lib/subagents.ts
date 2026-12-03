/**
 * A subagent the timeline can open in the subagent overlay: a native one by the
 * parent tool item that spawned it in the shown session, or a delegated child session.
 */
export type SubagentRef =
  | { kind: "native"; toolItem: string }
  | { kind: "session"; nodeId: string; session: string };
