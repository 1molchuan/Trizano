import { Code, ConnectError, createClient, type Client, type Interceptor } from "@connectrpc/connect";
import { createConnectTransport } from "@connectrpc/connect-web";
import type { DescService } from "@bufbuild/protobuf";

import { AuthService, DeviceService } from "@trizano/proto/hub/v1/auth";
import { EventService as HubEventService } from "@trizano/proto/hub/v1/event";
import { HubService } from "@trizano/proto/hub/v1/hub";
import { NodeService } from "@trizano/proto/hub/v1/node";
import { NotifyService } from "@trizano/proto/hub/v1/notify";
import { OrchestrationService } from "@trizano/proto/hub/v1/orchestration";
import { UsageService as HubUsageService } from "@trizano/proto/hub/v1/usage";
import { AgentService } from "@trizano/proto/node/v1/agent";
import { BrowserService } from "@trizano/proto/node/v1/browser";
import { FileService } from "@trizano/proto/node/v1/file";
import { GitService } from "@trizano/proto/node/v1/git";
import { KnowledgeService } from "@trizano/proto/node/v1/knowledge";
import { PortService } from "@trizano/proto/node/v1/port";
import { ReviewService } from "@trizano/proto/node/v1/review";
import { SessionService } from "@trizano/proto/node/v1/session";
import { SystemService } from "@trizano/proto/node/v1/system";
import { TerminalService } from "@trizano/proto/node/v1/terminal";
import { UsageService } from "@trizano/proto/node/v1/usage";
import { WorkspaceService } from "@trizano/proto/node/v1/workspace";

import { useAuth } from "~/state/auth";
import { useAppStore } from "~/state/store";

/**
 * Any call the hub refuses for want of a sign-in signs the client out. A
 * stream is refused in its body, after its response came: its messages are
 * watched for the error that ends them, as the Watch stream is after a
 * revoke.
 */
export const signOutWhenRefused: Interceptor = (next) => async (req) => {
  try {
    const res = await next(req);
    return res.stream ? { ...res, message: signOutOnRefusal(res.message) } : res;
  } catch (err) {
    signOutIfRefused(err);
    throw err;
  }
};

async function* signOutOnRefusal<T>(messages: AsyncIterable<T>): AsyncIterable<T> {
  try {
    yield* messages;
  } catch (err) {
    signOutIfRefused(err);
    throw err;
  }
}

function signOutIfRefused(err: unknown) {
  if (ConnectError.from(err).code === Code.Unauthenticated) useAuth.setState({ me: null });
}

/** Formats a Connect error for display, turning Unimplemented into a version hint. */
export function rpcErrorMessage(err: unknown, nodeId?: string): string {
  const ce = ConnectError.from(err);
  if (ce.code !== Code.Unimplemented) return ce.rawMessage;
  if (!nodeId) return "Hub 版本过旧，还不支持这个功能";
  const node = useAppStore.getState().nodes[nodeId]?.node;
  const name = node?.title || nodeId;
  const version = node?.info?.version;
  return version
    ? `${name} 上的节点版本过旧（${version}），还不支持这个功能`
    : `${name} 上的节点版本过旧，还不支持这个功能`;
}

/** Replaces raw Unimplemented errors (such as HTTP 404 from an older server) with a clear upgrade hint. */
export function describeUnimplemented(nodeId?: string): Interceptor {
  return (next) => async (req) => {
    try {
      const res = await next(req);
      return res.stream ? { ...res, message: describeUnimplementedStream(res.message, nodeId) } : res;
    } catch (err) {
      throw rewriteUnimplemented(err, nodeId);
    }
  };
}

async function* describeUnimplementedStream<T>(messages: AsyncIterable<T>, nodeId?: string): AsyncIterable<T> {
  try {
    yield* messages;
  } catch (err) {
    throw rewriteUnimplemented(err, nodeId);
  }
}

function rewriteUnimplemented(err: unknown, nodeId?: string): unknown {
  const ce = ConnectError.from(err);
  if (ce.code !== Code.Unimplemented) return err;
  return new ConnectError(rpcErrorMessage(ce, nodeId), Code.Unimplemented, ce.metadata, undefined, ce);
}

function transport(baseUrl: string, nodeId?: string) {
  return createConnectTransport({ baseUrl, interceptors: [signOutWhenRefused, describeUnimplemented(nodeId)] });
}

const hubTransport = transport(window.location.origin);

export const hub = {
  auth: createClient(AuthService, hubTransport),
  devices: createClient(DeviceService, hubTransport),
  hub: createClient(HubService, hubTransport),
  nodes: createClient(NodeService, hubTransport),
  notify: createClient(NotifyService, hubTransport),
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
  ports: Client<typeof PortService>;
  browser: Client<typeof BrowserService>;
  system: Client<typeof SystemService>;
  files: Client<typeof FileService>;
  git: Client<typeof GitService>;
  knowledge: Client<typeof KnowledgeService>;
  review: Client<typeof ReviewService>;
  usage: Client<typeof UsageService>;
}

const nodeClients = new Map<string, NodeClients>();

/** nodeId is the last segment of the node's resource name. */
export function nodeApi(nodeId: string): NodeClients {
  let clients = nodeClients.get(nodeId);
  if (!clients) {
    const nodeTransport = transport(`${window.location.origin}/nodes/${nodeId}`, nodeId);
    const make = <S extends DescService>(service: S) => createClient(service, nodeTransport);
    clients = {
      agents: make(AgentService),
      workspaces: make(WorkspaceService),
      sessions: make(SessionService),
      terminals: make(TerminalService),
      ports: make(PortService),
      browser: make(BrowserService),
      system: make(SystemService),
      files: make(FileService),
      git: make(GitService),
      knowledge: make(KnowledgeService),
      review: make(ReviewService),
      usage: make(UsageService),
    };
    nodeClients.set(nodeId, clients);
  }
  return clients;
}
