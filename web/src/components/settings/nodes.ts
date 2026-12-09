import { create } from "@bufbuild/protobuf";

import { NodeState } from "@trizano/proto/hub/v1/node";
import { NodeSettingsSchema, type NodeSettings } from "@trizano/proto/node/v1/system";

import { useAppStore } from "~/state/store";

type NodeSettingsFields = Omit<NodeSettings, "$typeName" | "$unknown">;

/** Replaces selected fields on a node's settings without dropping the rest. */
export function patchNodeSettings(settings: NodeSettings, patch: Partial<NodeSettingsFields>): NodeSettings {
  const fields: NodeSettingsFields = {
    agents: settings.agents,
    disableAutoTitle: settings.disableAutoTitle,
    titleInstructions: settings.titleInstructions,
    customAgents: settings.customAgents,
    agentPoolScope: settings.agentPoolScope,
    languageServers: settings.languageServers,
    maxLanguageServers: settings.maxLanguageServers,
    languageServerMemoryLimit: settings.languageServerMemoryLimit,
    formatters: settings.formatters,
    formatDefault: settings.formatDefault,
    discardBackupDays: settings.discardBackupDays,
    trashRetentionDays: settings.trashRetentionDays,
  };
  return create(NodeSettingsSchema, { ...fields, ...patch });
}

/** The ids of the machines that are online, in the sidebar's order. */
export function useOnlineNodes(): string[] {
  const nodes = useAppStore((s) => s.nodes);
  const order = useAppStore((s) => s.nodeOrder);
  return order.filter((id) => nodes[id]!.node.state === NodeState.ONLINE);
}

/** path with the home directory written as ~. */
export function tildePath(path: string, home: string | undefined): string {
  return home && (path === home || path.startsWith(`${home}/`)) ? `~${path.slice(home.length)}` : path;
}
