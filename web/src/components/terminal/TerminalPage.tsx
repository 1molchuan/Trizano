import { FolderIcon, ServerIcon, SquareTerminalIcon, XIcon } from "lucide-react";
import { useState } from "react";
import { useNavigate } from "@tanstack/react-router";

import { TerminalState } from "@molchuan/proto/node/v1/terminal";

import { AgentIcon } from "~/components/AgentIcon";
import { MobileTerminalBar } from "~/components/panes/terminal/MobileTerminalBar";
import { XtermView, type XtermApi } from "~/components/panes/terminal/XtermView";
import { Button } from "~/components/ui/button";
import { SidebarTrigger } from "~/components/ui/sidebar";
import { Spinner } from "~/components/ui/spinner";
import { nodeApi } from "~/rpc/client";
import { useAppStore, useNode } from "~/state/store";
import { attempt } from "~/state/toast";

/** An agent's own CLI, full screen: its native interface in a terminal. */
export function TerminalPage({ nodeId, name }: { nodeId: string; name: string }) {
  const node = useNode(nodeId);
  const terminal = node?.terminals[name];
  const live = useAppStore((s) => s.stream === "live");
  const navigate = useNavigate();
  const [api, setApi] = useState<XtermApi>();

  if (!node || !terminal) {
    return (
      <div className="flex flex-1 items-center justify-center text-muted-foreground text-sm">{live ? "这个终端已经关闭" : <Spinner />}</div>
    );
  }
  const workspace = node.workspaces[terminal.workspace];
  const close = async () => {
    const done = await attempt("无法关闭终端", () => nodeApi(nodeId).terminals.killTerminal({ name }));
    if (done) void navigate({ to: "/" });
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <header className="flex h-(--workspace-topbar-height) shrink-0 items-center gap-2 border-divider border-b px-3">
        <SidebarTrigger className="md:hidden" />
        {terminal.agent ? <AgentIcon agent={terminal.agent} /> : <SquareTerminalIcon className="size-4 shrink-0 text-muted-foreground" />}
        <h1 className="min-w-0 truncate font-medium text-sm">{terminal.title}</h1>
        {terminal.state === TerminalState.EXITED && <span className="text-muted-foreground text-xs">已退出</span>}
        <span className="ml-1 hidden min-w-0 items-center gap-1.5 truncate text-muted-foreground text-xs sm:flex">
          <ServerIcon className="size-3" />
          {node.node.title}
          <FolderIcon className="ml-1 size-3" />
          <span className="truncate" title={workspace?.path}>
            {workspace?.title}
          </span>
        </span>
        <div className="flex-1" />
        <Button variant="ghost" size="icon-sm" onClick={() => void close()} aria-label="关闭终端" title="关闭终端">
          <XIcon />
        </Button>
      </header>
      <div className="min-h-0 flex-1 bg-background">
        <XtermView key={name} nodeId={nodeId} name={name} autoFocus onApi={setApi} />
      </div>
      <MobileTerminalBar api={api} />
    </div>
  );
}
