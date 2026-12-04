// The IDE window's address (docs/ide.md §16.1) and the way back from it to
// the Agents window.

import { sessionIdOf } from "~/state/store";

export interface IdeSearch {
  /** The id of the session the agent panel shows. */
  session?: string;
}

export function ideSearch(search: Record<string, unknown>): IdeSearch {
  return typeof search.session === "string" ? { session: search.session } : {};
}

/** The project /ide/$node/$workspace?session= opens: the node, and the workspace's and the session's resource names. */
export interface IdePlace {
  nodeId: string;
  workspace: string;
  session: string | undefined;
}

export function idePlace(params: { node: string; workspace: string }, search: IdeSearch): IdePlace {
  return {
    nodeId: params.node,
    workspace: `workspaces/${params.workspace}`,
    session: search.session === undefined ? undefined : `sessions/${search.session}`,
  };
}

/** The IDE window on a workspace, its agent panel showing session. */
export function ideLink(nodeId: string, workspace: string, session?: string) {
  return {
    to: "/ide/$node/$workspace",
    params: { node: nodeId, workspace: workspace.slice("workspaces/".length) },
    search: session === undefined ? {} : { session: sessionIdOf(session) },
  } as const;
}

/** For this page only: the Agents window's page last shown, which the IDE window goes back to. */
let agentsPage: string | undefined;

/** Remembers href, a page the router shows, unless it is the IDE window's own. */
export function rememberAgentsPage(href: string) {
  if (!/^\/ide(?:[/?#]|$)/.test(href)) agentsPage = href;
}

export function lastAgentsPage(): string | undefined {
  return agentsPage;
}

/**
 * Where "Agents 窗口 ↗" leads: the conversation the agent panel shows, else
 * the page the IDE window was entered from, else home.
 */
export function agentsTarget(place: IdePlace | undefined, from: string | undefined): string {
  if (place?.session) return `/s/${place.nodeId}/${sessionIdOf(place.session)}`;
  return from ?? "/";
}
