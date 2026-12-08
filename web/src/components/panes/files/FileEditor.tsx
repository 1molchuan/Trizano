// The open file of a workspace, as both the files pane and the IDE window
// show it: in the editor with its review, or read-only in the preview; and
// what goes with it (closing and saving tabs, the agent's latest change).

import { Code, ConnectError } from "@connectrpc/connect";
import { CodeIcon, EyeIcon, PencilIcon } from "lucide-react";
import { useEffect, useMemo, useRef } from "react";

import type { Item } from "@trizano/proto/node/v1/item";
import { SessionState } from "@trizano/proto/node/v1/session";
import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { EditorTab, editorModels, type RejectedHunk } from "~/components/editor";
import { FilePreview } from "~/components/panes/files/FilePreview";
import {
  absolutePath,
  baseName,
  dirName,
  fileTarget,
  filesView,
  isRelativeRef,
  joinPath,
  nextReviewFile,
  relativeTo,
  useVersion,
} from "~/components/panes/files/files";
import { confirm } from "~/components/ui/confirm";
import { Hint } from "~/components/ui/hint";
import { useIsMobile } from "~/hooks/useMediaQuery";
import { isDocx, isMarkdown, isPdf } from "~/lib/fileIcon";
import { isIdeSettingsPath } from "~/lib/ideSettings";
import { isExternalPath } from "~/lib/paths";
import { changesOf } from "~/lib/workLog";
import { annotationsStore } from "~/state/annotations";
import { panes, useFileEditMode, useMarkdownMode, wsKey, type FilesState } from "~/state/panes";
import type { ReviewEntry } from "~/state/review";
import { useAppStore } from "~/state/store";
import { toast } from "~/state/toast";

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
export function useRefreshes(nodeId: string, workspace: string, key: string) {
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
export function latestFileChange(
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

/** The file the running agent is changing now, for its tab's pulse. */
export function useEditingPath(items: readonly Item[] | undefined, workspace: Workspace, worktreePath: string, running: boolean): string | null {
  return useMemo(
    () => (running ? (latestFileChange(items, workspace, worktreePath, true)?.path ?? null) : null),
    [running, items, workspace, worktreePath],
  );
}

/** Closes a tab, asking first when it has unsaved edits. */
export async function closeFileTab(key: string, path: string) {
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
}

/** Saves the file; a conflict with the disk the editor shows itself. */
export function saveFile(key: string, path: string) {
  void editorModels.save(key, path).catch((err) => {
    if (isIdeSettingsPath(path)) return;
    const e = ConnectError.from(err);
    if (e.code !== Code.FailedPrecondition) toast("保存失败", e.rawMessage, { tone: "error" });
  });
}

export interface FileEditDecision {
  path: string | null;
  mobile: boolean;
  /** Session files pane opens files in read-only preview first; IDE mode edits directly. */
  previewFirst: boolean;
  editing: boolean;
  reviewing: boolean;
  dirty: boolean;
}

/** Whether path opens in the Monaco editor rather than the lightweight preview. */
export function shouldEditFile({ path, mobile, previewFirst, editing, reviewing, dirty }: FileEditDecision): boolean {
  if (mobile || path === null || isExternalPath(path) || isPdf(path) || isDocx(path)) return false;
  if (!previewFirst) return true;
  return editing || reviewing || dirty;
}

/** Whether the open file shows in the editor rather than the preview: on a computer, for a file of the workspace. */
export function useEditsFile(path: string | null): boolean {
  return !useIsMobile() && path !== null && !isExternalPath(path);
}

/** Whether the active file renders in the Monaco editor. */
export function useFileInEditor(wsKey: string, path: string | null, reviewing: boolean, previewFirst = false): boolean {
  const mobile = useIsMobile();
  const editing = useFileEditMode(wsKey, path);
  const dirty = editorModels.useDirty(wsKey, path ?? "");
  return shouldEditFile({ path, mobile, previewFirst, editing, reviewing, dirty });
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
    const inputs = el.querySelectorAll<HTMLElement>("[data-composer-input]");
    for (const input of inputs) {
      if (!input.closest("[data-pane]")) {
        input.focus();
        return;
      }
    }
  }
}

/**
 * The workspace's open file: in the editor, whose quotes and "拒绝并说明原因"
 * go to the composer of scope (with none, there are neither), or read-only in
 * the preview.
 */
export function OpenFile(props: {
  nodeId: string;
  workspace: Workspace;
  files: FilesState & { active: string };
  scope: string | undefined;
  review: ReviewEntry | undefined;
  previewFirst?: boolean;
  onOpen: (path: string, line?: number) => void;
  onUserEdit?: () => void;
  onCursor?: (line: number, column: number) => void;
}) {
  const { nodeId, workspace, files, scope, review, onOpen } = props;
  const key = wsKey(nodeId, workspace.name);
  const path = files.active;
  const version = useVersion(key);
  const box = useRef<HTMLDivElement>(null);
  const reviewList = review?.review?.files ?? [];
  const external = isExternalPath(path);
  const virtualSettings = isIdeSettingsPath(path);
  const reviewing = !virtualSettings && reviewList.some((f) => f.path === path);
  const nextReview = external || virtualSettings ? undefined : nextReviewFile(reviewList.map((f) => f.path), path);
  const md = isMarkdown(path);
  const mode = useMarkdownMode(key, path);
  const showSource = mode === "source" || (mode === undefined && reviewing);
  const dirty = editorModels.useDirty(key, path);
  const mobile = useIsMobile();
  const editing = useFileEditMode(key, path);

  useEffect(() => {
    if (md && reviewing && mode === undefined) panes.setMarkdownMode(key, path, "source");
  }, [key, path, md, reviewing, mode]);

  /** A link of the Markdown file from leads from where that file is: a workspace path opens in the tree, any other read-only. */
  const openLink = (from: string, ref: string, line?: number) => {
    // Joined from where the file really is, so a ".." past the workspace's top leads out of it instead of stopping there.
    const base = isExternalPath(from) ? from : absolutePath(workspace, from);
    const to = isRelativeRef(ref) ? joinPath(dirName(base), ref) : ref;
    const target = fileTarget(workspace, "", to);
    if (target.path !== "") onOpen(target.path, line);
  };

  const preview = (
    <FilePreview
      nodeId={nodeId}
      workspace={workspace}
      path={path}
      line={files.line}
      lineNonce={files.lineNonce}
      version={version}
      source={showSource}
      text={dirty ? editorModels.dirtyText(key, path) : undefined}
      onOpenLink={openLink}
    />
  );
  const edits = shouldEditFile({ path, mobile, previewFirst: props.previewFirst ?? false, editing, reviewing, dirty });
  if (!edits || (md && !showSource)) return preview;
  return (
    <div ref={box} className="contents">
      <EditorTab
        nodeId={nodeId}
        workspace={workspace.name}
        wsKey={key}
        path={path}
        line={files.line}
        lineNonce={files.lineNonce}
        revealHunkNonce={files.hunkNonce}
        reviewing={reviewing}
        reviewRev={Number(review?.rev ?? 0n)}
        fallback={virtualSettings ? null : preview}
        onQuote={(q) =>
          scope !== undefined &&
          annotationsStore.add(scope, `file:${q.path}:${q.startLine}-${q.endLine}`, q.text, "", {
            path: q.path,
            startLine: q.startLine,
            endLine: q.endLine,
          })
        }
        hasNextReviewFile={nextReview !== undefined}
        onNextReviewFile={nextReview ? () => onOpen(nextReview) : undefined}
        onRejectWithReason={
          scope === undefined
            ? undefined
            : (h) => {
                annotationsStore.add(scope, `reject:${h.path}:${h.startLine}-${h.endLine}`, formatRejectedHunkQuote(h), "已拒绝此处改动", {
                  path: h.path,
                  startLine: h.startLine,
                  endLine: h.endLine,
                });
                requestAnimationFrame(() => focusSessionComposer(box.current));
              }
        }
        onUserEdit={props.onUserEdit}
        onCursor={props.onCursor}
      />
    </div>
  );
}

const tabActionClass =
  "inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-md px-1.5 text-muted-foreground text-xs outline-none transition-colors hover:bg-accent/70 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring";

/** Toggles a Markdown tab between rendered preview and source. */
export function MarkdownModeButton({ wsKey, path }: { wsKey: string; path: string }) {
  const source = useMarkdownMode(wsKey, path) === "source";
  if (!isMarkdown(path)) return null;
  return (
    <Hint label={source ? "切换到渲染预览" : "切换到源码"} side="bottom">
      <button
        type="button"
        onClick={() => panes.setMarkdownMode(wsKey, path, source ? "render" : "source")}
        className={tabActionClass}
      >
        {source ? <EyeIcon className="size-3.5" /> : <CodeIcon className="size-3.5" />}
        <span>{source ? "预览" : "源码"}</span>
      </button>
    </Hint>
  );
}

/** Switches a previewed workspace file into the Monaco editor. */
export function EditFileButton({ wsKey, path }: { wsKey: string; path: string }) {
  return (
    <Hint label="在编辑器中编辑" side="bottom">
      <button type="button" onClick={() => panes.setFileEditMode(wsKey, path, true)} className={tabActionClass}>
        <PencilIcon className="size-3.5" />
        <span>编辑</span>
      </button>
    </Hint>
  );
}

/** In place of the breadcrumb for a file outside the workspace: what it is, and its whole path. */
export function ExternalPath({ path, worktree }: { path: string; worktree: string }) {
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
