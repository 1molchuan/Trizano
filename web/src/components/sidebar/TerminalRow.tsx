import { Link, useNavigate, useParams } from "@tanstack/react-router";
import { PencilIcon, PictureInPicture2Icon, SquareTerminalIcon, XIcon } from "lucide-react";
import { useState } from "react";

import { TerminalState, type Terminal } from "@molchuan/proto/node/v1/terminal";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import {
  ContextMenu,
  ContextMenuItem,
  ContextMenuPopup,
  ContextMenuSeparator,
  ContextMenuTrigger,
} from "~/components/ui/context-menu";
import { Hint } from "~/components/ui/hint";
import { getSetting } from "~/lib/settings";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { attempt } from "~/state/toast";

/** A live shell or agent CLI terminal under a workspace in the sidebar. */
export function TerminalRow({ nodeId, terminal }: { nodeId: string; terminal: Terminal }) {
  const params = useParams({ strict: false });
  const navigate = useNavigate();
  const [renaming, setRenaming] = useState(false);
  const id = terminal.name.slice("terminals/".length);
  const active = params.node === nodeId && params.terminal === id;
  const exited = terminal.state === TerminalState.EXITED;

  const rename = (title: string) => {
    setRenaming(false);
    if (!title || title === terminal.title) return;
    void attempt("无法重命名终端", () => nodeApi(nodeId).terminals.updateTerminal({ name: terminal.name, title }));
  };

  const close = async () => {
    if (getSetting("confirmTerminalClose") && terminal.state === TerminalState.RUNNING) {
      const ok = await confirm({
        title: `关闭终端「${terminal.title}」？`,
        description: "其中运行的进程会被结束。",
        action: "关闭",
        destructive: true,
      });
      if (!ok) return;
    }
    const done = await attempt("无法关闭终端", () => nodeApi(nodeId).terminals.killTerminal({ name: terminal.name }));
    if (done && active) void navigate({ to: "/" });
  };

  const icon = terminal.agent ? (
    <AgentIcon agent={terminal.agent} />
  ) : (
    <SquareTerminalIcon className={cn("size-4 shrink-0", terminal.persistent ? "text-clay/80" : "text-sidebar-muted-foreground")} />
  );

  if (renaming) {
    return (
      <li className="flex h-8 list-none items-center gap-2 rounded-lg ps-9 pe-2">
        {icon}
        <input
          autoFocus
          aria-label="终端名称"
          defaultValue={terminal.title}
          onFocus={(e) => e.currentTarget.select()}
          onBlur={(e) => rename(e.currentTarget.value.trim())}
          onKeyDown={(e) => {
            if (isComposing(e.nativeEvent) || (e.key !== "Enter" && e.key !== "Escape")) return;
            if (e.key === "Escape") e.currentTarget.value = terminal.title;
            e.currentTarget.blur();
          }}
          className="min-w-0 flex-1 rounded-sm bg-transparent px-1 text-[13px] text-sidebar-foreground outline-none ring-1 ring-ring/50 ring-inset focus:ring-ring"
        />
      </li>
    );
  }

  return (
    <ContextMenu>
      <ContextMenuTrigger
        render={
          <li className="group/row relative list-none [contain-intrinsic-size:auto_2rem] [content-visibility:auto]" />
        }
      >
        <Link
          to="/t/$node/$terminal"
          params={{ node: nodeId, terminal: id }}
          className={cn(
            "flex h-8 items-center gap-2 rounded-lg ps-9 pe-2 text-[13px] outline-none transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
            active
              ? "bg-sidebar-selected font-medium text-sidebar-foreground not-dark:ring-1 not-dark:ring-sidebar-border/70 not-dark:ring-inset hover:bg-sidebar-selected"
              : "text-sidebar-foreground/85",
          )}
        >
          {icon}
          <span
            className={cn("min-w-0 flex-1 truncate", exited && "text-sidebar-muted-foreground line-through")}
            title={terminal.title}
            onDoubleClick={active ? () => setRenaming(true) : undefined}
          >
            {terminal.title}
          </span>
          <span className="flex shrink-0 items-center gap-1.5 group-focus-within/row:invisible group-hover/row:invisible">
            {exited ? (
              <span className="text-2xs text-sidebar-muted-foreground">已退出</span>
            ) : terminal.attention ? (
              <span
                title={terminal.attentionReason || "终端需要关注"}
                className="size-2 shrink-0 rounded-full bg-warning status-pulse"
                aria-label="终端需要关注"
              />
            ) : terminal.busy ? (
              <span title="命令执行中" className="size-1.5 shrink-0 rounded-full bg-clay status-pulse" aria-label="命令执行中" />
            ) : null}
            {terminal.agent && (
              <span title={terminal.persistent ? "持久化 tmux 原版 CLI" : "原版 CLI"}>
                <SquareTerminalIcon
                  className={cn("size-3.5 shrink-0", terminal.persistent ? "text-clay/80" : "text-muted-foreground")}
                  aria-label="原版 CLI"
                />
              </span>
            )}
          </span>
        </Link>
        <span className="pointer-events-none absolute inset-y-0 right-1.5 flex items-center opacity-0 focus-within:pointer-events-auto focus-within:opacity-100 group-hover/row:pointer-events-auto group-hover/row:opacity-100">
          <Hint label="关闭终端">
            <Button
              variant="ghost"
              size="icon-xs"
              className="text-sidebar-muted-foreground hover:text-sidebar-foreground"
              aria-label={`关闭终端 ${terminal.title}`}
              onClick={() => void close()}
            >
              <XIcon className="size-3.5" />
            </Button>
          </Hint>
        </span>
      </ContextMenuTrigger>
      <ContextMenuPopup className="w-48">
        <ContextMenuItem onClick={() => setRenaming(true)}>
          <PencilIcon />
          重命名
        </ContextMenuItem>
        <ContextMenuItem onClick={() => window.open(`/t/${nodeId}/${id}`, "_blank", "popup,width=960,height=640")}>
          <PictureInPicture2Icon />
          在新窗口打开
        </ContextMenuItem>
        <ContextMenuSeparator />
        <ContextMenuItem variant="destructive" onClick={() => void close()}>
          <XIcon />
          关闭终端
        </ContextMenuItem>
      </ContextMenuPopup>
    </ContextMenu>
  );
}
