// The Git pane's changes view: a work tree's uncommitted, staged or unstaged
// changes, a commit's, or files awaiting review, with a collapsible DiffFileTree, Git write
// operations (stage/unstage/discard/commit/push), hunk-level staging, and code
// line annotations wired straight into AnnotationDock.

import { create, equals } from "@bufbuild/protobuf";
import { ConnectError } from "@connectrpc/connect";
import {
  ArrowUpIcon,
  CheckIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  DiffIcon,
  EllipsisIcon,
  GitBranchIcon,
  InfoIcon,
  ListTreeIcon,
  MinusIcon,
  PlusIcon,
  RefreshCwIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import {
  GetGitDiffSummaryResponseSchema,
  GitChange,
  GitDiffScope,
  type Branch,
  type Commit,
  type GetGitDiffSummaryResponse,
  type GitFile,
  type GitStatus,
} from "@molchuan/proto/node/v1/git";
import { FileChangeKind } from "@molchuan/proto/node/v1/item";
import { GetReviewFileResponseSchema, ReviewAvailability } from "@molchuan/proto/node/v1/review";

import { DiffFileTree, type TreeFile, type TreeSection } from "~/components/panes/diff/DiffFileTree";
import { DiffFileView } from "~/components/panes/diff/DiffFileView";
import { GitTabs } from "~/components/panes/diff/GitTabs";
import { adjacentFile, isLargeDiff, jumpTarget, orderedFileIds } from "~/components/panes/diff/diffTree";
import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { DiffStat } from "~/components/session/timeline/DiffView";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import {
  Menu,
  MenuCheckboxItem,
  MenuItem,
  MenuPopup,
  MenuRadioGroup,
  MenuRadioItem,
  MenuSeparator,
  MenuTrigger,
} from "~/components/ui/menu";
import { Select, SelectGroup, SelectGroupLabel, SelectItem, SelectPopup, SelectTrigger, SelectValue } from "~/components/ui/select";
import { Spinner } from "~/components/ui/spinner";
import { useWidth } from "~/hooks/useWidth";
import { diffAnnotationId, hunkPatch, parsePatch, patchSections, reviewDiffFile, type DiffFile, type DiffHunk } from "~/lib/diff";
import {
  commitChanges,
  discardFiles,
  gitKey,
  gitPath,
  pushBranch,
  relativeTo,
  stageFiles,
  unstageFiles,
  useGitFetched,
  useGitStatus,
  useWorktrees,
} from "~/lib/git";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { setSetting, useSetting } from "~/lib/settings";
import { isComposing } from "~/lib/utils";
import { isExternalPath, slashPath } from "~/lib/paths";
import { nodeApi } from "~/rpc/client";
import { annotationsStore } from "~/state/annotations";
import { panes, useDiffBase, useDiffJump, useDiffScope, wsKey, type DiffScope } from "~/state/panes";
import { useReview } from "~/state/review";
import { useNode } from "~/state/store";
import { attempt, toast } from "~/state/toast";

/** Below this width side by side would leave too little of each line. */
const SPLIT_MIN_PX = 768;
/** Above this width the collapsible diff file tree shows beside the hunks by default. */
const TREE_DEFAULT_MIN_PX = 660;

const SCOPES: { value: DiffScope; label: string; empty: string }[] = [
  { value: "all", label: "未提交的全部改动", empty: "没有未提交的改动" },
  { value: "staged", label: "已暂存", empty: "没有已暂存的改动" },
  { value: "unstaged", label: "未暂存", empty: "没有未暂存的改动" },
  { value: "branch", label: "分支", empty: "当前分支相对基线没有改动" },
  { value: "session", label: "待审阅", empty: "没有待审阅的改动" },
];

type Result = { files: DiffFile[]; patch: string; truncated: boolean } | { error: string };

interface DiffSummary {
  files: (TreeFile & { path: string })[];
  adds: number;
  dels: number;
}
type SummaryResult = { summary: DiffSummary } | { error: string };

/** worktree is a Worktree.path, or "" for the workspace's own work tree, the only one with files awaiting review. */
export function DiffPane({ scope, nodeId, workspace, worktree }: Pick<PaneProps, "scope" | "nodeId" | "workspace"> & { worktree: string }) {
  const key = wsKey(nodeId, workspace.name);
  const gKey = gitKey(nodeId, workspace.name, worktree);
  const node = useNode(nodeId)!.node;
  const git = useGitStatus(nodeId, workspace.name, worktree, { poll: true });
  const worktrees = useWorktrees(nodeId, workspace.name);
  const outsideGit = git.status?.repository === false || (!!git.error && !git.status);
  const reviewable = worktree === "";
  const chosen = useDiffScope(key);
  const diffScope = outsideGit ? "session" : chosen === "session" && !reviewable ? "all" : chosen;
  const savedBase = useDiffBase(gKey);
  const baseRef = savedBase || worktrees.list?.defaultBaseRef || "";
  const waitingBase = diffScope === "branch" && !baseRef && !worktrees.list && !worktrees.error;
  const missingBase = diffScope === "branch" && !baseRef && !waitingBase;
  const [tick, setTick] = useState(0);
  const fetched = useGitFetched(nodeId, workspace.name, worktree);

  const stagedFiles = useMemo(() => (git.status?.files ?? []).filter((f) => f.staged !== GitChange.UNSPECIFIED), [git.status]);
  const unstagedFiles = useMemo(() => (git.status?.files ?? []).filter((f) => f.unstaged !== GitChange.UNSPECIFIED), [git.status]);
  const writableGit =
    !outsideGit && !!git.status?.repository && (diffScope === "all" || diffScope === "staged" || diffScope === "unstaged");

  const remoteSummary = useDiffSummary(nodeId, workspace.name, worktree, diffScope, baseRef, git.status?.repository, fetched + tick);
  const worktreeSummary = useMemo<DiffSummary | undefined>(() => {
    if (!git.status?.repository || (diffScope !== "all" && diffScope !== "staged" && diffScope !== "unstaged")) return undefined;
    const list = diffScope === "all" ? git.status.files : diffScope === "staged" ? stagedFiles : unstagedFiles;
    return {
      files: list.map((f) => ({ path: f.path, change: statusFileChange(f, diffScope), adds: f.insertions, dels: f.deletions })),
      adds: diffScope === "all" ? git.status.insertions : list.reduce((n, f) => n + f.insertions, 0),
      dels: diffScope === "all" ? git.status.deletions : list.reduce((n, f) => n + f.deletions, 0),
    };
  }, [git.status, diffScope, stagedFiles, unstagedFiles]);

  const summaryError = remoteSummary && "error" in remoteSummary ? remoteSummary.error : undefined;
  const gitSummary =
    diffScope === "branch" || diffScope.startsWith("commit:")
      ? remoteSummary && "summary" in remoteSummary
        ? remoteSummary.summary
        : undefined
      : worktreeSummary;
  const singleFile = !!gitSummary && isLargeDiff(gitSummary.files.length, gitSummary.adds + gitSummary.dels);

  const locate = useCallback(
    (path: string) => {
      if (diffScope === "session") {
        const absolute = isExternalPath(slashPath(path)) ? slashPath(path) : `${workspace.path}/${path}`;
        const relative = relativeTo(workspace.path, absolute);
        return { absolute, relative, shown: relative };
      }
      const at = gitPath(git.status!, path);
      return { ...at, shown: at.relative === at.absolute ? path : at.relative };
    },
    [diffScope, git.status, workspace.path],
  );

  const summaryFileMap = useMemo(() => new Map((gitSummary?.files ?? []).map((f) => [f.path, f])), [gitSummary]);
  const orderedFiles = useMemo(() => {
    if (!singleFile) return [];
    const entriesOf = (paths: string[]) => paths.filter((p) => summaryFileMap.has(p)).map((id) => ({ id, path: locate(id).shown }));
    const sections =
      writableGit && diffScope === "all"
        ? [{ entries: entriesOf(stagedFiles.map((f) => f.path)) }, { entries: entriesOf(unstagedFiles.map((f) => f.path)) }]
        : [{ entries: entriesOf(gitSummary!.files.map((f) => f.path)) }];
    return orderedFileIds(sections);
  }, [singleFile, summaryFileMap, writableGit, diffScope, stagedFiles, unstagedFiles, gitSummary, locate]);

  const [selectedFile, setSelectedFile] = useState<string>();
  const activeFile = singleFile ? (selectedFile && orderedFiles.includes(selectedFile) ? selectedFile : orderedFiles[0]) : undefined;
  const activeIndex = activeFile ? orderedFiles.indexOf(activeFile) : -1;
  const prevFile = activeFile ? adjacentFile(orderedFiles, activeFile, -1) : undefined;
  const nextFile = activeFile ? adjacentFile(orderedFiles, activeFile, 1) : undefined;

  const diffReady = diffScope === "session" || (!!gitSummary && gitSummary.files.length > 0 && (!singleFile || !!activeFile));
  const fetchedDiff = useDiff(
    nodeId,
    workspace.name,
    worktree,
    diffScope,
    baseRef,
    singleFile ? activeFile! : "",
    diffReady,
    fetched + tick,
  );
  const result: Result | undefined =
    diffScope !== "session" && gitSummary?.files.length === 0 ? { files: [], patch: "", truncated: false } : fetchedDiff;
  const files = result && "files" in result ? result.files : undefined;
  const patch = result && "patch" in result ? result.patch : "";

  const collapsedSetting = useSetting("diffCollapsed");
  const [fold, setFold] = useState(() => ({ all: collapsedSetting, flipped: new Set<string>() }));
  // The setting changed: every file folds as it says, whatever was flipped by hand.
  const [foldSetting, setFoldSetting] = useState(collapsedSetting);
  if (foldSetting !== collapsedSetting) {
    setFoldSetting(collapsedSetting);
    setFold({ all: collapsedSetting, flipped: new Set() });
  }
  const collapsed = (path: string) => fold.all !== fold.flipped.has(path);
  const toggle = (path: string) =>
    setFold(({ all, flipped }) => {
      const next = new Set(flipped);
      if (!next.delete(path)) next.add(path);
      return { all, flipped: next };
    });

  const [body, setBody] = useState<HTMLDivElement | null>(null);
  const [scroller, setScroller] = useState<HTMLDivElement | null>(null);
  // A jump asked for before the pane drew reads the scroller once it is there, not the state it was asked with.
  const scrollerRef = useRef<HTMLDivElement | null>(null);
  const attachScroller = useCallback((el: HTMLDivElement | null) => {
    scrollerRef.current = el;
    setScroller(el);
  }, []);
  const width = useWidth(body);
  const split = useSetting("diffLayout") === "split" && width >= SPLIT_MIN_PX;
  const [treePref, setTreePref] = useState<boolean | null>(null);
  const showTree = treePref ?? width >= TREE_DEFAULT_MIN_PX;
  const editor = useSetting("editor");
  const canOpenIn = useCanOpenIn();
  const [commitMsg, setCommitMsg] = useState("");
  const [treeFilter, setTreeFilter] = useState("");
  const ignoreWhitespace = useSetting("diffIgnoreWhitespace");
  // Git writes run one after another, each after the last ended: two at once
  // would meet at .git/index.lock. The count says how many wait or run.
  const [gitBusy, setGitBusy] = useState(0);
  const gitQueue = useRef<Promise<unknown>>(Promise.resolve());

  const statusByPath = useMemo(() => new Map((git.status?.files ?? []).map((f) => [f.path, f])), [git.status]);
  const untracked = useMemo(
    () => new Set((git.status?.files ?? []).filter((f) => f.unstaged === GitChange.UNTRACKED).map((f) => f.path)),
    [git.status],
  );
  const showUntracked = diffScope !== "session" && !diffScope.startsWith("commit:");

  // The status a write answers with counts as a fetch, which fetches the diff again.
  const runGitAction = (fn: () => Promise<unknown>) => {
    setGitBusy((n) => n + 1);
    const run = gitQueue.current.then(fn).finally(() => setGitBusy((n) => n - 1));
    gitQueue.current = run.catch(() => undefined);
    return run;
  };

  const handleStage = (paths?: string[], all = false) =>
    void runGitAction(() => stageFiles(nodeId, workspace.name, worktree, { paths, all }));

  // A rename is unstaged with the path it came from, or the index keeps that one deleted.
  const handleUnstage = (paths?: string[], all = false) =>
    void runGitAction(() =>
      unstageFiles(nodeId, workspace.name, worktree, {
        paths: paths?.flatMap((p) => {
          const from = statusByPath.get(p)?.fromPath;
          return from ? [from, p] : [p];
        }),
        all,
      }),
    );

  const handleDiscard = async (path: string, isUntracked: boolean) => {
    const ok = await confirm({
      title: `放弃「${path}」的未暂存改动？`,
      description: isUntracked ? "该未跟踪文件将被永久删除，无法恢复。" : "该文件未暂存的修改将被还原为索引内容，无法恢复。",
      action: "放弃改动",
      destructive: true,
    });
    if (!ok) return;
    await runGitAction(() => discardFiles(nodeId, workspace.name, worktree, { paths: [path] }));
  };

  const handleStageHunk = (file: DiffFile, hunk: DiffHunk) =>
    void runGitAction(() => stageFiles(nodeId, workspace.name, worktree, { patch: hunkPatch(file, hunk) }));

  const handleUnstageHunk = (file: DiffFile, hunk: DiffHunk) =>
    void runGitAction(() => unstageFiles(nodeId, workspace.name, worktree, { patch: hunkPatch(file, hunk) }));

  const handleCommit = async () => {
    const msg = commitMsg.trim();
    if (!msg) return;
    await runGitAction(async () => {
      if (stagedFiles.length === 0 && unstagedFiles.length > 0) {
        const st = await stageFiles(nodeId, workspace.name, worktree, { all: true });
        if (!st) return;
      }
      const res = await commitChanges(nodeId, workspace.name, worktree, msg);
      if (res) {
        setCommitMsg("");
        toast("已创建提交", res.sha ? `${res.sha} · ${msg}` : msg, { tone: "success", duration: 2500 });
      }
    });
  };

  const handlePush = async () => {
    await runGitAction(async () => {
      const setUpstream = !git.status?.upstream;
      const res = await pushBranch(nodeId, workspace.name, worktree, setUpstream);
      if (res) toast("推送成功", res.output || git.status?.branch || "已推送到远端", { tone: "success", duration: 2500 });
    });
  };

  /**
   * Scrolls to path's file, and with line to that line once the file draws:
   * it draws only near the visible part, a few frames after it came there.
   */
  const jumpToFile = (path: string, line?: number) => {
    if (collapsed(path)) toggle(path);
    let frames = 0;
    const step = () => {
      const section = scrollerRef.current?.querySelector<HTMLElement>(`[data-diff-file="${CSS.escape(path)}"]`);
      if (!section) return;
      const row =
        line === undefined ? null : (section.querySelector<HTMLElement>(`[data-new="${line}"]`) ?? section.querySelector<HTMLElement>(`[data-old="${line}"]`));
      if (row) {
        row.scrollIntoView({ block: "center" });
        row.animate([{ opacity: 0.35 }, { opacity: 1 }], { duration: 500, iterations: 2 });
        return;
      }
      // At once: on the way, smooth scrolling would draw every file it passes.
      if (frames === 0) section.scrollIntoView({ block: "start" });
      if (line !== undefined && ++frames < 30) requestAnimationFrame(step);
    };
    requestAnimationFrame(step);
  };

  const selectSingleFile = (path: string) => {
    setSelectedFile(path);
    scrollerRef.current?.scrollTo({ top: 0 });
  };

  // A diff annotation in the composer asked for one of its lines, or the composer's changes for a file, by a tool's path.
  const jump = useDiffJump((s) => s[key]);
  const pendingJump = useRef<{ path: string; line?: number } | null>(null);
  useEffect(() => {
    if (!jump) return;
    if (singleFile) {
      if (orderedFiles.length === 0) return;
      panes.consumeDiffJump(key);
      const target = jumpTarget(orderedFiles.map((id) => ({ id, path: locate(id).shown })), jump.path);
      if (target) {
        pendingJump.current = { path: target, line: jump.line };
        setSelectedFile(target);
      } else {
        toast("当前差异范围里没有这个文件", jump.path, { tone: "info", duration: 3000 });
      }
      return;
    }
    if (!files) return;
    panes.consumeDiffJump(key);
    const target = jumpTarget(files.map((f) => ({ id: f.path, path: locate(f.path).shown })), jump.path);
    if (target) jumpToFile(target, jump.line);
    else toast("当前差异范围里没有这个文件", jump.path, { tone: "info", duration: 3000 });
    // locate and jumpToFile read only what files was drawn with.
  }, [jump, singleFile, orderedFiles, files, key]);

  useEffect(() => {
    const pending = pendingJump.current;
    if (!pending || !files?.some((f) => f.path === pending.path)) return;
    pendingJump.current = null;
    jumpToFile(pending.path, pending.line);
  }, [files]);

  const totalFiles = diffScope === "session" ? (files?.length ?? 0) : (gitSummary?.files.length ?? 0);
  const totalAdds = diffScope === "session" ? (files?.reduce((n, f) => n + f.adds, 0) ?? 0) : (gitSummary?.adds ?? 0);
  const totalDels = diffScope === "session" ? (files?.reduce((n, f) => n + f.dels, 0) ?? 0) : (gitSummary?.dels ?? 0);

  const treeFiles = useMemo<Map<string, TreeFile>>(() => {
    if (diffScope === "session") return new Map(files?.map((f) => [f.path, f]));
    if (singleFile || diffScope === "branch" || diffScope.startsWith("commit:")) return summaryFileMap;
    return files ? new Map(files.map((f) => [f.path, f])) : summaryFileMap;
  }, [diffScope, singleFile, files, summaryFileMap]);
  // The file tree names only files in the current diff (or summary in single-file/summary-first scopes).
  const entries = (paths: string[]) =>
    paths.flatMap((id) => {
      if (!treeFiles.has(id)) return [];
      const path = locate(id).shown;
      return path.toLowerCase().includes(treeFilter.toLowerCase()) ? [{ id, path }] : [];
    });
  const stagedPaths = stagedFiles.map((f) => f.path).filter((p) => treeFiles.has(p));
  const unstagedPaths = unstagedFiles.map((f) => f.path).filter((p) => treeFiles.has(p));
  const allTreePaths = [...treeFiles.keys()];
  const stageAction = { kind: "stage" as const, run: (p: string) => handleStage([p]) };
  const unstageAction = { kind: "unstage" as const, run: (p: string) => handleUnstage([p]) };
  const treeSections: TreeSection[] =
    treeFiles.size === 0
      ? []
      : writableGit && diffScope === "all"
        ? [
            ...(stagedPaths.length > 0 ? [{ title: `已暂存 (${stagedPaths.length})`, entries: entries(stagedPaths), action: unstageAction }] : []),
            ...(unstagedPaths.length > 0 ? [{ title: `未暂存 (${unstagedPaths.length})`, entries: entries(unstagedPaths), action: stageAction }] : []),
          ]
        : writableGit
          ? [
              diffScope === "staged"
                ? { title: `已暂存 (${allTreePaths.length})`, entries: entries(allTreePaths), action: unstageAction }
                : { title: `未暂存 (${allTreePaths.length})`, entries: entries(allTreePaths), action: stageAction },
            ]
          : [{ title: `${diffScope === "session" ? "待审阅" : "已更改的文件"} (${allTreePaths.length})`, entries: entries(allTreePaths) }];
  // In all the changes a file staged and changed again since has hunks of both, which only their own scopes tell apart.
  const mixed = writableGit && diffScope === "all" && stagedPaths.some((p) => unstagedPaths.includes(p));

  const copyGitApply = patch
    ? () =>
        void attempt("无法复制 git apply 命令", async () => {
          await navigator.clipboard.writeText(gitApplyCommand(patch));
          toast("已复制 git apply 命令", undefined, { tone: "success", duration: 2000 });
        })
    : undefined;

  return (
    <PaneFrame
      scope={scope}
      kind="diff"
      title="Git"
      tabs={<GitTabs scope={scope} tab="changes" />}
      actions={
        <>
          <PaneButton
            icon={ListTreeIcon}
            label={showTree ? "隐藏文件列表" : "显示文件列表"}
            aria-pressed={showTree}
            className="aria-pressed:bg-accent aria-pressed:text-foreground"
            onClick={() => setTreePref(!showTree)}
          />
          <PaneButton
            icon={RefreshCwIcon}
            label="刷新"
            onClick={() => {
              git.refresh();
              if (diffScope === "branch") worktrees.refresh();
              setTick((t) => t + 1);
            }}
          />
          <DiffMenu onFoldAll={(all) => setFold({ all, flipped: new Set() })} onCopyGitApply={copyGitApply} />
        </>
      }
      toolbar={
        <div className="flex flex-col border-divider border-b">
          <div className="flex min-h-9 shrink-0 flex-wrap items-center gap-x-2 gap-y-1.5 px-3 py-1 text-[13px] text-subtle">
            <ScopeSelect
              nodeId={nodeId}
              workspace={workspace.name}
              worktree={worktree}
              status={git.status}
              outsideGit={outsideGit}
              reviewable={reviewable}
              value={diffScope}
              onChange={(s) => panes.setDiffScope(key, s)}
            />
            {totalFiles > 0 && <DiffStat adds={totalAdds} dels={totalDels} className="shrink-0 text-[13px]" />}
            {diffScope === "branch" && git.status?.repository ? (
              <BranchCompare
                nodeId={nodeId}
                workspace={workspace.name}
                worktree={worktree}
                status={git.status}
                baseRef={baseRef}
                tick={tick}
                onBaseChange={(ref) => panes.setDiffBase(gKey, ref)}
              />
            ) : (
              <Branch status={git.status} />
            )}
            {writableGit && (
              <div className="ms-auto flex shrink-0 items-center gap-1">
                {unstagedFiles.length > 0 && (
                  <Button variant="ghost" size="xs" disabled={gitBusy > 0} onClick={() => handleStage(undefined, true)}>
                    <PlusIcon className="size-3" />
                    全部暂存
                  </Button>
                )}
                {stagedFiles.length > 0 && (
                  <Button variant="ghost" size="xs" disabled={gitBusy > 0} onClick={() => handleUnstage(undefined, true)}>
                    <MinusIcon className="size-3" />
                    全部取消
                  </Button>
                )}
                <Button
                  variant="outline"
                  size="xs"
                  disabled={gitBusy > 0 || !git.status?.branch}
                  onClick={() => void handlePush()}
                >
                  <ArrowUpIcon className="size-3" />
                  {git.status?.upstream
                    ? git.status.ahead > 0
                      ? `推送 ↑${git.status.ahead}`
                      : "推送"
                    : "发布分支"}
                </Button>
              </div>
            )}
            {!writableGit && totalFiles > 0 && <span className="ms-auto shrink-0 tabular-nums">{totalFiles} 个文件</span>}
          </div>
          {writableGit && (stagedFiles.length > 0 || unstagedFiles.length > 0) && (
            <div className="flex items-center gap-1.5 border-divider border-t bg-card/45 px-2.5 py-1.5">
              <input
                value={commitMsg}
                onChange={(e) => setCommitMsg(e.target.value)}
                onKeyDown={(e) => {
                  if (isComposing(e.nativeEvent)) return;
                  if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && commitMsg.trim() && gitBusy === 0) {
                    e.preventDefault();
                    void handleCommit();
                  }
                }}
                placeholder={
                  stagedFiles.length > 0
                    ? `提交已暂存的 ${stagedFiles.length} 个文件（⌘/Ctrl+Enter）…`
                    : `输入提交信息（将自动暂存 ${unstagedFiles.length} 个改动）…`
                }
                className="h-7 min-w-0 flex-1 rounded-md border border-input bg-background px-2 text-xs outline-none focus:border-ring"
              />
              <Button
                size="xs"
                disabled={gitBusy > 0 || !commitMsg.trim()}
                onClick={() => void handleCommit()}
              >
                <CheckIcon className="size-3" />
                提交
              </Button>
            </div>
          )}
        </div>
      }
    >
      <div ref={setBody} className="absolute inset-0 flex min-h-0">
        <div className="flex min-w-0 flex-1 flex-col">
          {singleFile && activeFile && (
            <div className="flex shrink-0 items-center gap-2 border-divider border-b bg-card/50 px-3 py-1.5 text-muted-foreground text-xs">
              <InfoIcon className="size-3.5 shrink-0" />
              <span className="min-w-0 flex-1 truncate">此差异较大，每次仅显示一个文件</span>
              <span className="shrink-0 tabular-nums">
                {activeIndex + 1} / {orderedFiles.length}
              </span>
              <div className="flex shrink-0 items-center gap-0.5">
                <PaneButton
                  icon={ChevronLeftIcon}
                  label="上一个文件"
                  disabled={!prevFile}
                  onClick={() => prevFile && selectSingleFile(prevFile)}
                />
                <PaneButton
                  icon={ChevronRightIcon}
                  label="下一个文件"
                  disabled={!nextFile}
                  onClick={() => nextFile && selectSingleFile(nextFile)}
                />
              </div>
            </div>
          )}
          <div ref={attachScroller} className="pane-scroll relative min-w-0 flex-1 overflow-y-auto">
            {diffScope !== "session" && git.error && !git.status ? (
              <PaneEmpty icon={DiffIcon}>{git.error}</PaneEmpty>
            ) : missingBase ? (
              <PaneEmpty icon={GitBranchIcon}>请先选择对比的基线分支</PaneEmpty>
            ) : summaryError ? (
              <PaneEmpty icon={DiffIcon}>{summaryError}</PaneEmpty>
            ) : waitingBase || !result ? (
              <div className="flex h-full items-center justify-center">
                <Spinner />
              </div>
            ) : "error" in result ? (
              <PaneEmpty icon={DiffIcon}>{result.error}</PaneEmpty>
            ) : result.files.length === 0 ? (
              <PaneEmpty icon={DiffIcon}>{singleFile ? "此文件没有可显示的差异" : emptyText(diffScope)}</PaneEmpty>
            ) : (
              <>
                {result.files.map((file) => {
                  const at = locate(file.path);
                  const st = statusByPath.get(file.path);
                  const isUntracked = showUntracked && untracked.has(file.path);
                  const canStageFile = writableGit && (st ? st.unstaged !== GitChange.UNSPECIFIED : diffScope !== "staged");
                  const canUnstageFile = writableGit && (st ? st.staged !== GitChange.UNSPECIFIED : diffScope === "staged");
                  const canDiscardFile = writableGit && !!st && st.unstaged !== GitChange.UNSPECIFIED;
                  // Hunks of a diff that ignores whitespace do not apply to the files as they are. Of all the changes,
                  // a file with none staged shows its unstaged hunks, and one with none left unstaged its staged ones.
                  const hunks = writableGit && !isUntracked && !ignoreWhitespace;
                  const canStageHunk = hunks && (diffScope === "unstaged" || (diffScope === "all" && st?.staged === GitChange.UNSPECIFIED));
                  const canUnstageHunk = hunks && (diffScope === "staged" || (diffScope === "all" && st?.unstaged === GitChange.UNSPECIFIED));
                  return (
                    <DiffFileView
                      key={file.path}
                      file={file}
                      shown={at.shown}
                      untracked={isUntracked}
                      collapsed={singleFile ? fold.flipped.has(file.path) : collapsed(file.path)}
                      split={split}
                      scroller={scroller}
                      editorTitle={editorOf(editor).title}
                      busy={gitBusy > 0}
                      onToggle={() => toggle(file.path)}
                      onStageFile={canStageFile ? () => handleStage([file.path]) : undefined}
                      onUnstageFile={canUnstageFile ? () => handleUnstage([file.path]) : undefined}
                      onDiscardFile={canDiscardFile ? () => void handleDiscard(file.path, isUntracked) : undefined}
                      onStageHunk={canStageHunk ? (h) => handleStageHunk(file, h) : undefined}
                      onUnstageHunk={canUnstageHunk ? (h) => handleUnstageHunk(file, h) : undefined}
                      onAnnotateLine={(lineNo, lineText, note) => {
                        const snippet = lineText.trim() ? `${at.shown}:${lineNo}\n${lineText.trim()}` : `${at.shown}:${lineNo}`;
                        annotationsStore.add(scope, diffAnnotationId(at.shown, lineNo), snippet, note);
                        toast("已加入批注栏", `${at.shown}:${lineNo}`, { tone: "success", duration: 2000 });
                      }}
                      onOpenFile={
                        file.change === "deleted" && diffScope !== "session"
                          ? undefined
                          : () => panes.openFile(scope, key, at.relative, firstLine(file))
                      }
                      onOpenEditor={
                        file.change === "deleted" || !canOpenIn ? undefined : () => openIn(editor, node, at.absolute, { line: firstLine(file) })
                      }
                    />
                  );
                })}
                {result.truncated && <p className="px-3 py-3 text-muted-foreground text-xs">差异超过 4 MiB，只显示了前面的文件</p>}
              </>
            )}
          </div>
        </div>
        {showTree && treeFiles.size > 0 && (
          <DiffFileTree
            sections={treeSections}
            files={treeFiles}
            untracked={showUntracked ? untracked : new Set()}
            filter={treeFilter}
            onFilter={setTreeFilter}
            scroller={scroller}
            active={activeFile}
            busy={gitBusy > 0}
            note={mixed && "同时有已暂存和未暂存改动的文件，切到“未暂存”或“已暂存”可逐块暂存或取消暂存"}
            onSelect={singleFile ? selectSingleFile : jumpToFile}
          />
        )}
      </div>
    </PaneFrame>
  );
}

function toGitDiffScope(scope: DiffScope): GitDiffScope {
  if (scope === "staged") return GitDiffScope.STAGED;
  if (scope === "unstaged") return GitDiffScope.UNSTAGED;
  if (scope === "branch") return GitDiffScope.BRANCH;
  return GitDiffScope.UNSPECIFIED;
}

function gitChangeKind(change: GitChange): TreeFile["change"] {
  switch (change) {
    case GitChange.ADDED:
      return "added";
    case GitChange.DELETED:
      return "deleted";
    case GitChange.RENAMED:
    case GitChange.COPIED:
      return "renamed";
    case GitChange.UNTRACKED:
      return "untracked";
    default:
      return "modified";
  }
}

function statusFileChange(f: GitFile, scope: "all" | "staged" | "unstaged"): TreeFile["change"] {
  if (scope === "staged") return gitChangeKind(f.staged);
  if (scope === "unstaged") return gitChangeKind(f.unstaged);
  return gitChangeKind(f.staged !== GitChange.UNSPECIFIED ? f.staged : f.unstaged);
}

function reviewFilesPatch(files: DiffFile[]): string {
  return files
    .filter((f) => !f.binary && !f.truncated && f.hunks.length > 0)
    .map((f) => {
      const from = f.change === "added" ? "/dev/null" : `a/${f.path}`;
      const to = f.change === "deleted" ? "/dev/null" : `b/${f.path}`;
      return `diff --git a/${f.path} b/${f.path}\n--- ${from}\n+++ ${to}\n${f.hunks.map((h) => h.raw).join("")}`;
    })
    .join("");
}

function gitApplyCommand(patch: string): string {
  let marker = "EOF";
  while (patch.split("\n").includes(marker)) marker += "_EOF";
  const body = patch.endsWith("\n") ? patch : `${patch}\n`;
  return `git apply <<'${marker}'\n${body}${marker}`;
}

function emptyText(scope: DiffScope): string {
  return SCOPES.find((s) => s.value === scope)?.empty ?? "这个提交没有改动文件";
}

function firstLine(file: DiffFile): number | undefined {
  return file.hunks[0]?.lines.find((l) => l.kind !== "ctx")?.new ?? file.hunks[0]?.lines[0]?.new;
}

/** Lightweight file list and totals for branch and commit scopes, fetched before patches. */
function useDiffSummary(
  nodeId: string,
  workspace: string,
  worktree: string,
  scope: DiffScope,
  baseRef: string,
  repository: boolean | undefined,
  tick: number,
): SummaryResult | undefined {
  const ignoreWhitespace = useSetting("diffIgnoreWhitespace");
  const ready = !!repository && (scope.startsWith("commit:") || (scope === "branch" && baseRef !== ""));
  const request = `${nodeId}|${workspace}|${worktree}|${scope}|${baseRef}|${ignoreWhitespace}`;
  const [fetched, setFetched] = useState<{ request: string; result: SummaryResult }>();
  const last = useRef<{ request: string; raw: GetGitDiffSummaryResponse }>(undefined);

  useEffect(() => {
    if (!ready) return;
    let live = true;
    const commit = scope.startsWith("commit:") ? scope.slice("commit:".length) : "";
    nodeApi(nodeId)
      .git.getGitDiffSummary({
        workspace,
        worktree,
        scope: toGitDiffScope(scope),
        commit,
        baseRef: scope === "branch" ? baseRef : "",
        ignoreWhitespace,
      })
      .then(
        (res) => {
          if (!live) return;
          const prev = last.current;
          if (prev?.request === request && equals(GetGitDiffSummaryResponseSchema, prev.raw, res)) return;
          last.current = { request, raw: res };
          setFetched({
            request,
            result: {
              summary: {
                files: res.files.map((f) => ({
                  path: f.path,
                  change: gitChangeKind(f.change),
                  adds: f.insertions,
                  dels: f.deletions,
                })),
                adds: res.insertions,
                dels: res.deletions,
              },
            },
          });
        },
        (err) => {
          if (!live) return;
          last.current = undefined;
          setFetched({ request, result: { error: ConnectError.from(err).rawMessage } });
        },
      );
    return () => {
      live = false;
    };
  }, [ready, request, nodeId, workspace, worktree, scope, baseRef, ignoreWhitespace, tick]);

  return ready && fetched?.request === request ? fetched.result : undefined;
}

/** The diff of scope (or one path in single-file mode), fetched again on every change of tick; an unchanged patch keeps what was drawn. */
function useDiff(
  nodeId: string,
  workspace: string,
  worktree: string,
  scope: DiffScope,
  baseRef: string,
  path: string,
  ready: boolean,
  tick: number,
): Result | undefined {
  const review = useReview(nodeId, workspace)?.review;
  const ignoreWhitespace = useSetting("diffIgnoreWhitespace");
  const reviewKey = `${nodeId}|${workspace}`;
  const reviewRev = review?.rev;
  const [reviewFetched, setReviewFetched] = useState<{ key: string; result: Result }>();

  useEffect(() => {
    if (scope !== "session" || !review || review.availability === ReviewAvailability.TOO_LARGE || review.files.length === 0) return;
    let live = true;
    Promise.all(
      review.files.map(async (f) => {
        if (f.binary) {
          return reviewDiffFile(
            f,
            create(GetReviewFileResponseSchema, {
              binary: true,
              baseExists: f.kind !== FileChangeKind.ADD,
              exists: f.kind !== FileChangeKind.DELETE,
            }),
          );
        }
        return reviewDiffFile(f, await nodeApi(nodeId).review.getReviewFile({ workspace, path: f.path }));
      }),
    ).then(
      (files) => live && setReviewFetched({ key: reviewKey, result: { files, patch: reviewFilesPatch(files), truncated: false } }),
      (err) => live && setReviewFetched({ key: reviewKey, result: { error: ConnectError.from(err).rawMessage } }),
    );
    return () => {
      live = false;
    };
  }, [scope, reviewKey, reviewRev, review, nodeId, workspace, tick]);

  const request = `${nodeId}|${workspace}|${worktree}|${scope}|${baseRef}|${path}|${ignoreWhitespace}`;
  const [fetched, setFetched] = useState<{ request: string; result: Result }>();
  // The files of the last patch by their section: a refetch parses only the
  // files that changed and keeps the others as they were, so their views keep
  // what they drew.
  const parsed = useRef(new Map<string, DiffFile>());
  const last = useRef<{ request: string; patch: string; truncated: boolean }>(undefined);

  useEffect(() => {
    if (scope === "session" || !ready) return;
    let live = true;
    const commit = scope.startsWith("commit:") ? scope.slice("commit:".length) : "";
    nodeApi(nodeId)
      .git.getGitDiff({
        workspace,
        worktree,
        path,
        scope: toGitDiffScope(scope),
        commit,
        baseRef: scope === "branch" ? baseRef : "",
        ignoreWhitespace,
      })
      .then(
        (res) => {
          if (!live) return;
          const prev = last.current;
          if (prev?.request === request && prev.patch === res.unifiedDiff && prev.truncated === res.truncated) return;
          last.current = { request, patch: res.unifiedDiff, truncated: res.truncated };
          const next = new Map<string, DiffFile>();
          const files = patchSections(res.unifiedDiff).map((section) => {
            const file = parsed.current.get(section) ?? parsePatch(section)[0]!;
            next.set(section, file);
            return file;
          });
          parsed.current = next;
          setFetched({ request, result: { files, patch: res.unifiedDiff, truncated: res.truncated } });
        },
        (err) => {
          if (!live) return;
          last.current = undefined;
          setFetched({ request, result: { error: ConnectError.from(err).rawMessage } });
        },
      );
    return () => {
      live = false;
    };
  }, [request, scope, ready, nodeId, workspace, worktree, path, baseRef, ignoreWhitespace, tick]);

  if (scope === "session") {
    if (!review) return undefined;
    if (review.availability === ReviewAvailability.TOO_LARGE) return { error: "此目录无法审阅" };
    if (review.files.length === 0) return { files: [], patch: "", truncated: false };
    return reviewFetched?.key === reviewKey ? reviewFetched.result : undefined;
  }
  return ready && fetched?.request === request ? fetched.result : undefined;
}

/** "current branch → base ▾" selector for branch diff scope. */
function BranchCompare(p: {
  nodeId: string;
  workspace: string;
  worktree: string;
  status: GitStatus;
  baseRef: string;
  tick: number;
  onBaseChange: (ref: string) => void;
}) {
  const [branches, setBranches] = useState<Branch[]>([]);
  const head = p.status.head;
  useEffect(() => {
    let live = true;
    void attempt("无法列出分支", () => nodeApi(p.nodeId).git.listBranches({ workspace: p.workspace, worktree: p.worktree })).then(
      (res) => live && res && setBranches(res.branches),
    );
    return () => {
      live = false;
    };
  }, [p.nodeId, p.workspace, p.worktree, head, p.tick]);

  const local = branches.filter((b) => !b.remote);
  const remote = branches.filter((b) => b.remote);
  const extra = p.baseRef && !branches.some((b) => b.name === p.baseRef);
  const items = [
    ...branches.map((b) => ({ value: b.name, label: b.name })),
    ...(extra ? [{ value: p.baseRef, label: p.baseRef }] : []),
  ];

  return (
    <span className="inline-flex h-7 min-w-0 items-center gap-1 rounded-md border border-border bg-card/60 px-2 text-xs sm:h-6">
      <GitBranchIcon className="size-3 shrink-0 text-muted-foreground" />
      <span className="max-w-44 truncate text-foreground">{p.status.branch || p.status.head || "HEAD"}</span>
      <span className="shrink-0 text-muted-foreground">→</span>
      <Select<string> value={p.baseRef || null} onValueChange={(v) => v && p.onBaseChange(v)} items={items}>
        <SelectTrigger size="xs" variant="ghost" aria-label="对比基线" className="h-5 min-w-0 max-w-40 px-1 text-foreground">
          <SelectValue placeholder="选择基线" />
        </SelectTrigger>
        <SelectPopup align="start" className="max-w-72">
          {local.length > 0 && (
            <SelectGroup>
              <SelectGroupLabel>本地分支</SelectGroupLabel>
              {local.map((b) => (
                <SelectItem key={b.name} value={b.name}>
                  <span className="truncate">{b.name}</span>
                </SelectItem>
              ))}
            </SelectGroup>
          )}
          {remote.length > 0 && (
            <SelectGroup>
              <SelectGroupLabel>远端分支</SelectGroupLabel>
              {remote.map((b) => (
                <SelectItem key={b.name} value={b.name}>
                  <span className="truncate">{b.name}</span>
                </SelectItem>
              ))}
            </SelectGroup>
          )}
          {branches.length === 0 && <p className="px-2 py-1.5 text-muted-foreground text-xs">没有可选分支</p>}
        </SelectPopup>
      </Select>
    </span>
  );
}

function ScopeSelect(p: {
  nodeId: string;
  workspace: string;
  worktree: string;
  status: GitStatus | undefined;
  outsideGit: boolean;
  reviewable: boolean;
  value: DiffScope;
  onChange: (s: DiffScope) => void;
}) {
  const [commits, setCommits] = useState<Commit[]>([]);
  const head = p.status?.head;
  useEffect(() => {
    if (!head) return;
    let live = true;
    void attempt("无法列出提交", () => nodeApi(p.nodeId).git.listCommits({ workspace: p.workspace, worktree: p.worktree, limit: 20 })).then(
      (res) => live && res && setCommits(res.commits),
    );
    return () => {
      live = false;
    };
  }, [p.nodeId, p.workspace, p.worktree, head]);

  const repository = !p.outsideGit;
  const commitItems = commits.map((c) => ({ value: `commit:${c.sha}` as DiffScope, label: `${c.shortSha} ${c.subject}` }));
  const shown = p.value.startsWith("commit:") && !commitItems.some((c) => c.value === p.value);
  const items = [...SCOPES, ...commitItems, ...(shown ? [{ value: p.value, label: `提交 ${p.value.slice(7, 14)}` }] : [])];

  return (
    <Select<DiffScope> value={p.value} onValueChange={(v) => p.onChange(v!)} items={items}>
      <SelectTrigger size="xs" aria-label="差异范围" className="w-auto min-w-0 max-w-44">
        <SelectValue />
      </SelectTrigger>
      <SelectPopup align="start" className="max-w-80">
        {SCOPES.map((s) => (
          <SelectItem key={s.value} value={s.value} disabled={s.value === "session" ? !p.reviewable : !repository}>
            {s.label}
          </SelectItem>
        ))}
        {commitItems.length > 0 && (
          <SelectGroup>
            <SelectGroupLabel>最近的提交</SelectGroupLabel>
            {commitItems.map((c) => (
              <SelectItem key={c.value} value={c.value}>
                <span className="truncate">{c.label}</span>
              </SelectItem>
            ))}
          </SelectGroup>
        )}
      </SelectPopup>
    </Select>
  );
}

function DiffMenu({ onFoldAll, onCopyGitApply }: { onFoldAll: (collapsed: boolean) => void; onCopyGitApply?: () => void }) {
  const layout = useSetting("diffLayout");
  const ignoreWhitespace = useSetting("diffIgnoreWhitespace");
  return (
    <Menu>
      <MenuTrigger
        aria-label="更多差异选项"
        className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-subtle outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent [&_svg]:size-4"
      >
        <EllipsisIcon />
      </MenuTrigger>
      <MenuPopup align="end" className="w-48">
        <MenuItem onClick={() => onFoldAll(false)}>全部展开</MenuItem>
        <MenuItem onClick={() => onFoldAll(true)}>全部折叠</MenuItem>
        <MenuSeparator />
        <MenuRadioGroup value={layout} onValueChange={(v) => setSetting("diffLayout", v as typeof layout)}>
          <MenuRadioItem value="unified">统一</MenuRadioItem>
          <MenuRadioItem value="split">并排</MenuRadioItem>
        </MenuRadioGroup>
        <MenuSeparator />
        <MenuCheckboxItem checked={ignoreWhitespace} onCheckedChange={(v) => setSetting("diffIgnoreWhitespace", v)}>
          忽略空白
        </MenuCheckboxItem>
        <MenuSeparator />
        <MenuItem disabled={!onCopyGitApply} onClick={onCopyGitApply}>
          复制 git apply 命令
        </MenuItem>
      </MenuPopup>
    </Menu>
  );
}

function Branch({ status }: { status: GitStatus | undefined }) {
  if (!status) return null;
  if (!status.repository) return <span>不在 git 仓库</span>;
  return (
    <span className="flex min-w-0 items-center gap-1.5">
      <GitBranchIcon className="size-3.5 shrink-0" />
      <span className="truncate">{status.branch || status.head}</span>
      {status.upstream && (
        <span className="shrink-0 tabular-nums">
          ↑{status.ahead} ↓{status.behind}
        </span>
      )}
    </span>
  );
}
