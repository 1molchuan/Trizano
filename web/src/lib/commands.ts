// Unified IDE command registry shared by the top MenuBar and CommandPalette
// (docs/ide.md §17.3). Only real, working commands are included.

import { useMemo } from "react";
import { create } from "zustand";

import type { ProjectScript, Workspace } from "@trizano/proto/node/v1/workspace";

import { activeEditor, editorModels, useEditorStatus } from "~/components/editor";
import { useNavHistory } from "~/components/ide/history";
import { ideLayout, useIdeLayout, type IdeView } from "~/components/ide/layout";
import { closeFileTab, saveFile } from "~/components/panes/files/FileEditor";
import { confirm } from "~/components/ui/confirm";
import { isMarkdown } from "~/lib/fileIcon";
import { IDE_SETTINGS_URI } from "~/lib/ideSettings";
import { keysOf, run as runCommand } from "~/lib/keybindings";
import { isExternalPath } from "~/lib/paths";
import { isMac } from "~/lib/platform";
import { runScript, SCRIPT_SOURCE_LABELS, scriptsForFile, useScripts, workspaceScripts as filterWorkspaceScripts } from "~/lib/scripts";
import { setSetting, useSetting } from "~/lib/settings";
import { DEFAULT_FILES, panes, useFiles, useMarkdownMode, usePanes, wsKey } from "~/state/panes";

export type IdeMenuId = "file" | "edit" | "selection" | "view" | "go" | "run" | "terminal" | "help";

export const IDE_MENUS: readonly { id: IdeMenuId; label: string }[] = [
  { id: "file", label: "文件" },
  { id: "edit", label: "编辑" },
  { id: "selection", label: "选择" },
  { id: "view", label: "查看" },
  { id: "go", label: "转到" },
  { id: "run", label: "运行" },
  { id: "terminal", label: "终端" },
  { id: "help", label: "帮助" },
];

export interface IdeCommand {
  id: string;
  menu: IdeMenuId;
  /** Visual group inside the menu; a separator renders whenever group changes. */
  group: number;
  title: string;
  hint?: string;
  badge?: string;
  keywords?: string[];
  keys?: string;
  checked?: boolean;
  disabled?: boolean;
  /** Omitted from the command palette when false. */
  palette?: boolean;
  run(): void;
}

export interface IdeCommandContext {
  hasWorkspace: boolean;
  hasActiveTab: boolean;
  hasEditor: boolean;
  isMarkdown: boolean;
  tabCount: number;
  canBack: boolean;
  canForward: boolean;
  sidebar: boolean;
  panel: boolean;
  aux: boolean;
  codeWrap: boolean;
  minimap: boolean;
  fileScripts: readonly ProjectScript[];
  workspaceScripts: readonly ProjectScript[];
  actions: {
    newFile(): void;
    openProject(): void;
    openFolder(): void;
    saveFile(): void;
    closeTab(): void;
    closeAllTabs(): void;
    editorAction(id: string): void;
    openPalette(): void;
    showView(view: IdeView): void;
    toggleSidebar(): void;
    togglePanel(): void;
    toggleAux(): void;
    toggleCodeWrap(): void;
    toggleMinimap(): void;
    toggleMarkdownPreview(): void;
    navBack(): void;
    navForward(): void;
    openFilePicker(): void;
    runFileScript(script: ProjectScript): void;
    runWorkspaceScript(script: ProjectScript): void;
    newTerminal(): void;
    openShortcuts(): void;
    openSettings(): void;
    openSettingsJson(): void;
  };
}

/** Pure command table builder for both MenuBar and IDE CommandPalette. */
export function buildIdeCommands(ctx: IdeCommandContext): IdeCommand[] {
  const { actions: a } = ctx;
  const replaceKeys = isMac ? "mod+alt+f" : "mod+h";
  const cursorBelowKeys = isMac ? "mod+alt+arrowdown" : "ctrl+alt+arrowdown";
  const commands: IdeCommand[] = [
    // File
    { id: "file.new", menu: "file", group: 1, title: "新建文件", keywords: ["new", "创建"], disabled: !ctx.hasWorkspace, run: a.newFile },
    { id: "file.openProject", menu: "file", group: 1, title: "打开项目…", keywords: ["切换项目", "工作区", "open"], run: a.openProject },
    { id: "file.openFolder", menu: "file", group: 1, title: "打开文件夹…", keywords: ["添加工作区", "新建工作区", "folder", "workspace"], run: a.openFolder },
    { id: "file.save", menu: "file", group: 2, title: "保存", keys: keysOf("file.save"), keywords: ["save"], disabled: !ctx.hasEditor, run: a.saveFile },
    { id: "file.closeTab", menu: "file", group: 3, title: "关闭当前标签", keywords: ["close", "tab"], disabled: !ctx.hasActiveTab, run: a.closeTab },
    { id: "file.closeAllTabs", menu: "file", group: 3, title: "关闭全部标签", keywords: ["close all"], disabled: ctx.tabCount === 0, run: a.closeAllTabs },

    // Edit
    { id: "edit.undo", menu: "edit", group: 1, title: "撤销", keys: "mod+z", disabled: !ctx.hasEditor, run: () => a.editorAction("undo") },
    { id: "edit.redo", menu: "edit", group: 1, title: "重做", keys: "mod+shift+z", disabled: !ctx.hasEditor, run: () => a.editorAction("redo") },
    { id: "edit.find", menu: "edit", group: 2, title: "查找", keys: "mod+f", keywords: ["find", "搜索"], disabled: !ctx.hasEditor, run: () => a.editorAction("actions.find") },
    {
      id: "edit.replace",
      menu: "edit",
      group: 2,
      title: "替换",
      keys: replaceKeys,
      keywords: ["replace"],
      disabled: !ctx.hasEditor,
      run: () => a.editorAction("editor.action.startFindReplaceAction"),
    },

    // Selection
    { id: "selection.selectAll", menu: "selection", group: 1, title: "全选", keys: "mod+a", disabled: !ctx.hasEditor, run: () => a.editorAction("editor.action.selectAll") },
    {
      id: "selection.nextMatch",
      menu: "selection",
      group: 2,
      title: "选择下一个相同词",
      keys: "mod+d",
      disabled: !ctx.hasEditor,
      run: () => a.editorAction("editor.action.addSelectionToNextFindMatch"),
    },
    {
      id: "selection.cursorBelow",
      menu: "selection",
      group: 2,
      title: "向下添加光标",
      keys: cursorBelowKeys,
      disabled: !ctx.hasEditor,
      run: () => a.editorAction("editor.action.insertCursorBelow"),
    },

    // View
    { id: "view.palette", menu: "view", group: 1, title: "命令面板", keys: keysOf("palette.toggle"), palette: false, run: a.openPalette },
    { id: "view.files", menu: "view", group: 2, title: "资源管理器", keys: keysOf("pane.files"), keywords: ["文件树", "explorer"], disabled: !ctx.hasWorkspace, run: () => a.showView("files") },
    { id: "view.search", menu: "view", group: 2, title: "搜索", keywords: ["search"], disabled: !ctx.hasWorkspace, run: () => a.showView("search") },
    { id: "view.review", menu: "view", group: 2, title: "待审阅", keywords: ["review", "改动"], disabled: !ctx.hasWorkspace, run: () => a.showView("review") },
    { id: "view.git", menu: "view", group: 2, title: "源代码管理", keys: keysOf("pane.diff"), keywords: ["git", "scm", "更改"], disabled: !ctx.hasWorkspace, run: () => a.showView("git") },
    { id: "view.extensions", menu: "view", group: 2, title: "扩展", keywords: ["extensions", "插件", "脚本"], disabled: !ctx.hasWorkspace, run: () => a.showView("extensions") },
    { id: "view.sidebar", menu: "view", group: 3, title: "主侧栏", keys: keysOf("sidebar.toggle"), checked: ctx.sidebar, disabled: !ctx.hasWorkspace, run: a.toggleSidebar },
    { id: "view.panel", menu: "view", group: 3, title: "底部面板", keys: keysOf("pane.terminal"), checked: ctx.panel, disabled: !ctx.hasWorkspace, run: a.togglePanel },
    { id: "view.aux", menu: "view", group: 3, title: "对话面板", keys: keysOf("pane.toggleArea"), checked: ctx.aux, disabled: !ctx.hasWorkspace, run: a.toggleAux },
    { id: "view.wordWrap", menu: "view", group: 4, title: "自动换行", keywords: ["wrap"], checked: ctx.codeWrap, run: a.toggleCodeWrap },
    { id: "view.minimap", menu: "view", group: 4, title: "小地图", keywords: ["minimap"], checked: ctx.minimap, run: a.toggleMinimap },
    {
      id: "view.markdownPreview",
      menu: "view",
      group: 4,
      title: "切换 Markdown 预览",
      keywords: ["markdown", "preview", "渲染", "源码"],
      disabled: !ctx.isMarkdown,
      run: a.toggleMarkdownPreview,
    },

    // Go
    { id: "go.back", menu: "go", group: 1, title: "返回", keys: keysOf("nav.back"), keywords: ["后退", "back"], disabled: !ctx.hasWorkspace || !ctx.canBack, run: a.navBack },
    { id: "go.forward", menu: "go", group: 1, title: "前进", keys: keysOf("nav.forward"), keywords: ["forward"], disabled: !ctx.hasWorkspace || !ctx.canForward, run: a.navForward },
    { id: "go.file", menu: "go", group: 2, title: "转到文件", keys: keysOf("file.picker"), keywords: ["跳转", "文件"], disabled: !ctx.hasWorkspace, run: a.openFilePicker },
    {
      id: "go.line",
      menu: "go",
      group: 2,
      title: "转到行",
      keys: "ctrl+g",
      keywords: ["跳转行", "goto line"],
      disabled: !ctx.hasEditor,
      run: () => a.editorAction("editor.action.gotoLine"),
    },

    // Run
    {
      id: "run.file",
      menu: "run",
      group: 1,
      title: ctx.fileScripts.length === 1 ? `运行当前文件（${ctx.fileScripts[0]!.name}）` : "运行当前文件",
      keys: keysOf("file.run"),
      keywords: ["脚本", "run"],
      disabled: !ctx.hasWorkspace || ctx.fileScripts.length === 0,
      run: () => {
        if (ctx.fileScripts.length > 0) a.runFileScript(ctx.fileScripts[0]!);
      },
    },
    ...(ctx.workspaceScripts.length > 0
      ? ctx.workspaceScripts.map((script) => ({
          id: `run.script:${script.id}`,
          menu: "run" as const,
          group: 2,
          title: `运行 ${script.name}`,
          hint: script.command,
          badge: SCRIPT_SOURCE_LABELS[script.source],
          keywords: ["任务", "脚本", ...(SCRIPT_SOURCE_LABELS[script.source] ? [SCRIPT_SOURCE_LABELS[script.source]!] : [])],
          run: () => a.runWorkspaceScript(script),
        }))
      : [
          {
            id: "run.task",
            menu: "run" as const,
            group: 2,
            title: "运行任务",
            disabled: true,
            palette: false,
            run: () => {},
          },
        ]),

    // Terminal
    { id: "terminal.new", menu: "terminal", group: 1, title: "新建终端", keys: keysOf("terminal.new"), disabled: !ctx.hasWorkspace, run: a.newTerminal },
    { id: "terminal.toggle", menu: "terminal", group: 1, title: "切换终端面板", keys: keysOf("pane.terminal"), disabled: !ctx.hasWorkspace, run: a.togglePanel },

    // Help
    { id: "help.shortcuts", menu: "help", group: 1, title: "快捷键", keys: keysOf("shortcuts.show"), run: a.openShortcuts },
    { id: "help.settings", menu: "help", group: 1, title: "设置", keys: keysOf("settings.open"), keywords: ["偏好", "选项"], run: a.openSettings },
    {
      id: "help.settingsJson",
      menu: "help",
      group: 1,
      title: "打开 settings.json",
      keywords: ["settings.json", "json", "偏好", "配置"],
      disabled: !ctx.hasWorkspace,
      run: a.openSettingsJson,
    },
  ];
  return commands;
}

// --- Shared lightweight signals between IDE window components and commands ---

let projectPickerOpener: (() => void) | undefined;

export function registerProjectPickerOpener(open: () => void): () => void {
  projectPickerOpener = open;
  return () => {
    if (projectPickerOpener === open) projectPickerOpener = undefined;
  };
}

export function openProjectPicker() {
  projectPickerOpener?.();
}

let addWorkspaceOpener: (() => void) | undefined;

export function registerAddWorkspaceOpener(open: () => void): () => void {
  addWorkspaceOpener = open;
  return () => {
    if (addWorkspaceOpener === open) addWorkspaceOpener = undefined;
  };
}

export function openAddWorkspace() {
  addWorkspaceOpener?.();
}

export const useNewFileSignal = create<{ wsKey: string; nonce: number } | null>(() => null);

export function requestNewFile(key: string) {
  ideLayout.set({ view: "files", sidebar: true });
  useNewFileSignal.setState((s) => ({ wsKey: key, nonce: (s?.nonce ?? 0) + 1 }));
}

export function consumeNewFileSignal() {
  useNewFileSignal.setState(null);
}

async function closeAllFileTabs(key: string) {
  const { tabs } = usePanes.getState().files[key] ?? DEFAULT_FILES;
  if (tabs.length === 0) return;
  const dirty = editorModels.dirtyPaths(key).filter((p) => tabs.includes(p));
  if (dirty.length > 0) {
    const yes = await confirm({
      title: `放弃 ${dirty.length} 个文件的未保存修改并关闭全部标签？`,
      description: "关闭后，未保存的编辑内容将会丢失。",
      action: "全部放弃并关闭",
      destructive: true,
    });
    if (!yes) return;
  }
  for (const path of tabs) {
    if (!isExternalPath(path)) editorModels.close(key, path);
    panes.closeFile(key, path);
  }
}

export interface IdeTarget {
  nodeId: string;
  workspace: Workspace;
  scope: string;
}

/** React hook returning the unified IDE commands for either the welcome page or an open project. */
export function useIdeCommands(target: IdeTarget | undefined): IdeCommand[] {
  const key = target ? wsKey(target.nodeId, target.workspace.name) : "";
  const layout = useIdeLayout();
  const files = useFiles(key);
  const editorStatus = useEditorStatus();
  const nav = useNavHistory(key);
  const codeWrap = useSetting("codeWrap");
  const minimap = useSetting("editorMinimap");
  const { scripts } = useScripts(target?.nodeId ?? "", target?.workspace.name);

  const active = target ? files.active : null;
  const activeMarkdown = active !== null && isMarkdown(active);
  const mdMode = useMarkdownMode(key, active ?? "");
  const hasEditor = target !== undefined && editorStatus !== null && editorStatus.wsKey === key && editorStatus.path === active;
  const fileScripts = useMemo(() => (target && active && !isExternalPath(active) ? scriptsForFile(scripts, active) : []), [target, scripts, active]);
  const wsScripts = useMemo(() => (target ? filterWorkspaceScripts(scripts) : []), [target, scripts]);

  return useMemo(
    () =>
      buildIdeCommands({
        hasWorkspace: target !== undefined,
        hasActiveTab: active !== null,
        hasEditor,
        isMarkdown: activeMarkdown,
        tabCount: target ? files.tabs.length : 0,
        canBack: nav.canBack,
        canForward: nav.canForward,
        sidebar: layout.sidebar,
        panel: layout.panel,
        aux: layout.aux,
        codeWrap,
        minimap,
        fileScripts,
        workspaceScripts: wsScripts,
        actions: {
          newFile: () => target && requestNewFile(key),
          openProject: openProjectPicker,
          openFolder: openAddWorkspace,
          saveFile: () => target && active && saveFile(key, active),
          closeTab: () => target && active && void closeFileTab(key, active),
          closeAllTabs: () => target && void closeAllFileTabs(key),
          editorAction: (id) => activeEditor.trigger(id),
          openPalette: () => runCommand("palette.toggle"),
          showView: (view) => ideLayout.set({ view, sidebar: true }),
          toggleSidebar: () => ideLayout.toggle("sidebar"),
          togglePanel: () => ideLayout.toggle("panel"),
          toggleAux: () => ideLayout.toggle("aux"),
          toggleCodeWrap: () => setSetting("codeWrap", !codeWrap),
          toggleMinimap: () => setSetting("editorMinimap", !minimap),
          toggleMarkdownPreview: () => target && active && panes.setMarkdownMode(key, active, mdMode === "source" ? "render" : "source"),
          navBack: () => runCommand("nav.back"),
          navForward: () => runCommand("nav.forward"),
          openFilePicker: () => runCommand("file.picker"),
          runFileScript: (script) => {
            if (!target || !active) return;
            ideLayout.set({ panel: true });
            void runScript(target.nodeId, target.scope, target.workspace, script, {
              file: active,
              line: editorModels.cursorLine(key, active),
            });
          },
          runWorkspaceScript: (script) => {
            if (!target) return;
            ideLayout.set({ panel: true });
            void runScript(target.nodeId, target.scope, target.workspace, script);
          },
          newTerminal: () => runCommand("terminal.new"),
          openShortcuts: () => runCommand("shortcuts.show"),
          openSettings: () => runCommand("settings.open"),
          openSettingsJson: () => target && panes.showFile(key, IDE_SETTINGS_URI),
        },
      }),
    [target, key, active, activeMarkdown, mdMode, hasEditor, files.tabs.length, nav.canBack, nav.canForward, layout.sidebar, layout.panel, layout.aux, codeWrap, minimap, fileScripts, wsScripts],
  );
}
