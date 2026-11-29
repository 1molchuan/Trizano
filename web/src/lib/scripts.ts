// Project scripts: commands kept with a workspace and run in a terminal of
// their own, after t3code's ProjectScriptsControl (MIT License, see
// web/LICENSE-t3code).

import { BugIcon, FlaskConicalIcon, HammerIcon, ListChecksIcon, PlayIcon, Settings2Icon, type LucideIcon } from "lucide-react";

import { TerminalState } from "@molchuan/proto/node/v1/terminal";
import { ScriptIcon, type ProjectScript, type Workspace } from "@molchuan/proto/node/v1/workspace";

import { nodeApi } from "~/rpc/client";
import { panes, wsKey } from "~/state/panes";
import { useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

export const SCRIPT_ICONS: Record<ScriptIcon, LucideIcon> = {
  [ScriptIcon.UNSPECIFIED]: PlayIcon,
  [ScriptIcon.TEST]: FlaskConicalIcon,
  [ScriptIcon.LINT]: ListChecksIcon,
  [ScriptIcon.BUILD]: HammerIcon,
  [ScriptIcon.DEBUG]: BugIcon,
  [ScriptIcon.CONFIGURE]: Settings2Icon,
};

export const SCRIPT_ICON_TITLES: Record<ScriptIcon, string> = {
  [ScriptIcon.UNSPECIFIED]: "播放",
  [ScriptIcon.TEST]: "测试",
  [ScriptIcon.LINT]: "检查",
  [ScriptIcon.BUILD]: "构建",
  [ScriptIcon.DEBUG]: "调试",
  [ScriptIcon.CONFIGURE]: "配置",
};

/** Shows the script's running terminal in the terminal pane, starting one when there is none. */
export async function runScript(nodeId: string, scope: string, workspace: Workspace, script: ProjectScript): Promise<void> {
  const key = wsKey(nodeId, workspace.name);
  const running = Object.values(useAppStore.getState().nodes[nodeId]!.terminals).find(
    (t) => t.workspace === workspace.name && t.script === script.id && t.state === TerminalState.RUNNING,
  );
  if (running) return panes.openTerminal(scope, key, running.name);
  const res = await attempt(`无法运行「${script.name}」`, () =>
    nodeApi(nodeId).terminals.createTerminal({ workspace: workspace.name, script: script.id }),
  );
  if (res) panes.openTerminal(scope, key, res.terminal!.name);
}
