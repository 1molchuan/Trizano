// The files pane, after Claude Desktop's (research2/desktop-panes.md §6,
// the owner's image-6): open files as tabs, a path row with the tree's
// controls, then the preview beside the workspace's tree.

import { Code, ConnectError } from "@connectrpc/connect";
import {
  ChevronDownIcon,
  ChevronsDownUpIcon,
  CodeIcon,
  CopyIcon,
  DownloadIcon,
  EllipsisIcon,
  EyeIcon,
  FolderTreeIcon,
  ListTreeIcon,
  LocateFixedIcon,
  PanelsLeftRightIcon,
  PlayIcon,
  RefreshCwIcon,
  UploadIcon,
  WrapTextIcon,
} from "lucide-react";
import { use, useCallback, useEffect, useMemo, useRef, useState, type DragEvent } from "react";

import { useIsMobile } from "~/hooks/useMediaQuery";
import { useWidth } from "~/hooks/useWidth";

import type { Item } from "@molchuan/proto/node/v1/item";
import { SessionState } from "@molchuan/proto/node/v1/session";
import type { ProjectScript, Workspace } from "@molchuan/proto/node/v1/workspace";

import { EditorTab, editorModels, type EditorQuote, type RejectedHunk } from "~/components/editor";
import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame, PanePlacementContext } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { FileBreadcrumb } from "~/components/panes/files/FileBreadcrumb";
import { FileMenuItems } from "~/components/panes/files/FileMenuItems";
import { FilePreview } from "~/components/panes/files/FilePreview";
import { FileTabs } from "~/components/panes/files/FileTabs";
import { FileTree } from "~/components/panes/files/FileTree";
import {
  absolutePath,
  baseName,
  dirName,
  fileTarget,
  filesView,
  isRelativeRef,
  joinPath,
  nextReviewFile,
  rawUrl,
  relativeTo,
  useFilesView,
  useVersion,
} from "~/components/panes/files/files";
import { copyText } from "~/components/session/SessionActions";
import { confirm } from "~/components/ui/confirm";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import {
  Menu,
  MenuCheckboxItem,
  MenuItem,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuSub,
  MenuSubPopup,
  MenuSubTrigger,
  MenuTrigger,
} from "~/components/ui/menu";
import { isMarkdown } from "~/lib/fileIcon";
import { keysLabel, keysOf, useCommand } from "~/lib/keybindings";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { runScript, SCRIPT_ICONS, SCRIPT_SOURCE_LABELS, scriptsForFile, useScripts } from "~/lib/scripts";
import { setSetting, useSetting } from "~/lib/settings";
import { transferFiles } from "~/lib/uploads";
import { cn } from "~/lib/utils";
import { isExternalPath } from "~/lib/paths";
import { changesOf } from "~/lib/workLog";
import { annotationsStore } from "~/state/annotations";
import { DEFAULT_FILES, panes, useFiles, useFollowAgent, useIdeMode, useLayout, usePanes, wsKey, type FilesState } from "~/state/panes";
import { useReview } from "~/state/review";
import { timelineKey, useAppStore, useNode } from "~/state/store";
import { toast } from "~/state/toast";

const TREE_MIN = 160;
const TREE_MAX = 640;
/** Below this (a phone) the preview and the tree do not both fit: the tree floats over the preview while asked for. */
const SIDE_BY_SIDE_MIN = 440;
/** Below this in IDE mode, chat + editor + tree do not fit side by side and the tree folds into its button. */
const IDE_SIDE_BY_SIDE_MIN = 560;

/** The workspace's running sessions, as one string that changes when one starts or stops. */
function useRunning(nodeId: string, workspace: string): string {
  return useAppStore((s) =>
    Object.values(s.nodes[nodeId]?.sessions ?? {})
      .filter((x) => x.workspace === workspace && x.state === SessionState.RUNNING)
      .map((x) => x.name)
      .join(" "),
  );
}

/** Refreshes whenever a session of the workspace ends its turn: that is when agents have changed files. */
function useRefreshes(nodeId: string, workspace: string, key: string) {
  const running = useRunning(nodeId, workspace);
  const before = useRef(running);
  useEffect(() => {
    const now = running.split(" ");
    if (before.current.split(" ").some((name) => name !== "" && !now.includes(name))) filesView.refresh(key);
    before.current = running;
  }, [key, running]);
}

/**
 * The newest change to a workspace file in items, its key telling changes apart; with turnOnly, only one of the
 * turn under way.
 */
function latestFileChange(
  items: readonly Item[] | undefined,
  workspace: Workspace,
  worktreePath: string,
  turnOnly: boolean,
): { key: string; path: string } | null {
  if (!items || items.length === 0) return null;
  for (let i = items.length - 1; i >= 0; i--) {
    const it = items[i]!;
    if (turnOnly && it.body.case === "turnEnd") return null;
    if (it.body.case !== "tool") continue;
    const changes = changesOf(it.body.value);
    for (let j = changes.length - 1; j >= 0; j--) {
      const target = fileTarget(workspace, worktreePath, changes[j]!.path);
      if (target.kind === "workspace" && target.path !== "") {
        return { key: `${it.id}:${j}:${target.path}`, path: target.path };
      }
    }
  }
  return null;
}

function formatRejectedHunkQuote(h: RejectedHunk): string {
  const lines: string[] = [];
  if (h.original !== "") {
    for (const l of h.original.split("\n")) lines.push(`- ${l}`);
  }
  if (h.modified !== "") {
    for (const l of h.modified.split("\n")) lines.push(`+ ${l}`);
  }
  return lines.join("\n");
}

function focusSessionComposer(from: HTMLElement | null) {
  for (let el = from?.parentElement ?? null; el; el = el.parentElement) {
    const inputs = el.querySelectorAll<HTMLTextAreaElement>("textarea[data-composer-input]");
    for (const input of inputs) {
      if (!input.closest("[data-pane]")) {
        input.focus();
        return;
      }
    }
  }
}

export function FilesPane({ scope, nodeId, session, workspace }: PaneProps) {
  const key = wsKey(nodeId, workspace.name);
  const files = useFiles(key);
  const layout = useLayout(scope);
  const ide = useIdeMode(scope);
  const followAgent = useFollowAgent(scope);
  const isMobile = useIsMobile();
  const placement = use(PanePlacementContext);
  const review = useReview(nodeId, workspace.name);
  const { scripts: allScripts } = useScripts(nodeId, workspace.name);
  const reviewList = review?.review?.files ?? [];
  const reviewFiles = useMemo(() => new Map(reviewList.map((f) => [f.path, f])), [reviewList]);
  const reviewPaths = useMemo(() => reviewList.map((f) => f.path), [reviewList]);
  const items = useAppStore((s) => s.timelines[timelineKey(nodeId, session.name)]?.items);
  const running = session.state === SessionState.RUNNING;
  // Followed even when it lands with the turn's end, as a quick agent's edits do.
  const latestChange = useMemo(() => latestFileChange(items, workspace, session.worktreePath, false), [items, workspace, session.worktreePath]);
  const editingPath = useMemo(
    () => (running ? (latestFileChange(items, workspace, session.worktreePath, true)?.path ?? null) : null),
    [running, items, workspace, session.worktreePath],
  );
  // A file outside the workspace shows read-only, apart from the tree.
  const external = files.active !== null && isExternalPath(files.active);
  const useEditor = !isMobile && !external;
  const fileScripts = useMemo(
    () => (files.active && !external ? scriptsForFile(allScripts, files.active) : []),
    [allScripts, files.active, external],
  );
  const [runMenuOpen, setRunMenuOpen] = useState(false);
  const nextReview = files.active && !external ? nextReviewFile(reviewPaths, files.active) : undefined;
  const version = useVersion(key);
  const [sourceAsked, setSourceAsked] = useState(false);
  // A file opened at a line shows its source, a Markdown file too, until its rendering is asked for.
  const source = sourceAsked || files.line !== undefined;
  const setSource = (on: boolean) => {
    setSourceAsked(on);
    if (!on) set({ line: undefined });
  };
  const [dragging, setDragging] = useState(false);
  const dragDepth = useRef(0);
  const uploadInput = useRef<HTMLInputElement>(null);
  const uploadDir = useRef("");
  const set = (patch: Partial<FilesState>) => panes.setFiles(key, patch);
  useRefreshes(nodeId, workspace.name, key);

  const defaultUploadDir = () => {
    const cursor = useFilesView.getState().cursor[key];
    if (cursor) {
      const parent = dirName(cursor);
      const listing = useFilesView.getState().listings[`${key}:${parent}`];
      const entry = listing?.entries.find((e) => e.path === cursor);
      if (entry) return entry.directory ? entry.path : parent;
    }
    return files.active && !external ? dirName(files.active) : "";
  };

  const pickUpload = (dir: string) => {
    uploadDir.current = dir;
    uploadInput.current?.click();
  };

  const hasDraggedFiles = (e: DragEvent) => Array.from(e.dataTransfer.types).includes("Files");

  // The tree goes beside the editor, unless the pane is too narrow or a second column is open in IDE mode:
  // the tree folds into its toggle button and floats over the editor when opened.
  const [body, setBody] = useState<HTMLDivElement | null>(null);
  const bodyRef = useRef<HTMLDivElement | null>(null);
  bodyRef.current = body;
  const width = useWidth(body);
  const secondColumn = ide && layout.columns.length > 1 && layout.maximized !== "files";
  const sideBySideMin = ide ? IDE_SIDE_BY_SIDE_MIN : SIDE_BY_SIDE_MIN;
  const narrow = (width > 0 && width < sideBySideMin) || secondColumn;
  const [floating, setFloating] = useState(false);
  useEffect(() => {
    setFloating(false);
  }, [narrow]);

  // Follow the agent to the files it changes after the pane showed up, in IDE mode.
  const seenFollowRef = useRef<{ scope: string; key: string | null }>({ scope, key: latestChange?.key ?? null });
  useEffect(() => {
    if (seenFollowRef.current.scope !== scope) {
      seenFollowRef.current = { scope, key: latestChange?.key ?? null };
      return;
    }
    if (!latestChange) {
      seenFollowRef.current.key = null;
      return;
    }
    if (latestChange.key === seenFollowRef.current.key) return;
    seenFollowRef.current.key = latestChange.key;
    if (ide && followAgent && panes.followFile(scope, key, latestChange.path)) {
      setFloating(false);
    }
  }, [scope, key, ide, followAgent, latestChange]);
  const treeShown = narrow ? floating || !files.active : files.tree;
  const place = !narrow ? "beside" : files.active ? "over" : "alone";
  const showTree = (shown: boolean) => (narrow ? setFloating(shown) : set({ tree: shown }));

  const runActiveFileScript = useCallback(
    (script: ProjectScript) => {
      if (!files.active || external) return;
      const line = editorModels.cursorLine(key, files.active) || files.line || 0;
      void runScript(nodeId, scope, workspace, script, { file: files.active, line });
    },
    [files.active, files.line, external, key, nodeId, scope, workspace],
  );

  const paneActive = placement.mode === "sheet" || placement.active;
  useCommand(
    "file.save",
    () => {
      const active = files.active;
      if (!active || external) return;
      void editorModels.save(key, active).catch((err) => {
        const e = ConnectError.from(err);
        if (e.code !== Code.FailedPrecondition) toast("保存失败", e.rawMessage, { tone: "error" });
      });
    },
    useEditor && files.active !== null && paneActive,
  );
  useCommand(
    "file.run",
    () => {
      if (fileScripts.length === 1) runActiveFileScript(fileScripts[0]!);
      else if (fileScripts.length > 1) setRunMenuOpen(true);
    },
    files.active !== null && !external && fileScripts.length > 0 && paneActive,
  );

  const handleQuote = useCallback(
    (q: EditorQuote) => {
      annotationsStore.add(scope, `file:${q.path}:${q.startLine}-${q.endLine}`, q.text, "", {
        path: q.path,
        startLine: q.startLine,
        endLine: q.endLine,
      });
    },
    [scope],
  );

  const handleRejectWithReason = useCallback(
    (h: RejectedHunk) => {
      annotationsStore.add(scope, `reject:${h.path}:${h.startLine}-${h.endLine}`, formatRejectedHunkQuote(h), "已拒绝此处改动", {
        path: h.path,
        startLine: h.startLine,
        endLine: h.endLine,
      });
      requestAnimationFrame(() => focusSessionComposer(bodyRef.current));
    },
    [scope],
  );

  const handleUserEdit = useCallback(() => {
    if (ide) panes.setFollowAgent(scope, false);
  }, [ide, scope]);

  const closeTab = async (path: string) => {
    if (!isExternalPath(path) && editorModels.dirtyPaths(key).includes(path)) {
      const yes = await confirm({
        title: `放弃对「${baseName(path)}」的未保存修改？`,
        description: "关闭标签页后，未保存的编辑内容将会丢失。",
        action: "放弃并关闭",
        destructive: true,
      });
      if (!yes) return;
    }
    if (!isExternalPath(path)) editorModels.close(key, path);
    panes.closeFile(key, path);
  };

  const showInTree = (path: string) => {
    const reveal = () => filesView.reveal(key, path, path !== files.active);
    if (treeShown) return reveal();
    // A tree coming up first shows the open file; this comes after.
    showTree(true);
    requestAnimationFrame(reveal);
  };

  const open = (path: string, line?: number) => {
    panes.openFile(scope, key, path, line);
    setFloating(false);
  };

  /** A link of the Markdown file from leads from where that file is: a workspace path opens in the tree, any other read-only. */
  const openLink = (from: string, ref: string, line?: number) => {
    // Joined from where the file really is, so a ".." past the workspace's top leads out of it instead of stopping there.
    const base = isExternalPath(from) ? from : absolutePath(workspace, from);
    const to = isRelativeRef(ref) ? joinPath(dirName(base), ref) : ref;
    const target = fileTarget(workspace, "", to);
    if (target.path !== "") open(target.path, line);
  };

  // The tree is drawn no wider than its max-w lets it: the drag starts from what shows and stops where it stops.
  // While dragged the width goes to the tree directly; the store takes the final one.
  const treeRef = useRef<HTMLDivElement>(null);
  const treeWidthAt = (offset: number) => {
    const { treeWidth, treeSide, active } = usePanes.getState().files[key] ?? DEFAULT_FILES;
    const max = Math.min(TREE_MAX, width * (active ? 0.7 : 0.85));
    return Math.max(TREE_MIN, Math.min(max, Math.min(treeWidth, max) + (treeSide === "right" ? -offset : offset)));
  };

  const runButton =
    fileScripts.length === 1 ? (
      (() => {
        const only = fileScripts[0]!;
        const Icon = SCRIPT_ICONS[only.icon];
        return (
          <Hint
            label={
              <span className="flex items-center gap-2">
                运行 {only.name} <Kbd keys={keysOf("file.run")} />
              </span>
            }
            side="bottom"
          >
            <button
              type="button"
              aria-label={`运行 ${only.name}`}
              onClick={() => runActiveFileScript(only)}
              className="inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 text-muted-foreground text-xs transition-colors outline-none hover:bg-accent/70 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Icon className="size-3.5" />
              <span>运行</span>
            </button>
          </Hint>
        );
      })()
    ) : fileScripts.length > 1 ? (
      <Menu open={runMenuOpen} onOpenChange={setRunMenuOpen}>
        <MenuTrigger
          aria-label="运行当前文件脚本"
          title={`运行当前文件脚本（${keysLabel(keysOf("file.run"))}）`}
          className="inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 text-muted-foreground text-xs transition-colors outline-none hover:bg-accent/70 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent data-popup-open:text-foreground"
        >
          <PlayIcon className="size-3.5" />
          <span>运行</span>
          <ChevronDownIcon className="size-3 opacity-70" />
        </MenuTrigger>
        <MenuPopup align="end" className="w-60">
          {fileScripts.map((script) => {
            const Icon = SCRIPT_ICONS[script.icon];
            const source = SCRIPT_SOURCE_LABELS[script.source];
            return (
              <MenuItem key={script.id} title={script.command} onClick={() => runActiveFileScript(script)}>
                <Icon />
                <span className="min-w-0 flex-1 truncate">{script.name}</span>
                {source && <span className="ms-auto shrink-0 rounded bg-muted px-1.5 py-0.5 text-[10px] text-muted-foreground">{source}</span>}
              </MenuItem>
            );
          })}
        </MenuPopup>
      </Menu>
    ) : null;

  const followToggle =
    ide && !isMobile ? (
      <Hint label={followAgent ? "正在跟随智能体修改的文件（点击暂停）" : "已暂停跟随智能体（点击开启）"} side="bottom">
        <button
          type="button"
          aria-pressed={followAgent}
          onClick={() => panes.setFollowAgent(scope, !followAgent)}
          className={cn(
            "inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 text-xs transition-colors outline-none focus-visible:ring-2 focus-visible:ring-ring",
            followAgent ? "bg-accent text-foreground" : "text-muted-foreground hover:bg-accent/70 hover:text-foreground",
          )}
        >
          <LocateFixedIcon className={cn("size-3.5", followAgent && "text-primary")} />
          <span>跟随</span>
        </button>
      </Hint>
    ) : null;

  const tabs =
    files.tabs.length > 0 || runButton || followToggle ? (
      <div className="flex min-w-0 flex-1 items-center gap-1">
        {files.tabs.length > 0 ? (
          <FileTabs
            wsKey={key}
            tabs={files.tabs}
            active={files.active}
            editingPath={editingPath}
            reviewFiles={reviewFiles}
            onSelect={(path) => panes.selectFile(scope, key, path)}
            onClose={(path) => void closeTab(path)}
          />
        ) : (
          <div className="flex-1" />
        )}
        {(runButton || followToggle) && (
          <div className="ms-auto flex shrink-0 items-center gap-1">
            {runButton}
            {followToggle}
          </div>
        )}
      </div>
    ) : undefined;

  const toolbar = (
    <div className="flex h-8 shrink-0 items-center gap-1 border-divider border-b ps-2 pe-1.5">
      {external ? (
        <ExternalPath path={files.active!} worktree={session.worktreePath} />
      ) : (
        <FileBreadcrumb path={files.active} workspaceTitle={workspace.title} onPick={showInTree} />
      )}
      <div className="ms-auto flex shrink-0 items-center gap-1">
        <input
          ref={uploadInput}
          type="file"
          multiple
          className="hidden"
          onChange={(e) => {
            const list = Array.from(e.target.files ?? []);
            e.target.value = "";
            void filesView.upload(nodeId, key, workspace.name, uploadDir.current, list);
          }}
        />
        <PaneButton icon={UploadIcon} label="上传文件到工作区" onClick={() => pickUpload(defaultUploadDir())} />
        {files.active && !external && (
          <PaneButton
            icon={DownloadIcon}
            label="下载"
            render={<a href={rawUrl(nodeId, workspace.name, files.active, { download: true })} download />}
          />
        )}
        {treeShown && <PaneButton icon={ChevronsDownUpIcon} label="全部折叠" onClick={() => filesView.collapseAll(key)} />}
        <PaneButton
          icon={ListTreeIcon}
          label={treeShown ? "隐藏文件树" : "显示文件树"}
          aria-pressed={treeShown}
          disabled={narrow && !files.active}
          className="aria-pressed:bg-accent aria-pressed:text-foreground"
          onClick={() => showTree(!treeShown)}
        />
        <FilesMenu nodeId={nodeId} workspace={workspace} files={files} source={source} onSource={setSource} onRefresh={() => filesView.refresh(key)} />
      </div>
    </div>
  );

  return (
    <PaneFrame scope={scope} kind="files" tabs={tabs} toolbar={toolbar}>
      <div
        ref={setBody}
        onDragEnter={(e) => {
          if (!hasDraggedFiles(e)) return;
          e.preventDefault();
          dragDepth.current++;
          setDragging(true);
        }}
        onDragOver={(e) => {
          if (!hasDraggedFiles(e)) return;
          e.preventDefault();
          e.dataTransfer.dropEffect = "copy";
        }}
        onDragLeave={(e) => {
          if (!hasDraggedFiles(e)) return;
          dragDepth.current = Math.max(0, dragDepth.current - 1);
          if (dragDepth.current === 0) setDragging(false);
        }}
        onDrop={(e) => {
          if (!hasDraggedFiles(e)) return;
          dragDepth.current = 0;
          setDragging(false);
          // Dropped on a row of the tree, which uploads into that row's folder.
          if (e.isDefaultPrevented()) return;
          e.preventDefault();
          void filesView.upload(nodeId, key, workspace.name, defaultUploadDir(), transferFiles(e.dataTransfer));
        }}
        className={cn("relative flex h-full min-h-0", files.treeSide === "left" && "flex-row-reverse")}
      >
        {dragging && (
          <div className="pointer-events-none absolute inset-2 z-20 flex items-center justify-center rounded-xl border-2 border-primary/60 border-dashed bg-background/85 text-foreground text-sm font-medium backdrop-blur-[1px]">
            松开上传到 {defaultUploadDir() || workspace.title}
          </div>
        )}
        {(files.active || !narrow) && (
          <div className="relative min-w-0 flex-1" onPointerDown={() => setFloating(false)}>
            {files.active ? (
              (() => {
                const preview = (
                  <FilePreview
                    nodeId={nodeId}
                    workspace={workspace}
                    path={files.active}
                    line={files.line}
                    lineNonce={files.lineNonce}
                    version={version}
                    source={source}
                    onOpenLink={openLink}
                  />
                );
                return useEditor ? (
                  <EditorTab
                    nodeId={nodeId}
                    workspace={workspace.name}
                    wsKey={key}
                    path={files.active}
                    line={files.line}
                    lineNonce={files.lineNonce}
                    revealHunkNonce={files.hunkNonce}
                    reviewing={reviewFiles.has(files.active)}
                    reviewRev={Number(review?.rev ?? 0n)}
                    fallback={preview}
                    onQuote={handleQuote}
                    hasNextReviewFile={nextReview !== undefined}
                    onNextReviewFile={nextReview ? () => open(nextReview) : undefined}
                    onRejectWithReason={handleRejectWithReason}
                    onUserEdit={handleUserEdit}
                  />
                ) : (
                  preview
                );
              })()
            ) : (
              <PaneEmpty icon={FolderTreeIcon} action={files.tree ? undefined : { label: "显示文件树", run: () => showTree(true) }}>
                {files.tree ? "在文件树里选择一个文件。" : "没有打开的文件。"}
              </PaneEmpty>
            )}
          </div>
        )}
        {treeShown && place === "beside" && (
          <ResizeHandle
            orientation="vertical"
            label="调整文件树宽度"
            onDrag={(offset) => (treeRef.current!.style.width = `${treeWidthAt(offset)}px`)}
            onCommit={(offset) => set({ treeWidth: treeWidthAt(offset) })}
          />
        )}
        {treeShown && (
          <div
            ref={treeRef}
            className={cn(
              "min-w-0 shrink-0",
              {
                beside: files.active ? "max-w-[70%]" : "max-w-[85%]",
                over: cn(
                  "absolute inset-y-0 z-10 border-divider bg-background shadow-panel",
                  files.treeSide === "left" ? "left-0 border-r" : "right-0 border-l",
                ),
                alone: "flex-1",
              }[place],
            )}
            style={{ width: { beside: `${files.treeWidth}px`, over: `min(${files.treeWidth}px, 85%)`, alone: undefined }[place] }}
          >
            <FileTree nodeId={nodeId} wsKey={key} workspace={workspace} active={files.active} onOpen={open} onPickUpload={pickUpload} />
          </div>
        )}
      </div>
    </PaneFrame>
  );
}

const menuTriggerClass =
  "flex size-7 cursor-pointer items-center justify-center rounded-lg text-subtle outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent [&_svg]:size-4";

function FilesMenu(props: {
  nodeId: string;
  workspace: Workspace;
  files: FilesState;
  source: boolean;
  onSource: (source: boolean) => void;
  onRefresh: () => void;
}) {
  const { files } = props;
  const wrap = useSetting("codeWrap");
  const key = wsKey(props.nodeId, props.workspace.name);
  return (
    <Menu>
      <MenuTrigger aria-label="更多文件操作" className={menuTriggerClass}>
        <EllipsisIcon />
      </MenuTrigger>
      <MenuPopup align="end" className="w-56">
        {files.active && (
          <>
            {isExternalPath(files.active) ? (
              <ExternalFileMenuItems nodeId={props.nodeId} path={files.active} line={files.line} />
            ) : (
              <FileMenuItems nodeId={props.nodeId} workspace={props.workspace} path={files.active} line={files.line} />
            )}
            <MenuSeparator />
          </>
        )}
        <MenuCheckboxItem variant="switch" checked={wrap} onCheckedChange={(on) => setSetting("codeWrap", on)}>
          <span className="flex items-center gap-2">
            <WrapTextIcon className="-mx-0.5 size-4 opacity-80" />
            自动换行
          </span>
        </MenuCheckboxItem>
        {files.active && isMarkdown(files.active) && (
          <MenuItem onClick={() => props.onSource(!props.source)}>
            {props.source ? <EyeIcon /> : <CodeIcon />}
            {props.source ? "显示渲染" : "显示源码"}
          </MenuItem>
        )}
        <MenuSub>
          <MenuSubTrigger>
            <PanelsLeftRightIcon className="-mx-0.5" />
            文件树位置
          </MenuSubTrigger>
          <MenuSubPopup>
            <MenuRadioGroup value={files.treeSide} onValueChange={(side: FilesState["treeSide"]) => panes.setFiles(key, { treeSide: side })}>
              <MenuRadioItem value="left">左侧</MenuRadioItem>
              <MenuRadioItem value="right">右侧</MenuRadioItem>
            </MenuRadioGroup>
          </MenuSubPopup>
        </MenuSub>
        <MenuItem onClick={props.onRefresh}>
          <RefreshCwIcon />
          刷新
        </MenuItem>
      </MenuPopup>
    </Menu>
  );
}

/** In place of the breadcrumb for a file outside the workspace: what it is, and its whole path. */
function ExternalPath({ path, worktree }: { path: string; worktree: string }) {
  const inWorktree = worktree !== "" && relativeTo(worktree, path) !== null;
  return (
    <div className="flex min-w-0 items-center gap-2" title={`${path}（只读）`}>
      <span className="shrink-0 rounded-md border border-border bg-accent/60 px-1.5 py-0.5 text-[11px] text-muted-foreground">
        {inWorktree ? "Worktree" : "外部文件"}
      </span>
      <span className="min-w-0 truncate text-[13px] text-subtle" dir="rtl">
        <bdi>{path}</bdi>
      </span>
    </div>
  );
}

/** What can be done with a file outside the workspace: open it in the editor or copy its path. */
function ExternalFileMenuItems({ nodeId, path, line }: { nodeId: string; path: string; line?: number }) {
  const node = useNode(nodeId)!.node;
  const editor = editorOf(useSetting("editor"));
  const home = node.info?.homeDir;
  const full = path.startsWith("~/") && home ? `${home}${path.slice(1)}` : path;
  return (
    <>
      {useCanOpenIn() && (
        <MenuItem onClick={() => openIn(editor.id, node, full, { line })}>
          <editor.icon className="size-4" />在 {editor.title} 中打开
        </MenuItem>
      )}
      <MenuItem onClick={() => void copyText(full, "已复制路径")}>
        <CopyIcon />
        复制路径
      </MenuItem>
    </>
  );
}
