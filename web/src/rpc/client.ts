import { createClient, type Client } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import type { DescService } from "@bufbuild/protobuf";

import { EventService as HubEventService } from "@molchuan/proto/hub/v1/event";
import { NodeService } from "@molchuan/proto/hub/v1/node";
import { AgentService } from "@molchuan/proto/node/v1/agent";
import { SessionService } from "@molchuan/proto/node/v1/session";
import { WorkspaceService } from "@molchuan/proto/node/v1/workspace";

const hubTransport = createConnectTransport({ baseUrl: window.location.origin });

export const hub = {
  nodes: createClient(NodeService, hubTransport),
  events: createClient(HubEventService, hubTransport),
};

/** Clients of one node's API, which the hub serves under /nodes/{node}/. */
export interface NodeClients {
  agents: Client<typeof AgentService>;
  workspaces: Client<typeof WorkspaceService>;
  sessions: Client<typeof SessionService>;
}

const nodeClients = new Map<string, NodeClients>();

/** nodeId is the last segment of the node's resource name. */
export function nodeApi(nodeId: string): NodeClients {
  let clients = nodeClients.get(nodeId);
  if (!clients) {
    const transport = createConnectTransport({ baseUrl: `${window.location.origin}/nodes/${nodeId}` });
    const make = <S extends DescService>(service: S) => createClient(service, transport);
    clients = {
      agents: make(AgentService),
      workspaces: make(WorkspaceService),
      sessions: make(SessionService),
    };
    nodeClients.set(nodeId, clients);
  }
  return clients;
}
