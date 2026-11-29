// The files pane, after Claude Desktop's (research2/desktop-panes.md §6,
// the owner's image-6): open files as tabs, a path row with the tree's
// controls, then the preview beside the workspace's tree.

import {
  ChevronsDownUpIcon,
  CodeIcon,
  DownloadIcon,
  EllipsisIcon,
  EyeIcon,
  FolderTreeIcon,
  ListTreeIcon,
  PanelsLeftRightIcon,
  RefreshCwIcon,
  UploadIcon,
  WrapTextIcon,
} from "lucide-react";
import { useEffect, useRef, useState, type DragEvent } from "react";

import { useWidth } from "~/hooks/useWidth";

import { SessionState } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import { PaneTabs } from "~/components/panes/PaneTabs";
import type { PaneProps } from "~/components/panes/registry";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { FileBreadcrumb } from "~/components/panes/files/FileBreadcrumb";
import { FileMenuItems } from "~/components/panes/files/FileMenuItems";
import { FilePreview } from "~/components/panes/files/FilePreview";
import { FileTree } from "~/components/panes/files/FileTree";
import { baseName, dirName, filesView, rawUrl, useFilesView, useVersion } from "~/components/panes/files/files";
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
import { fileIcon, isMarkdown } from "~/lib/fileIcon";
import { setSetting, useSetting } from "~/lib/settings";
import { transferFiles } from "~/lib/uploads";
import { cn } from "~/lib/utils";
import { DEFAULT_FILES, panes, useFiles, usePanes, wsKey, type FilesState } from "~/state/panes";
import { useAppStore } from "~/state/store";

const TREE_MIN = 160;
const TREE_MAX = 640;
/** Below this (a phone) the preview and the tree do not both fit: the tree floats over the preview while asked for. */
const SIDE_BY_SIDE_MIN = 440;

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

export function FilesPane({ scope, nodeId, workspace }: PaneProps) {
  const key = wsKey(nodeId, workspace.name);
  const files = useFiles(key);
  const version = useVersion(key);
  const [source, setSource] = useState(false);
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
    return files.active ? dirName(files.active) : "";
  };

  const pickUpload = (dir: string) => {
    uploadDir.current = dir;
    uploadInput.current?.click();
  };

  const hasDraggedFiles = (e: DragEvent) => Array.from(e.dataTransfer.types).includes("Files");

  // The tree goes beside the preview, as Claude Desktop has it, unless the pane is too narrow (a phone): there the
  // preview shows alone, or the tree when no file is open; the tree button floats it over the preview, and opening
  // a file puts it away.
  const [body, setBody] = useState<HTMLDivElement | null>(null);
  const width = useWidth(body);
  const narrow = width > 0 && width < SIDE_BY_SIDE_MIN;
  const [floating, setFloating] = useState(false);
  const treeShown = narrow ? floating || !files.active : files.tree;
  const place = !narrow ? "beside" : files.active ? "over" : "alone";
  const showTree = (shown: boolean) => (narrow ? setFloating(shown) : set({ tree: shown }));

  const showInTree = (path: string) => {
    showTree(true);
    filesView.reveal(key, path, path !== files.active);
  };

  const open = (path: string) => {
    panes.openFile(scope, key, path);
    setFloating(false);
  };

  const resizeTree = (delta: number) => {
    const { treeWidth, treeSide } = usePanes.getState().files[key] ?? DEFAULT_FILES;
    const width = treeWidth + (treeSide === "right" ? -delta : delta);
    set({ treeWidth: Math.min(TREE_MAX, Math.max(TREE_MIN, width)) });
  };

  const tabs =
    files.tabs.length > 0 ? (
      <PaneTabs
        label="打开的文件"
        tabs={files.tabs.map((path) => ({ id: path, label: baseName(path), title: path, icon: fileIcon(path) }))}
        active={files.active}
        onSelect={(path) => set({ active: path, line: undefined })}
        onClose={(path) => panes.closeFile(key, path)}
      />
    ) : undefined;

  const toolbar = (
    <div className="flex h-11 shrink-0 items-center gap-1 border-divider border-b ps-2 pe-2">
      <FileBreadcrumb path={files.active} workspaceTitle={workspace.title} onPick={showInTree} />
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
        {files.active && (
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
          e.preventDefault();
          dragDepth.current = 0;
          setDragging(false);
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
              <FilePreview
                nodeId={nodeId}
                workspace={workspace}
                path={files.active}
                line={files.line}
                lineNonce={files.lineNonce}
                version={version}
                source={source}
              />
            ) : (
              <PaneEmpty icon={FolderTreeIcon} action={files.tree ? undefined : { label: "显示文件树", run: () => showTree(true) }}>
                {files.tree ? "在文件树里选择一个文件。" : "没有打开的文件。"}
              </PaneEmpty>
            )}
          </div>
        )}
        {treeShown && place === "beside" && <ResizeHandle orientation="vertical" label="调整文件树宽度" onDrag={resizeTree} />}
        {treeShown && (
          <div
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
            <FileMenuItems nodeId={props.nodeId} workspace={props.workspace} path={files.active} line={files.line} />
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
