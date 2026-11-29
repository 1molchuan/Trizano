import { useNavigate } from "@tanstack/react-router";
import { ChevronDownIcon, FolderIcon, PlusIcon, ServerIcon, SquareTerminalIcon } from "lucide-react";
import { useState, type ReactNode } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";

import { Composer } from "~/components/session/composer/Composer";
import { Hint } from "~/components/ui/hint";
import { ModelPicker } from "~/components/session/composer/ModelPicker";
import { ModeMenu } from "~/components/session/composer/ModeMenu";
import { PlanToggle } from "~/components/session/composer/PlanToggle";
import { WorkspaceDialog } from "~/components/WorkspaceDialog";
import { Button } from "~/components/ui/button";
import { Menu, MenuPopup, MenuRadioGroup, MenuRadioItem, MenuTrigger } from "~/components/ui/menu";
import { SidebarTrigger } from "~/components/ui/sidebar";
import { resolvePrefs, usePrefs, writePrefs, type NewSessionPrefs } from "~/lib/prefs";
import type { UploadedAttachment } from "~/lib/uploads";
import { nodeApi } from "~/rpc/client";
import { sessionIdOf, useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

/**
 * Starts a conversation: pick where (node and workspace) and with whom
 * (agent, model and its options, mode, plan), then write the first message.
 * The choices are remembered per node.
 */
export function NewSession({ nodeHint, workspaceHint }: { nodeHint?: string; workspaceHint?: string }) {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const navigate = useNavigate();
  const onlineIds = nodeOrder.filter((id) => nodes[id]!.node.state === NodeState.ONLINE);

  const [nodeChoice, setNodeChoice] = useState<string | undefined>(nodeHint);
  const nodeId = nodeChoice && onlineIds.includes(nodeChoice) ? nodeChoice : onlineIds[0];
  const node = nodeId ? nodes[nodeId] : undefined;

  const workspaces = node ? Object.values(node.workspaces) : [];
  const [workspaceChoice, setWorkspaceChoice] = useState<string | undefined>(workspaceHint);
  const workspace = workspaces.find((w) => w.name === workspaceChoice) ?? workspaces[0];

  const agents = node?.agents ?? [];
  const choice = resolvePrefs(usePrefs(nodeId ?? ""), agents);
  const agent = agents.find((a) => a.id === choice?.agent);
  const choose = (next: Partial<NewSessionPrefs>) => writePrefs(nodeId!, { ...choice!, ...next });

  const [adding, setAdding] = useState(false);

  const start = async (text: string, attachments: UploadedAttachment[]) => {
    if (!nodeId || !workspace || !choice) return false;
    const res = await attempt("无法创建会话", () =>
      nodeApi(nodeId).sessions.createSession({ workspace: workspace.name, ...choice, text, attachments: attachments.map((a) => a.id) }),
    );
    if (!res) return false;
    // A session whose first turn failed is opened all the same: its timeline says why.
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
    ? "等待机器上线…"
    : workspaces.length === 0
      ? "先给这台机器添加一个工作区"
      : !agent
        ? "这台机器上没有可用的智能体"
        : `让 ${agent.title} 在 ${workspace!.title} 里做点什么`;

  return (
    <div className="flex min-h-0 flex-1 flex-col bg-background">
      <header className="flex h-(--workspace-topbar-height) shrink-0 items-center gap-2 px-3 md:hidden">
        <SidebarTrigger />
      </header>
      <div className="chat-lane flex min-h-0 flex-1 flex-col overflow-y-auto pb-6 before:block before:shrink-0 before:basis-[max(0px,calc(50%-5rem))] before:content-['']">
        <div className="chat-content">
          <h1 className="mb-6 text-center font-normal text-2xl tracking-tight sm:text-3xl">今天要做什么？</h1>
          <div className="mb-2 flex flex-wrap items-center gap-1 text-muted-foreground">
            <Chip
              icon={<ServerIcon />}
              label="机器"
              value={nodeId}
              options={onlineIds.map((id) => ({ id, title: nodes[id]!.node.title }))}
              onChange={(id) => {
                setNodeChoice(id);
                setWorkspaceChoice(undefined);
              }}
            />
            <Chip
              icon={<FolderIcon />}
              label="工作区"
              value={workspace?.name}
              options={workspaces.map((w) => ({ id: w.name, title: w.title }))}
              onChange={setWorkspaceChoice}
            />
            {node && (
              <Button variant="ghost" size="chip" className="text-muted-foreground" onClick={() => setAdding(true)}>
                <PlusIcon />
                添加工作区
              </Button>
            )}
          </div>
          <Composer
            key={nodeId ?? "none"}
            placeholder={hint}
            running={false}
            disabled={!ready}
            uploadNodeId={ready ? nodeId : undefined}
            onSend={start}
            menu={nodeId && ready ? { nodeId, workspace: workspace.name, commands: agent.commands } : undefined}
            footer={
              nodeId &&
              choice &&
              agent && (
                <>
                  <ModelPicker
                    nodeId={nodeId}
                    agents={agents}
                    value={choice}
                    onChange={(next) => {
                      const switched = agents.find((a) => a.id === next.agent)!;
                      choose(next.agent === choice.agent ? next : { ...next, mode: switched.defaultMode, plan: false });
                    }}
                  />
                  <ModeMenu agent={agent} value={choice.mode} onChange={(mode) => choose({ mode })} />
                  <PlanToggle agent={agent} value={choice.plan} onChange={(plan) => choose({ plan })} />
                </>
              )
            }
          />
          {ready && (
            <Hint label="不带所选模型和模式">
              <Button variant="ghost" size="sm" className="mt-2 text-muted-foreground" onClick={() => void openNative()}>
                <SquareTerminalIcon />
                在终端里打开 {agent.title} 的原生界面
              </Button>
            </Hint>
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

/** A place chip over the composer: names the current machine or workspace and lists the others. */
function Chip({
  icon,
  label,
  value,
  options,
  onChange,
}: {
  icon: ReactNode;
  label: string;
  value: string | undefined;
  options: { id: string; title: string }[];
  onChange: (id: string) => void;
}) {
  const current = options.find((o) => o.id === value);
  return (
    <Menu>
      <MenuTrigger
        render={<Button variant="ghost" size="chip" className="min-w-0 text-muted-foreground" disabled={options.length === 0} aria-label={label} />}
      >
        {icon}
        <span className="truncate">{current?.title ?? label}</span>
        <ChevronDownIcon className="size-3.5" />
      </MenuTrigger>
      <MenuPopup align="start">
        <MenuRadioGroup value={value ?? ""} onValueChange={(id: string) => onChange(id)}>
          {options.map((o) => (
            <MenuRadioItem key={o.id} value={o.id}>
              {o.title}
            </MenuRadioItem>
          ))}
        </MenuRadioGroup>
      </MenuPopup>
    </Menu>
  );
}
