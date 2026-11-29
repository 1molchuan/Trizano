// Folder header follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/sidebar/SidebarProjectFolderHeader.tsx.

import { Link } from "@tanstack/react-router";
import { ChevronDownIcon, FolderIcon, PlusIcon } from "lucide-react";
import { useState } from "react";

import type { Session } from "@molchuan/proto/node/v1/session";
import type { Terminal } from "@molchuan/proto/node/v1/terminal";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { Hint } from "~/components/ui/hint";
import { Button } from "~/components/ui/button";
import { cn } from "~/lib/utils";

import { SessionRow, TerminalRow } from "./SessionRow";

const SHOWN = 6;

/** A workspace with its sessions and the agents running their own CLI in it. */
export function WorkspaceFolder(props: {
  nodeId: string;
  workspace: Workspace;
  sessions: Session[];
  terminals: Terminal[];
  /** Sessions are filtered by a search: show every one. */
  searching: boolean;
}) {
  const { nodeId, workspace, sessions, terminals, searching } = props;
  const [collapsed, setCollapsed] = useState(false);
  const [all, setAll] = useState(false);
  const shown = searching || all ? sessions : sessions.slice(0, SHOWN);
  const open = searching || !collapsed;

  return (
    <li className="group/workspace-folder relative list-none">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setCollapsed((c) => !c)}
        title={workspace.path}
        className="flex h-8 w-full cursor-pointer items-center gap-2.5 rounded-(--control-radius) px-(--sidebar-row-content-inset) text-left outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
      >
        <FolderIcon className="size-4 shrink-0 text-sidebar-muted-foreground" />
        <span className="min-w-0 flex-1 truncate font-medium text-sidebar-foreground/90 text-sm">{workspace.title}</span>
        <span className="text-sidebar-muted-foreground text-xs tabular-nums group-focus-within/workspace-folder:invisible group-hover/workspace-folder:invisible pointer-coarse:invisible">
          {sessions.length || ""}
        </span>
        <ChevronDownIcon className={cn("size-3 shrink-0 text-sidebar-muted-foreground transition-transform", !open && "-rotate-90")} />
      </button>
      <span className="absolute top-1 right-6 opacity-0 focus-within:opacity-100 group-hover/workspace-folder:opacity-100 pointer-coarse:opacity-100">
        <Hint label="新会话">
          <Button
            variant="ghost"
            size="icon-xs"
            render={<Link to="/" search={{ node: nodeId, workspace: workspace.name }} />}
            aria-label={`在 ${workspace.title} 新建会话`}
          >
            <PlusIcon />
          </Button>
        </Hint>
      </span>
      {open && (
        <ul className="flex flex-col gap-px">
          {terminals.map((t) => (
            <TerminalRow key={t.name} nodeId={nodeId} terminal={t} />
          ))}
          {shown.map((s) => (
            <SessionRow key={s.name} nodeId={nodeId} session={s} />
          ))}
          {shown.length < sessions.length && (
            <li className="list-none">
              <button
                type="button"
                onClick={() => setAll(true)}
                className="flex h-7 w-full items-center rounded-md ps-9 text-sidebar-muted-foreground text-xs hover:bg-sidebar-accent hover:text-sidebar-foreground"
              >
                显示更多（{sessions.length - shown.length}）
              </button>
            </li>
          )}
        </ul>
      )}
    </li>
  );
}
