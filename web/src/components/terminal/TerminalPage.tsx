import { FolderIcon, SearchIcon, ServerIcon, SquareTerminalIcon, XIcon } from "lucide-react";
import { useState, type ReactNode } from "react";
import { useNavigate } from "@tanstack/react-router";

import { TerminalState } from "@molchuan/proto/node/v1/terminal";

import { AgentIcon } from "~/components/AgentIcon";
import { IdeButton } from "~/components/ide/IdeButton";
import { FindBar } from "~/components/panes/terminal/FindBar";
import { MobileTerminalBar } from "~/components/panes/terminal/MobileTerminalBar";
import { XtermView, type XtermApi } from "~/components/panes/terminal/XtermView";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { SidebarTrigger, useSidebar } from "~/components/ui/sidebar";
import { Spinner } from "~/components/ui/spinner";
import { hasCustomTitleBar, onDesktopDragMouseDown } from "~/lib/desktop";
import { keysLabel, TERMINAL_FIND_KEYS } from "~/lib/keybindings";
import { getSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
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
  const [finding, setFinding] = useState(false);

  if (!node || !terminal) {
    return (
      <div className="flex min-h-0 flex-1 flex-col">
        <PageHeader />
        <main className="flex flex-1 flex-col items-center justify-center gap-3 p-4 text-muted-foreground text-sm">
          {live ? (
            <>
              <p>这个终端已经关闭</p>
              <Button variant="outline" onClick={() => void navigate({ to: "/" })}>
                返回首页
              </Button>
            </>
          ) : (
            <Spinner />
          )}
        </main>
      </div>
    );
  }
  const workspace = node.workspaces[terminal.workspace];
  const close = async () => {
    if (getSetting("confirmTerminalClose") && terminal.state === TerminalState.RUNNING) {
      const ok = await confirm({ title: `关闭终端「${terminal.title}」？`, description: "其中运行的进程会被结束。", action: "关闭", destructive: true });
      if (!ok) return;
    }
    const done = await attempt("无法关闭终端", () => nodeApi(nodeId).terminals.killTerminal({ name }));
    if (done) void navigate({ to: "/" });
  };

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <PageHeader>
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
        <IdeButton nodeId={nodeId} workspace={terminal.workspace} />
        <Button
          variant="ghost"
          size="icon-sm"
          disabled={!api}
          onClick={() => setFinding(true)}
          aria-label="在终端中查找"
          title={`在终端中查找 · ${keysLabel(TERMINAL_FIND_KEYS)}`}
        >
          <SearchIcon />
        </Button>
        <Button variant="ghost" size="icon-sm" onClick={() => void close()} aria-label="关闭终端" title="关闭终端">
          <XIcon />
        </Button>
      </PageHeader>
      {finding && api && <FindBar api={api} onClose={() => setFinding(false)} />}
      <div className="min-h-0 flex-1 bg-background">
        <XtermView key={name} nodeId={nodeId} name={name} autoFocus onApi={setApi} onFind={() => setFinding(true)} />
      </div>
      <MobileTerminalBar api={api} />
    </div>
  );
}

/** The page's header: title bar on a Mac, past the traffic lights and with the sidebar's toggle while the sidebar is away. */
function PageHeader({ children }: { children?: ReactNode }) {
  const { isMobile, open } = useSidebar();
  const sidebarAway = isMobile || !open;
  const titleBar = hasCustomTitleBar();
  return (
    <header
      data-tauri-drag-region={titleBar ? "" : undefined}
      onMouseDown={titleBar ? onDesktopDragMouseDown : undefined}
      className={cn(
        "flex h-(--workspace-topbar-height) shrink-0 items-center gap-2 border-divider border-b px-3",
        titleBar && sidebarAway && "titlebar-inset-start",
        titleBar && "titlebar-inset-end",
      )}
    >
      {sidebarAway && <SidebarTrigger className="size-7 text-muted-foreground hover:text-foreground" />}
      {children}
    </header>
  );
}
