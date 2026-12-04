// "Open in VS Code ⌄": the workspace in this device's editor, plus the
// project's scripts (owner's image-4, after t3code's OpenInPicker and
// ProjectScriptsControl; MIT License, see web/LICENSE-t3code). In the header
// it is the editor's icon and a chevron, as Codex App's "Open" is; the name
// and the shortcut are in its hint.

import { CheckIcon, ChevronDownIcon, FolderIcon, MonitorIcon, PencilIcon, PlusIcon, SquareTerminalIcon } from "lucide-react";
import { useState } from "react";

import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { copyText } from "~/components/session/SessionActions";
import { ScriptDialog } from "~/components/session/ScriptDialog";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import { Menu, MenuGroup, MenuGroupLabel, MenuItem, MenuPopup, MenuSeparator, MenuTrigger } from "~/components/ui/menu";
import { BINDINGS } from "~/lib/keybindings";
import { EDITORS, editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { runScript, SCRIPT_ICONS, SCRIPT_SOURCE_LABELS, useScripts, workspaceScripts } from "~/lib/scripts";
import { setSetting, useSetting } from "~/lib/settings";
import { panes } from "~/state/panes";
import type { NodeData } from "~/state/store";

/** The path with the home directory as "~". */
function tildePath(path: string, home: string | undefined): string {
  return home && (path === home || path.startsWith(`${home}/`)) ? `~${path.slice(home.length)}` : path;
}

/** root is the directory the session works in: its worktree when it has one, else the workspace's. */
export function OpenInButton({ nodeId, node, workspace, scope, root }: { nodeId: string; node: NodeData; workspace: Workspace; scope: string; root: string }) {
  const editor = editorOf(useSetting("editor"));
  const [scriptsDialog, setScriptsDialog] = useState<"edit" | "add">();
  const { scripts: allScripts } = useScripts(nodeId, workspace.name);
  const wsScripts = workspaceScripts(allScripts);
  if (!useCanOpenIn()) return null;
  const open = (id = editor.id) => openIn(id, node.node, root, { directory: true });
  const place = root === workspace.path ? "工作区" : "Worktree";

  return (
    <div className="group/open hidden h-7 items-center rounded-lg border border-border/80 sm:flex">
      <Hint
        label={
          <span className="flex items-center gap-2">
            在 {editor.title} 中打开{place} <Kbd keys={BINDINGS.find((b) => b.command === "editor.open")!.keys} />
          </span>
        }
        side="bottom"
      >
        <button
          type="button"
          aria-label={`在 ${editor.title} 中打开${place}`}
          onClick={() => open()}
          className="flex h-full w-7 cursor-pointer items-center justify-center rounded-s-lg outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring"
        >
          <editor.icon className="size-4" />
        </button>
      </Hint>
      <span aria-hidden className="h-4 w-px bg-border opacity-0 transition-opacity group-hover/open:opacity-100" />
      <Menu>
        <MenuTrigger
          aria-label="打开方式与项目脚本"
          className="flex h-full w-5 cursor-pointer items-center justify-center rounded-e-lg text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent"
        >
          <ChevronDownIcon className="size-3.5" />
        </MenuTrigger>
        <MenuPopup align="end" className="w-72 p-1.5">
          <div className="flex items-start gap-2 px-2 py-1.5">
            <MonitorIcon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
            <div className="min-w-0 flex-1">
              <div className="truncate font-medium text-sm">{node.node.title}</div>
              <div className="truncate text-muted-foreground text-xs" title={root}>
                {tildePath(root, node.node.info?.homeDir)}
              </div>
            </div>
            <Hint label="复制路径">
              <button
                type="button"
                aria-label="复制路径"
                onClick={() => void copyText(root, "已复制路径")}
                className="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground hover:bg-accent hover:text-foreground [&_svg]:size-3.5"
              >
                <FolderIcon />
              </button>
            </Hint>
          </div>
          <MenuSeparator />
          <MenuGroup>
            <MenuGroupLabel>打开方式</MenuGroupLabel>
            {EDITORS.map((e) => (
              <MenuItem
                key={e.id}
                onClick={() => {
                  setSetting("editor", e.id);
                  open(e.id);
                }}
              >
                <e.icon className="size-4" />
                <span className="flex-1">{e.title}</span>
                {e.id === editor.id && <CheckIcon className="size-3.5 opacity-80" />}
              </MenuItem>
            ))}
          </MenuGroup>
          <MenuSeparator />
          <MenuGroup>
            <MenuGroupLabel>项目脚本</MenuGroupLabel>
            {wsScripts.map((script) => {
              const Icon = SCRIPT_ICONS[script.icon];
              const source = SCRIPT_SOURCE_LABELS[script.source];
              return (
                <MenuItem key={script.id} title={script.command} onClick={() => void runScript(nodeId, scope, workspace, script)}>
                  <Icon />
                  <span className="min-w-0 flex-1 truncate">运行 {script.name}</span>
                  {source && <span className="ms-auto shrink-0 rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">{source}</span>}
                </MenuItem>
              );
            })}
            <MenuItem onClick={() => setScriptsDialog("add")}>
              <PlusIcon />
              添加项目脚本
            </MenuItem>
            {allScripts.length > 0 && (
              <MenuItem onClick={() => setScriptsDialog("edit")}>
                <PencilIcon />
                编辑脚本…
              </MenuItem>
            )}
          </MenuGroup>
          <MenuSeparator />
          <MenuItem onClick={() => panes.open(scope, "terminal")}>
            <SquareTerminalIcon />
            在终端窗格中打开
          </MenuItem>
        </MenuPopup>
      </Menu>
      <ScriptDialog
        nodeId={nodeId}
        workspace={workspace}
        open={scriptsDialog !== undefined}
        onOpenChange={(open) => !open && setScriptsDialog(undefined)}
        initialAdd={scriptsDialog === "add"}
      />
    </div>
  );
}
