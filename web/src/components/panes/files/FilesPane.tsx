// The files pane, after Claude Desktop's (research2/desktop-panes.md §6,
// the owner's image-6): open files as tabs, a path row with the tree's
// controls, then the preview beside the workspace's tree.

import {
  ChevronsDownUpIcon,
  CopyIcon,
  DownloadIcon,
  EllipsisIcon,
  FolderTreeIcon,
  ListTreeIcon,
  PanelsLeftRightIcon,
  RefreshCwIcon,
  UploadIcon,
  WrapTextIcon,
} from "lucide-react";
import { use, useEffect, useMemo, useRef, useState, type DragEvent } from "react";

import { useWidth } from "~/hooks/useWidth";

import { SessionState } from "@trizano/proto/node/v1/session";
import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame, PanePlacementContext } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { FileBreadcrumb } from "~/components/panes/files/FileBreadcrumb";
import { FileMenuItems } from "~/components/panes/files/FileMenuItems";
import { FileTabs } from "~/components/panes/files/FileTabs";
import { FileTree } from "~/components/panes/files/FileTree";
import { RunButton } from "~/components/panes/files/RunButton";
import {
  closeFileTab,
  EditFileButton,
  ExternalPath,
  MarkdownModeButton,
  OpenFile,
  saveFile,
  useEditingPath,
  useEditsFile,
  useFileInEditor,
  useRefreshes,
} from "~/components/panes/files/FileEditor";
import { dirName, filesView, rawUrl, useFilesView } from "~/components/panes/files/files";
import { copyText } from "~/components/session/SessionActions";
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
import { ReviewButton, ReviewPage } from "~/components/editor/ReviewPage";
import { isPdf } from "~/lib/fileIcon";
import { useCommand } from "~/lib/keybindings";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { setSetting, useSetting } from "~/lib/settings";
import { transferFiles } from "~/lib/uploads";
import { cn } from "~/lib/utils";
import { isExternalPath } from "~/lib/paths";
import { DEFAULT_FILES, panes, useFiles, usePanes, wsKey, type FilesState } from "~/state/panes";
import { useReview } from "~/state/review";
import { timelineKey, useAppStore, useNode } from "~/state/store";

const TREE_MIN = 160;
const TREE_MAX = 640;
/** Below this (a phone) the preview and the tree do not both fit: the tree floats over the preview while asked for. */
const SIDE_BY_SIDE_MIN = 440;

export function FilesPane({ scope, nodeId, session, workspace }: PaneProps) {
  const key = wsKey(nodeId, workspace.name);
  const files = useFiles(key);
  const placement = use(PanePlacementContext);
  const review = useReview(nodeId, workspace.name);
  const reviewList = review?.review?.files ?? [];
  const reviewFiles = useMemo(() => new Map(reviewList.map((f) => [f.path, f])), [reviewList]);
  const items = useAppStore((s) => s.timelines[timelineKey(nodeId, session.name)]?.items);
  const editingPath = useEditingPath(items, workspace, session.worktreePath, session.state === SessionState.RUNNING);
  // A file outside the workspace shows read-only, apart from the tree.
  const external = files.active !== null && isExternalPath(files.active);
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

  // The tree goes beside the editor, unless the pane is too narrow (a phone): the tree folds into its toggle
  // button and floats over the editor when opened.
  const [body, setBody] = useState<HTMLDivElement | null>(null);
  const width = useWidth(body);
  const narrow = width > 0 && width < SIDE_BY_SIDE_MIN;
  const [floating, setFloating] = useState(false);
  useEffect(() => {
    setFloating(false);
  }, [narrow]);
  const shown = files.review?.path ?? files.active;
  const treeShown = narrow ? floating || !shown : files.tree;
  const place = !narrow ? "beside" : shown ? "over" : "alone";
  const showTree = (shown: boolean) => (narrow ? setFloating(shown) : set({ tree: shown }));

  const editsFile = useEditsFile(files.active);
  const inEditor = useFileInEditor(key, files.active, true) && !files.review;
  const canEdit = files.active !== null && editsFile && !isPdf(files.active);
  const paneActive = placement.mode === "sheet" || placement.active;
  useCommand("file.save", () => saveFile(key, files.active!), inEditor && paneActive);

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

  // The tree is drawn no wider than its max-w lets it: the drag starts from what shows and stops where it stops.
  // While dragged the width goes to the tree directly; the store takes the final one.
  const treeRef = useRef<HTMLDivElement>(null);
  const treeWidthAt = (offset: number) => {
    const { treeWidth, treeSide, active } = usePanes.getState().files[key] ?? DEFAULT_FILES;
    const max = Math.min(TREE_MAX, width * (active ? 0.7 : 0.85));
    return Math.max(TREE_MIN, Math.min(max, Math.min(treeWidth, max) + (treeSide === "right" ? -offset : offset)));
  };

  const tabs =
    files.tabs.length > 0 ? (
      <div className="flex min-w-0 flex-1 items-center gap-1">
        <FileTabs
          wsKey={key}
          tabs={files.tabs}
          active={files.review ? null : files.active}
          editingPath={editingPath}
          reviewFiles={reviewFiles}
          onSelect={(path) => panes.selectFile(key, path)}
          onClose={(path) => void closeFileTab(key, path)}
        />
        {!files.review && files.active && <MarkdownModeButton wsKey={key} path={files.active} />}
        {!files.review && files.active && canEdit && !inEditor && <EditFileButton wsKey={key} path={files.active} />}
        {!files.review && files.active && !external && <RunButton nodeId={nodeId} scope={scope} workspace={workspace} path={files.active} active={paneActive} />}
      </div>
    ) : undefined;

  const toolbar = (
    <div className="flex h-8 shrink-0 items-center gap-1 border-divider border-b ps-2 pe-1.5">
      {files.review ? <span className="truncate">目录待审阅</span> : external ? (
        <ExternalPath path={files.active!} worktree={session.worktreePath} />
      ) : (
        <FileBreadcrumb path={files.active} workspaceTitle={workspace.title} onPick={showInTree} />
      )}
      <div className="ms-auto flex shrink-0 items-center gap-1">
        {!files.review && <ReviewButton id={key} path={files.active} review={review} />}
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
        {!files.review && files.active && !external && (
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
          disabled={narrow && !shown}
          className="aria-pressed:bg-accent aria-pressed:text-foreground"
          onClick={() => showTree(!treeShown)}
        />
        <FilesMenu nodeId={nodeId} workspace={workspace} files={files} onRefresh={() => filesView.refresh(key)} />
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
        {(shown || !narrow) && (
          <div className="relative min-w-0 flex-1" onPointerDown={() => setFloating(false)}>
            {files.review ? (
              <ReviewPage nodeId={nodeId} workspace={workspace.name} scope={scope} entry={review} path={files.review.path} />
            ) : files.active ? (
              <OpenFile
                nodeId={nodeId}
                workspace={workspace}
                files={{ ...files, active: files.active }}
                scope={scope}
                review={review}
                previewFirst
                onOpen={open}
                onUserEdit={() => panes.setFileEditMode(key, files.active!, true)}
              />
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
                beside: shown ? "max-w-[70%]" : "max-w-[85%]",
                over: cn(
                  "absolute inset-y-0 z-10 border-divider bg-background shadow-panel",
                  files.treeSide === "left" ? "left-0 border-r" : "right-0 border-l",
                ),
                alone: "flex-1",
              }[place],
            )}
            style={{ width: { beside: `${files.treeWidth}px`, over: `min(${files.treeWidth}px, 85%)`, alone: undefined }[place] }}
          >
            <FileTree
              nodeId={nodeId}
              wsKey={key}
              workspace={workspace}
              active={files.active}
              onOpen={(path, preview) => {
                if (preview) panes.previewFile(key, path);
                else open(path);
                setFloating(false);
              }}
              onPickUpload={pickUpload}
            />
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
