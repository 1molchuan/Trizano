import { useNavigate } from "@tanstack/react-router";
import { FolderPlusIcon, SquareTerminalIcon } from "lucide-react";
import { useState } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";

import { OptionPicker } from "~/components/OptionPicker";
import { AgentGlyph } from "~/components/SessionBits";
import { Composer } from "~/components/session/Composer";
import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { Button } from "~/components/ui/button";
import { Select, SelectItem, SelectPopup, SelectTrigger, SelectValue } from "~/components/ui/select";
import { SidebarTrigger } from "~/components/ui/sidebar";
import { nodeApi } from "~/rpc/client";
import { sessionIdOf, useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

/**
 * Starts a conversation: pick where (node and workspace) and with whom
 * (agent, model, mode), then write the first message.
 */
export function NewSession({ nodeHint, workspaceHint }: { nodeHint?: string; workspaceHint?: string }) {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const navigate = useNavigate();
  const onlineIds = nodeOrder.filter((id) => nodes[id]!.node.state === NodeState.ONLINE);

  const [nodeChoice, setNodeChoice] = useState<string | undefined>(nodeHint);
  const nodeId = nodeChoice && nodes[nodeChoice] ? nodeChoice : onlineIds[0];
  const node = nodeId ? nodes[nodeId] : undefined;

  const workspaces = node ? Object.values(node.workspaces) : [];
  const [workspaceChoice, setWorkspaceChoice] = useState<string | undefined>(workspaceHint);
  const workspace = workspaces.find((w) => w.name === workspaceChoice) ?? workspaces[0];

  const agents = node?.agents.filter((a) => a.unavailableReason === "") ?? [];
  const [agentChoice, setAgentChoice] = useState<string | undefined>();
  const agent = agents.find((a) => a.id === agentChoice) ?? agents[0];
  const [modelChoice, setModelChoice] = useState<string | undefined>();
  const [modeChoice, setModeChoice] = useState<string | undefined>();
  const model = agent?.models.some((m) => m.id === modelChoice) ? modelChoice! : (agent?.defaultModel ?? "");
  const mode = agent?.modes.some((m) => m.id === modeChoice) ? modeChoice! : (agent?.defaultMode ?? "");

  const [adding, setAdding] = useState(false);

  const start = async (text: string) => {
    if (!nodeId || !workspace || !agent) return false;
    const res = await attempt("无法创建会话", () =>
      nodeApi(nodeId).sessions.createSession({ workspace: workspace.name, agent: agent.id, model, mode, text }),
    );
    if (!res) return false;
    void navigate({ to: "/s/$node/$session", params: { node: nodeId, session: sessionIdOf(res.session!.name) } });
    return true;
  };

  /** Runs the agent's own CLI in a terminal instead of a structured session. */
  const openNative = async () => {
    if (!nodeId || !workspace || !agent) return;
    const res = await attempt("无法打开终端", () => nodeApi(nodeId).terminals.createTerminal({ workspace: workspace.name, agent: agent.id }));
    if (res) void navigate({ to: "/t/$node/$terminal", params: { node: nodeId, terminal: res.terminal!.name.slice("terminals/".length) } });
  };

  const ready = node && workspace && agent;
  const hint = !node
    ? "等待节点上线…"
    : workspaces.length === 0
      ? "先给这台机器添加一个工作区"
      : agents.length === 0
        ? "这台机器上没有可用的智能体"
        : `让 ${agent!.title} 在 ${workspace!.title} 里做点什么`;

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex h-[52px] shrink-0 items-center gap-2 px-3 md:hidden">
        <SidebarTrigger />
      </header>
      <div className="flex flex-1 flex-col items-center justify-center px-3 pb-[12vh] sm:px-5">
        <div className="w-full max-w-2xl">
          <h1 className="mb-6 text-center font-medium text-2xl tracking-tight">今天要做什么？</h1>
          <div className="mb-2 flex flex-wrap items-center gap-1.5">
            <Choice
              label="机器"
              value={nodeId}
              options={onlineIds.map((id) => ({ id, title: nodes[id]!.node.title }))}
              onChange={(id) => {
                setNodeChoice(id);
                setWorkspaceChoice(undefined);
              }}
            />
            <Choice
              label="工作区"
              value={workspace?.name}
              options={workspaces.map((w) => ({ id: w.name, title: w.title }))}
              onChange={setWorkspaceChoice}
            />
            {node && (
              <Button variant="ghost" size="xs" onClick={() => setAdding(true)}>
                <FolderPlusIcon />
                添加工作区
              </Button>
            )}
          </div>
          <Composer
            placeholder={hint}
            running={false}
            disabled={!ready}
            onSend={start}
            footer={
              agent && (
                <>
                  <Choice
                    label="智能体"
                    value={agent.id}
                    options={agents.map((a) => ({ id: a.id, title: a.title }))}
                    onChange={(id) => {
                      setAgentChoice(id);
                      setModelChoice(undefined);
                      setModeChoice(undefined);
                    }}
                    icon={<AgentGlyph agent={agent.id} />}
                  />
                  {agent.models.length > 0 && (
                    <OptionPicker kind="model" value={model} options={agent.models} onChange={setModelChoice} />
                  )}
                  <OptionPicker kind="mode" value={mode} options={agent.modes} onChange={setModeChoice} />
                </>
              )
            }
          />
          {ready && (
            <Button variant="ghost" size="sm" className="mt-2 text-muted-foreground" onClick={() => void openNative()}>
              <SquareTerminalIcon />
              在终端里打开 {agent.title} 的原生界面
            </Button>
          )}
          {node && node.agents.some((a) => a.unavailableReason !== "") && (
            <ul className="mt-3 space-y-0.5 text-muted-foreground text-xs">
              {node.agents
                .filter((a) => a.unavailableReason !== "")
                .map((a) => (
                  <li key={a.id}>
                    {a.title} 不可用：{a.unavailableReason}
                  </li>
                ))}
            </ul>
          )}
        </div>
      </div>
      {node && nodeId && (
        <WorkspaceDialog
          nodeId={nodeId}
          nodeTitle={node.node.title}
          open={adding}
          onOpenChange={setAdding}
          onCreated={setWorkspaceChoice}
        />
      )}
    </div>
  );
}

function Choice({
  label,
  value,
  options,
  onChange,
  icon,
}: {
  label: string;
  value: string | undefined;
  options: { id: string; title: string }[];
  onChange: (id: string) => void;
  icon?: React.ReactNode;
}) {
  return (
    <Select
      value={value ?? null}
      onValueChange={(v) => onChange(v as string)}
      items={options.map((o) => ({ value: o.id, label: o.title }))}
      disabled={options.length === 0}
    >
      <SelectTrigger variant="ghost" size="xs" aria-label={label} className="w-auto min-w-0">
        {icon}
        <SelectValue placeholder={label} />
      </SelectTrigger>
      <SelectPopup>
        {options.map((o) => (
          <SelectItem key={o.id} value={o.id}>
            {o.title}
          </SelectItem>
        ))}
      </SelectPopup>
    </Select>
  );
}
