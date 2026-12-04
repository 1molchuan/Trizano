// The agent chat on the IDE window's side (docs/ide.md §16.3). Placeholder
// until W2 lands; W1 lays it out through this interface.

import type { JSX } from "react";

export interface IdeAgentPanelProps {
  nodeId: string;
  /** The workspace's resource name, "workspaces/…". */
  workspace: string;
  /** The session's resource name, "sessions/…"; undefined before one is chosen or created. */
  session: string | undefined;
  /** Shows another session of the workspace, or the one just created. */
  onSession: (session: string) => void;
}

export function IdeAgentPanel({ session }: IdeAgentPanelProps): JSX.Element {
  return <div className="flex h-full items-center justify-center text-muted-foreground text-sm">{session ?? "没有会话"}</div>;
}
