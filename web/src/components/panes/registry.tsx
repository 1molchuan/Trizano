import { DiffIcon, FolderIcon, ListIcon, MessageCircleIcon, SquareTerminalIcon, type LucideIcon } from "lucide-react";
import type { JSX } from "react";

import type { Agent } from "@molchuan/proto/node/v1/agent";
import type { Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { DiffPane } from "~/components/panes/diff/DiffPane";
import { FilesPane } from "~/components/panes/files/FilesPane";
import { SideChatPane } from "~/components/panes/sidechat/SideChatPane";
import { TasksPane } from "~/components/panes/tasks/TasksPane";
import { TerminalsPane } from "~/components/panes/terminal/TerminalsPane";
import type { CommandId } from "~/lib/keybindings";
import type { PaneKind } from "~/state/panes";

export interface PaneProps {
  scope: string;
  nodeId: string;
  session: Session;
  workspace: Workspace;
  agent: Agent | undefined;
}

/** Every pane, in the toolbar's order. */
export const PANES: Record<PaneKind, { title: string; icon: LucideIcon; command: CommandId; component: (p: PaneProps) => JSX.Element }> = {
  tasks: { title: "后台任务", icon: ListIcon, command: "pane.tasks", component: TasksPane },
  terminal: { title: "终端", icon: SquareTerminalIcon, command: "pane.terminal", component: TerminalsPane },
  diff: { title: "差异", icon: DiffIcon, command: "pane.diff", component: DiffPane },
  files: { title: "文件", icon: FolderIcon, command: "pane.files", component: FilesPane },
  sidechat: { title: "侧栏对话", icon: MessageCircleIcon, command: "pane.sidechat", component: SideChatPane },
};

export const PANE_KINDS = Object.keys(PANES) as PaneKind[];
