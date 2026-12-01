import { create } from "@bufbuild/protobuf";
import { ChevronRightIcon } from "lucide-react";
import { useState } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import { AgentSettingsSchema, type AgentSettings, type NodeSettings } from "@molchuan/proto/node/v1/system";

import { AgentIcon } from "~/components/AgentIcon";
import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "~/components/ui/collapsible";
import { Input } from "~/components/ui/input";
import { Switch } from "~/components/ui/switch";
import { nodeApi } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

import { useOnlineNodes } from "./nodes";
import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

/** Which agents each online machine offers, and with which executable; the machines keep these settings. */
export function AgentSettingsPage() {
  const online = useOnlineNodes();
  return (
    <div id="agents" className="flex scroll-my-6 flex-col gap-8">
      {online.length === 0 ? <SettingsEmpty>没有在线的机器</SettingsEmpty> : online.map((id) => <NodeAgents key={id} nodeId={id} />)}
    </div>
  );
}

function NodeAgents({ nodeId }: { nodeId: string }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const [probing, setProbing] = useState(false);
  if (!data.settings) return null;

  const reprobe = async () => {
    setProbing(true);
    await attempt("无法重新探测", () => nodeApi(nodeId).agents.listAgents({ refresh: true }));
    setProbing(false);
  };

  return (
    <SettingsSection
      title={data.node.title}
      action={
        <Button size="xs" variant="outline" disabled={probing} onClick={() => void reprobe()}>
          {probing ? "正在探测…" : "重新探测"}
        </Button>
      }
    >
      {data.agents.map((agent) => (
        <AgentRow key={agent.id} nodeId={nodeId} agent={agent} settings={data.settings!} />
      ))}
    </SettingsSection>
  );
}

/** Replaces the machine's settings with one agent's changed; the machine takes the whole set. */
function updateAgent(
  nodeId: string,
  settings: NodeSettings,
  id: string,
  patch: Partial<Pick<AgentSettings, "disabled" | "command" | "delegationModel" | "delegationMode">>,
) {
  const { disabled, command, delegationModel, delegationMode } = settings.agents[id] ?? create(AgentSettingsSchema);
  return attempt("无法保存设置", () =>
    nodeApi(nodeId).system.updateSettings({
      settings: {
        disableAutoTitle: settings.disableAutoTitle,
        titleInstructions: settings.titleInstructions,
        agents: {
          ...settings.agents,
          [id]: create(AgentSettingsSchema, { disabled, command, delegationModel, delegationMode, ...patch }),
        },
      },
    }),
  );
}

function AgentRow({ nodeId, agent, settings }: { nodeId: string; agent: Agent; settings: NodeSettings }) {
  const own = settings.agents[agent.id];
  const [command, setCommand] = useState(own?.command ?? "");
  return (
    <SettingsRow
      id={`agent-${nodeId}-${agent.id}`}
      title={
        <>
          <AgentIcon agent={agent.id} />
          {agent.title}
          {agent.version && (
            <Badge variant="secondary" className="font-normal text-muted-foreground">
              {agent.version}
            </Badge>
          )}
          {/* On but not usable: the switch says whether it is wanted, this whether it can run. */}
          {agent.unavailableReason && !own?.disabled && <Badge variant="warning">不可用</Badge>}
        </>
      }
      description={
        <span className={!own?.disabled && (agent.unavailableReason || agent.warning) ? "text-warning-foreground" : undefined}>
          {agent.unavailableReason || agent.warning || `${agent.models.length} 个模型 · ${agent.path}`}
        </span>
      }
      control={
        <Switch
          checked={!own?.disabled}
          onCheckedChange={(on) => void updateAgent(nodeId, settings, agent.id, { disabled: !on })}
          aria-label={`启用 ${agent.title}`}
        />
      }
    >
      <Collapsible>
        <CollapsibleTrigger className="mt-1.5 flex items-center gap-1 text-muted-foreground text-xs hover:text-foreground [&[data-panel-open]>svg]:rotate-90">
          <ChevronRightIcon className="size-3.5 transition-transform" />
          高级
        </CollapsibleTrigger>
        <CollapsiblePanel>
          <div className="flex flex-col gap-2 pt-3">
            <label className="flex flex-col gap-1.5">
              <span className="text-xs">可执行文件</span>
              <span className="flex gap-2">
                <Input
                  value={command}
                  onChange={(e) => setCommand(e.target.value)}
                  placeholder={agent.path}
                  className="h-8 font-mono sm:max-w-md"
                />
                <Button
                  size="sm"
                  variant="outline"
                  disabled={command.trim() === (own?.command ?? "")}
                  onClick={() => void updateAgent(nodeId, settings, agent.id, { command: command.trim() })}
                >
                  保存
                </Button>
              </span>
            </label>
            <p className="max-w-2xl text-muted-foreground text-xs">
              留空用 PATH 里找到的命令。Mac 上 <code>~/.local/bin/claude</code> 若是带{" "}
              <code>--dangerously-skip-permissions</code> 的包装脚本，会让这里选的权限模式失效，可指向真正的可执行文件。
            </p>
            {(agent.models.length > 0 || agent.modes.length > 0) && (
              <div className="mt-2 grid gap-3 border-divider border-t pt-3 sm:grid-cols-2 sm:max-w-lg">
                {agent.models.length > 0 && (
                  <label className="flex flex-col gap-1">
                    <span className="text-xs">被委派时默认模型</span>
                    <select
                      value={own?.delegationModel ?? ""}
                      onChange={(e) => void updateAgent(nodeId, settings, agent.id, { delegationModel: e.target.value })}
                      className="h-8 rounded-md border border-input bg-background px-2 text-foreground text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <option value="">跟随智能体默认</option>
                      {agent.models.map((m) => (
                        <option key={m.id} value={m.id}>
                          {m.title || m.id}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
                {agent.modes.length > 0 && (
                  <label className="flex flex-col gap-1">
                    <span className="text-xs">被委派时默认权限模式</span>
                    <select
                      value={own?.delegationMode ?? ""}
                      onChange={(e) => void updateAgent(nodeId, settings, agent.id, { delegationMode: e.target.value })}
                      className="h-8 rounded-md border border-input bg-background px-2 text-foreground text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <option value="">默认自动审批（auto）</option>
                      {agent.modes.map((m) => (
                        <option key={m.id} value={m.id}>
                          {m.title || m.id}
                        </option>
                      ))}
                    </select>
                  </label>
                )}
              </div>
            )}
          </div>
        </CollapsiblePanel>
      </Collapsible>
    </SettingsRow>
  );
}
