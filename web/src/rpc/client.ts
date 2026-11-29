import { Code, ConnectError, createClient, type Client, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import type { DescService } from "@bufbuild/protobuf";

import { AuthService, DeviceService } from "@molchuan/proto/hub/v1/auth";
import { EventService as HubEventService } from "@molchuan/proto/hub/v1/event";
import { NodeService } from "@molchuan/proto/hub/v1/node";
import { OrchestrationService } from "@molchuan/proto/hub/v1/orchestration";
import { UsageService as HubUsageService } from "@molchuan/proto/hub/v1/usage";
import { AgentService } from "@molchuan/proto/node/v1/agent";
import { FileService } from "@molchuan/proto/node/v1/file";
import { GitService } from "@molchuan/proto/node/v1/git";
import { SessionService } from "@molchuan/proto/node/v1/session";
import { SystemService } from "@molchuan/proto/node/v1/system";
import { TerminalService } from "@molchuan/proto/node/v1/terminal";
import { WorkspaceService } from "@molchuan/proto/node/v1/workspace";

import { useAuth } from "~/state/auth";

/** Any call the hub refuses for want of a sign-in signs the client out. */
const signOutWhenRefused: Interceptor = (next) => async (req) => {
  try {
    return await next(req);
  } catch (err) {
    if (ConnectError.from(err).code === Code.Unauthenticated) useAuth.setState({ me: null });
    throw err;
  }
};

function transport(baseUrl: string) {
  return createConnectTransport({ baseUrl, interceptors: [signOutWhenRefused] });
}

const hubTransport = transport(window.location.origin);

export const hub = {
  auth: createClient(AuthService, hubTransport),
  devices: createClient(DeviceService, hubTransport),
  nodes: createClient(NodeService, hubTransport),
  events: createClient(HubEventService, hubTransport),
  orchestration: createClient(OrchestrationService, hubTransport),
  usage: createClient(HubUsageService, hubTransport),
};

/** Clients of one node's API, which the hub serves under /nodes/{node}/. */
export interface NodeClients {
  agents: Client<typeof AgentService>;
  workspaces: Client<typeof WorkspaceService>;
  sessions: Client<typeof SessionService>;
  terminals: Client<typeof TerminalService>;
  system: Client<typeof SystemService>;
  files: Client<typeof FileService>;
  git: Client<typeof GitService>;
}

const nodeClients = new Map<string, NodeClients>();

/** nodeId is the last segment of the node's resource name. */
export function nodeApi(nodeId: string): NodeClients {
  let clients = nodeClients.get(nodeId);
  if (!clients) {
    const nodeTransport = transport(`${window.location.origin}/nodes/${nodeId}`);
    const make = <S extends DescService>(service: S) => createClient(service, nodeTransport);
    clients = {
      agents: make(AgentService),
      workspaces: make(WorkspaceService),
      sessions: make(SessionService),
      terminals: make(TerminalService),
      system: make(SystemService),
      files: make(FileService),
      git: make(GitService),
    };
    nodeClients.set(nodeId, clients);
  }
  return clients;
}
