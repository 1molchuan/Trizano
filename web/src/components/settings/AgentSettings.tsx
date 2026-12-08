import { create } from "@bufbuild/protobuf";
import { ChevronRightIcon, PlusIcon, Trash2Icon } from "lucide-react";
import { useState, type FormEvent } from "react";

import type { Agent } from "@trizano/proto/node/v1/agent";
import {
  AgentPoolScope,
  AgentSettingsSchema,
  CustomAgentSchema,
  type AgentSettings,
  type CustomAgent,
  type NodeSettings,
} from "@trizano/proto/node/v1/system";

import { AgentIcon } from "~/components/AgentIcon";
import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "~/components/ui/collapsible";
import { confirm } from "~/components/ui/confirm";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPanel,
  DialogPopup,
  DialogTitle,
} from "~/components/ui/dialog";
import { Hint } from "~/components/ui/hint";
import { Input } from "~/components/ui/input";
import { Radio, RadioGroup } from "~/components/ui/radio-group";
import { Switch } from "~/components/ui/switch";
import { Textarea } from "~/components/ui/textarea";
import { isBoolean, optionsOf, pruneOptions, valueTitle } from "~/lib/agentOptions";
import { getSetting } from "~/lib/settings";
import { nodeApi } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

import { patchNodeSettings, useOnlineNodes } from "./nodes";
import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

/** Which agents each online machine offers, and with which executable; the machines keep these settings. */
export function AgentSettingsPage() {
  const online = useOnlineNodes();
  return (
    <div id="agents" className="flex scroll-my-6 flex-col gap-8">
      {online.length === 0 ? (
        <SettingsEmpty>没有在线的机器</SettingsEmpty>
      ) : (
        online.map((id) => <NodeAgents key={id} nodeId={id} multiNode={online.length > 1} />)
      )}
    </div>
  );
}

function NodeAgents({ nodeId, multiNode }: { nodeId: string; multiNode: boolean }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const [probing, setProbing] = useState(false);
  if (!data.settings) return null;

  const reprobe = async () => {
    setProbing(true);
    await attempt("无法重新探测", () => nodeApi(nodeId).agents.listAgents({ refresh: true }));
    setProbing(false);
  };

  return (
    <div className="flex flex-col gap-6">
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
        <PoolScopeRow nodeId={nodeId} settings={data.settings} />
      </SettingsSection>
      <CustomAgentsSection nodeId={nodeId} nodeTitle={data.node.title} multiNode={multiNode} settings={data.settings} />
    </div>
  );
}

const POOL_SCOPE_OPTIONS: { value: AgentPoolScope; label: string; description: string }[] = [
  { value: AgentPoolScope.NONE, label: "不合用", description: "每个会话一个进程。" },
  { value: AgentPoolScope.REPO, label: "同一个仓库（默认）", description: "同一个 git 仓库（包括它的 worktree）里的会话合用。" },
  { value: AgentPoolScope.ALL, label: "全部", description: "这台机器上的会话都合用。" },
];

function PoolScopeRow({ nodeId, settings }: { nodeId: string; settings: NodeSettings }) {
  const scope = settings.agentPoolScope === AgentPoolScope.UNSPECIFIED ? AgentPoolScope.REPO : settings.agentPoolScope;
  return (
    <SettingsRow
      id={`agent-pool-scope-${nodeId}`}
      title="智能体进程合用"
      description="让多个会话共用一个智能体进程，省内存。目前对 Antigravity 和 Codex 生效。合用同一个进程的会话之间没有沙箱隔离。修改后对之后新启动的智能体进程生效。"
    >
      <RadioGroup
        value={scope}
        onValueChange={(next) =>
          void attempt("无法保存设置", () =>
            nodeApi(nodeId).system.updateSettings({
              settings: patchNodeSettings(settings, { agentPoolScope: next as AgentPoolScope }),
            }),
          )
        }
        aria-label="智能体进程合用"
        className="mt-3 max-w-2xl gap-2"
      >
        {POOL_SCOPE_OPTIONS.map((opt) => (
          <label
            key={opt.value}
            className="flex min-w-0 cursor-pointer items-start gap-2.5 rounded-lg border border-border px-3 py-2 text-left hover:bg-accent/50 has-[[data-checked]]:border-ring has-[[data-checked]]:ring-1 has-[[data-checked]]:ring-ring"
          >
            <Radio value={opt.value} className="mt-0.5" />
            <span className="flex min-w-0 flex-col gap-0.5">
              <span className="font-medium text-sm">{opt.label}</span>
              <span className="text-muted-foreground text-xs">{opt.description}</span>
            </span>
          </label>
        ))}
      </RadioGroup>
    </SettingsRow>
  );
}

/** Builds the replacement NodeSettings with one agent's fields updated. */
export function buildAgentSettings(
  settings: NodeSettings,
  id: string,
  patch: Partial<Pick<AgentSettings, "disabled" | "command" | "delegationModel" | "delegationMode" | "delegationOptions">>,
): NodeSettings {
  const { disabled, command, delegationModel, delegationMode, delegationOptions } =
    settings.agents[id] ?? create(AgentSettingsSchema);
  return patchNodeSettings(settings, {
    agents: {
      ...settings.agents,
      [id]: create(AgentSettingsSchema, { disabled, command, delegationModel, delegationMode, delegationOptions, ...patch }),
    },
  });
}

/** Replaces the machine's settings with one agent's changed; the machine takes the whole set. */
function updateAgent(
  nodeId: string,
  settings: NodeSettings,
  id: string,
  patch: Partial<Pick<AgentSettings, "disabled" | "command" | "delegationModel" | "delegationMode" | "delegationOptions">>,
) {
  return attempt("无法保存设置", () =>
    nodeApi(nodeId).system.updateSettings({ settings: buildAgentSettings(settings, id, patch) }),
  );
}

function parseLines(raw: string): string[] {
  return raw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

function CustomAgentsSection({
  nodeId,
  nodeTitle,
  multiNode,
  settings,
}: {
  nodeId: string;
  nodeTitle: string;
  multiNode: boolean;
  settings: NodeSettings;
}) {
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<CustomAgent | null>(null);

  const openCreate = () => {
    setEditing(null);
    setDialogOpen(true);
  };

  const openEdit = (agent: CustomAgent) => {
    setEditing(agent);
    setDialogOpen(true);
  };

  const remove = async (agent: CustomAgent) => {
    const yes =
      !getSetting("confirmDelete") ||
      (await confirm({
        title: `删除自定义智能体「${agent.title}」？`,
        description: "删除后将不再提供该智能体，已有的会话记录会保留。",
        action: "删除",
        destructive: true,
      }));
    if (!yes) return;
    const { [agent.id]: _, ...restAgents } = settings.agents;
    await attempt("无法删除自定义智能体", () =>
      nodeApi(nodeId).system.updateSettings({
        settings: patchNodeSettings(settings, {
          agents: restAgents,
          customAgents: settings.customAgents.filter((c) => c.id !== agent.id),
        }),
      }),
    );
  };

  return (
    <SettingsSection
      id={`custom-agents-${nodeId}`}
      title={multiNode ? `${nodeTitle} · 自定义 ACP 智能体` : "自定义 ACP 智能体"}
      description="添加支持 ACP（stdio）协议的智能体 CLI，保存后立即探测其模型与模式。"
      action={
        <Button size="xs" variant="outline" onClick={openCreate}>
          <PlusIcon className="size-3.5" />
          添加
        </Button>
      }
    >
      {settings.customAgents.length === 0 ? (
        <SettingsEmpty className="py-6">还没有自定义 ACP 智能体</SettingsEmpty>
      ) : (
        settings.customAgents.map((custom) => (
          <SettingsRow
            key={custom.id}
            id={`custom-agent-${nodeId}-${custom.id}`}
            title={
              <>
                <AgentIcon agent={custom.id} />
                {custom.title}
                <Badge variant="secondary" className="font-mono font-normal text-muted-foreground">
                  {custom.id}
                </Badge>
              </>
            }
            description={
              <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                <code className="font-mono">{[custom.command, ...custom.args].join(" ")}</code>
                {custom.env.length > 0 && <span>· {custom.env.length} 个环境变量</span>}
              </span>
            }
            control={
              <>
                <Button size="xs" variant="outline" onClick={() => openEdit(custom)}>
                  编辑
                </Button>
                <Hint label="删除自定义智能体">
                  <Button
                    size="icon-xs"
                    variant="ghost"
                    className="text-muted-foreground"
                    aria-label={`删除 ${custom.title}`}
                    onClick={() => void remove(custom)}
                  >
                    <Trash2Icon />
                  </Button>
                </Hint>
              </>
            }
          />
        ))
      )}
      {dialogOpen && (
        <CustomAgentDialog
          key={editing?.id ?? "__new__"}
          nodeId={nodeId}
          settings={settings}
          editing={editing}
          onClose={() => setDialogOpen(false)}
        />
      )}
    </SettingsSection>
  );
}

function CustomAgentDialog({
  nodeId,
  settings,
  editing,
  onClose,
}: {
  nodeId: string;
  settings: NodeSettings;
  editing: CustomAgent | null;
  onClose: () => void;
}) {
  const [id, setId] = useState(editing?.id ?? "");
  const [title, setTitle] = useState(editing?.title ?? "");
  const [command, setCommand] = useState(editing?.command ?? "");
  const [argsText, setArgsText] = useState(editing?.args.join("\n") ?? "");
  const [envText, setEnvText] = useState(editing?.env.join("\n") ?? "");
  const [saving, setSaving] = useState(false);

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    const entry = create(CustomAgentSchema, {
      id: id.trim(),
      title: title.trim(),
      command: command.trim(),
      args: parseLines(argsText),
      env: parseLines(envText),
    });
    const customAgents = editing
      ? settings.customAgents.map((c) => (c.id === editing.id ? entry : c))
      : [...settings.customAgents, entry];
    setSaving(true);
    const res = await attempt("无法保存自定义智能体", () =>
      nodeApi(nodeId).system.updateSettings({
        settings: patchNodeSettings(settings, { customAgents }),
      }),
    );
    setSaving(false);
    if (res) onClose();
  };

  return (
    <Dialog open onOpenChange={(open) => !open && onClose()}>
      <DialogPopup>
        <form onSubmit={(e) => void submit(e)} className="flex min-h-0 flex-1 flex-col">
          <DialogHeader>
            <DialogTitle>{editing ? "编辑自定义 ACP 智能体" : "添加自定义 ACP 智能体"}</DialogTitle>
            <DialogDescription>填写可执行文件与启动参数，保存后节点会通过 ACP 协议探测模型和模式。</DialogDescription>
          </DialogHeader>
          <DialogPanel>
            <div className="flex flex-col gap-4">
              <label className="flex flex-col gap-1.5">
                <span className="font-medium text-xs">ID</span>
                <Input
                  value={id}
                  onChange={(e) => setId(e.target.value)}
                  disabled={editing !== null}
                  placeholder="my-agent"
                  className="font-mono"
                />
                <span className="text-muted-foreground text-xs">仅支持小写字母、数字和短横线（-），也用于 #委派 标识。</span>
              </label>
              <label className="flex flex-col gap-1.5">
                <span className="font-medium text-xs">名称</span>
                <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="我的智能体" />
              </label>
              <label className="flex flex-col gap-1.5">
                <span className="font-medium text-xs">命令</span>
                <Input
                  value={command}
                  onChange={(e) => setCommand(e.target.value)}
                  placeholder="my-acp-cli 或 /usr/local/bin/my-acp"
                  className="font-mono"
                />
              </label>
              <label className="flex flex-col gap-1.5">
                <span className="font-medium text-xs">参数</span>
                <Textarea
                  rows={3}
                  value={argsText}
                  onChange={(e) => setArgsText(e.target.value)}
                  placeholder={"acp\n--stdio"}
                  className="min-h-20 font-mono text-xs"
                />
                <span className="text-muted-foreground text-xs">每行一个参数，留空表示无参数。</span>
              </label>
              <label className="flex flex-col gap-1.5">
                <span className="font-medium text-xs">环境变量</span>
                <Textarea
                  rows={3}
                  value={envText}
                  onChange={(e) => setEnvText(e.target.value)}
                  placeholder={"API_KEY=xxx\nFOO=bar"}
                  className="min-h-20 font-mono text-xs"
                />
                <span className="text-muted-foreground text-xs">每行一项，格式为 KEY=VALUE。</span>
              </label>
            </div>
          </DialogPanel>
          <DialogFooter>
            <Button type="button" variant="outline" disabled={saving} onClick={onClose}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogPopup>
    </Dialog>
  );
}

function AgentRow({ nodeId, agent, settings }: { nodeId: string; agent: Agent; settings: NodeSettings }) {
  const own = settings.agents[agent.id];
  const [command, setCommand] = useState(own?.command ?? "");
  const effectiveModel = own?.delegationModel || agent.defaultModel;
  const options = optionsOf(agent, effectiveModel);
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
            {(agent.models.length > 0 || agent.modes.length > 0 || options.length > 0) && (
              <div className="mt-2 grid gap-3 border-divider border-t pt-3 sm:grid-cols-2 sm:max-w-lg">
                {agent.models.length > 0 && (
                  <label className="flex flex-col gap-1">
                    <span className="text-xs">被委派时默认模型</span>
                    <select
                      value={own?.delegationModel ?? ""}
                      onChange={(e) => {
                        const delegationModel = e.target.value;
                        const delegationOptions = pruneOptions(
                          agent,
                          delegationModel || agent.defaultModel,
                          own?.delegationOptions ?? {},
                        );
                        void updateAgent(nodeId, settings, agent.id, { delegationModel, delegationOptions });
                      }}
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
                {options.map((opt) => (
                  <label key={opt.id} className="flex flex-col gap-1">
                    <span className="text-xs">{opt.title || opt.id}</span>
                    <select
                      value={own?.delegationOptions[opt.id] ?? ""}
                      onChange={(e) => {
                        const next = { ...(own?.delegationOptions ?? {}) };
                        if (e.target.value === "") delete next[opt.id];
                        else next[opt.id] = e.target.value;
                        void updateAgent(nodeId, settings, agent.id, { delegationOptions: next });
                      }}
                      className="h-8 rounded-md border border-input bg-background px-2 text-foreground text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      <option value="">跟随智能体默认（{valueTitle(opt, opt.defaultValue)}）</option>
                      {isBoolean(opt) ? (
                        <>
                          <option value="true">开</option>
                          <option value="false">关</option>
                        </>
                      ) : (
                        opt.choices.map((c) => (
                          <option key={c.id} value={c.id}>
                            {c.title || c.id}
                          </option>
                        ))
                      )}
                    </select>
                  </label>
                ))}
              </div>
            )}
          </div>
        </CollapsiblePanel>
      </Collapsible>
    </SettingsRow>
  );
}
