import { Code, ConnectError, createClient, type Client, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import type { DescService } from "@bufbuild/protobuf";

import { AuthService, DeviceService } from "@molchuan/proto/hub/v1/auth";
import { EventService as HubEventService } from "@molchuan/proto/hub/v1/event";
import { NodeService } from "@molchuan/proto/hub/v1/node";
import { AgentService } from "@molchuan/proto/node/v1/agent";
import { SessionService } from "@molchuan/proto/node/v1/session";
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
};

/** Clients of one node's API, which the hub serves under /nodes/{node}/. */
export interface NodeClients {
  agents: Client<typeof AgentService>;
  workspaces: Client<typeof WorkspaceService>;
  sessions: Client<typeof SessionService>;
  terminals: Client<typeof TerminalService>;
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
    };
    nodeClients.set(nodeId, clients);
  }
  return clients;
}
