// The Git pane's changes view: a work tree's uncommitted, staged or unstaged
// changes, a commit's, or files awaiting review, with a collapsible DiffFileTree, Git write
// operations (stage/unstage/discard/commit/push), hunk-level staging, and code
// line annotations wired straight into AnnotationDock.

import { create } from "@bufbuild/protobuf";
import { ConnectError } from "@connectrpc/connect";
import {
  ArrowUpIcon,
  CheckIcon,
  DiffIcon,
  EllipsisIcon,
  GitBranchIcon,
  ListTreeIcon,
  MinusIcon,
  PlusIcon,
  RefreshCwIcon,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import { GitChange, GitDiffScope, type Commit, type GitStatus } from "@molchuan/proto/node/v1/git";
import { FileChangeKind } from "@molchuan/proto/node/v1/item";
import { GetReviewFileResponseSchema, ReviewAvailability } from "@molchuan/proto/node/v1/review";

import { DiffFileTree, type TreeSection } from "~/components/panes/diff/DiffFileTree";
import { DiffFileView } from "~/components/panes/diff/DiffFileView";
import { GitTabs } from "~/components/panes/diff/GitTabs";
import { jumpTarget } from "~/components/panes/diff/diffTree";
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
  gitPath,
  pushBranch,
  relativeTo,
  stageFiles,
  unstageFiles,
  useGitFetched,
  useGitStatus,
} from "~/lib/git";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { setSetting, useSetting } from "~/lib/settings";
import { isComposing } from "~/lib/utils";
import { isExternalPath, slashPath } from "~/lib/paths";
import { nodeApi } from "~/rpc/client";
import { annotationsStore } from "~/state/annotations";
import { panes, useDiffJump, useDiffScope, wsKey, type DiffScope } from "~/state/panes";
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
  { value: "session", label: "待审阅", empty: "没有待审阅的改动" },
];

type Result = { files: DiffFile[]; truncated: boolean } | { error: string };

/** worktree is a Worktree.path, or "" for the workspace's own work tree, the only one with files awaiting review. */
export function DiffPane({ scope, nodeId, workspace, worktree }: Pick<PaneProps, "scope" | "nodeId" | "workspace"> & { worktree: string }) {
  const key = wsKey(nodeId, workspace.name);
  const node = useNode(nodeId)!.node;
  const git = useGitStatus(nodeId, workspace.name, worktree, { poll: true });
  const outsideGit = git.status?.repository === false || (!!git.error && !git.status);
  const reviewable = worktree === "";
  const chosen = useDiffScope(key);
  const diffScope = outsideGit ? "session" : chosen === "session" && !reviewable ? "all" : chosen;
  const [tick, setTick] = useState(0);
  const fetched = useGitFetched(nodeId, workspace.name, worktree);
  const result = useDiff(nodeId, workspace.name, worktree, diffScope, git.status?.repository, fetched + tick);
  const files = result && "files" in result ? result.files : undefined;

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
  const stagedFiles = useMemo(() => (git.status?.files ?? []).filter((f) => f.staged !== GitChange.UNSPECIFIED), [git.status]);
  const unstagedFiles = useMemo(() => (git.status?.files ?? []).filter((f) => f.unstaged !== GitChange.UNSPECIFIED), [git.status]);
  const untracked = useMemo(
    () => new Set((git.status?.files ?? []).filter((f) => f.unstaged === GitChange.UNTRACKED).map((f) => f.path)),
    [git.status],
  );
  const writableGit = !outsideGit && !!git.status?.repository && diffScope !== "session" && !diffScope.startsWith("commit:");

  const locate = (path: string) => {
    if (diffScope === "session") {
      const absolute = isExternalPath(slashPath(path)) ? slashPath(path) : `${workspace.path}/${path}`;
      const relative = relativeTo(workspace.path, absolute);
      return { absolute, relative, shown: relative };
    }
    const at = gitPath(git.status!, path);
    return { ...at, shown: at.relative === at.absolute ? path : at.relative };
  };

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

  // A diff annotation in the composer asked for one of its lines, or the composer's changes for a file, by a tool's path.
  const jump = useDiffJump((s) => s[key]);
  useEffect(() => {
    if (!jump || !files) return;
    panes.consumeDiffJump(key);
    const target = jumpTarget(files.map((f) => ({ id: f.path, path: locate(f.path).shown })), jump.path);
    if (target) jumpToFile(target, jump.line);
    else toast("当前差异范围里没有这个文件", jump.path, { tone: "info", duration: 3000 });
    // locate and jumpToFile read only what files was drawn with.
  }, [jump, files, key]);

  const adds = files?.reduce((n, f) => n + f.adds, 0) ?? 0;
  const dels = files?.reduce((n, f) => n + f.dels, 0) ?? 0;
  const fileByPath = useMemo(() => new Map(files?.map((f) => [f.path, f])), [files]);
  // The file tree names only files the diff shows, so each one scrolls somewhere, by the path the diff shows.
  const entries = (paths: string[]) =>
    paths.flatMap((id) => {
      if (!fileByPath.has(id)) return [];
      const path = locate(id).shown;
      return path.toLowerCase().includes(treeFilter.toLowerCase()) ? [{ id, path }] : [];
    });
  const stagedPaths = stagedFiles.map((f) => f.path).filter((p) => fileByPath.has(p));
  const unstagedPaths = unstagedFiles.map((f) => f.path).filter((p) => fileByPath.has(p));
  const stageAction = { kind: "stage" as const, run: (p: string) => handleStage([p]) };
  const unstageAction = { kind: "unstage" as const, run: (p: string) => handleUnstage([p]) };
  const treeSections: TreeSection[] = !files
    ? []
    : writableGit && diffScope === "all"
      ? [
          ...(stagedPaths.length > 0 ? [{ title: `已暂存 (${stagedPaths.length})`, entries: entries(stagedPaths), action: unstageAction }] : []),
          ...(unstagedPaths.length > 0 ? [{ title: `未暂存 (${unstagedPaths.length})`, entries: entries(unstagedPaths), action: stageAction }] : []),
        ]
      : writableGit
        ? [
            diffScope === "staged"
              ? { title: `已暂存 (${files.length})`, entries: entries(files.map((f) => f.path)), action: unstageAction }
              : { title: `未暂存 (${files.length})`, entries: entries(files.map((f) => f.path)), action: stageAction },
          ]
        : [{ title: `${diffScope === "session" ? "待审阅" : "已更改的文件"} (${files.length})`, entries: entries(files.map((f) => f.path)) }];
  // In all the changes a file staged and changed again since has hunks of both, which only their own scopes tell apart.
  const mixed = writableGit && diffScope === "all" && stagedPaths.some((p) => unstagedPaths.includes(p));

  return (
    <PaneFrame
      scope={scope}
      kind="diff"
      title="Git"
      tabs={<GitTabs scope={scope} tab="changes" />}
      actions={
        <>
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
              setTick((t) => t + 1);
            }}
          />
          <DiffMenu onFoldAll={(all) => setFold({ all, flipped: new Set() })} />
        </>
      }
      toolbar={
        <div className="flex flex-col border-divider border-b">
          <div className="flex h-9 shrink-0 items-center gap-2 px-3 text-[13px] text-subtle">
            <Branch status={git.status} />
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
            {!writableGit && files && files.length > 0 && (
              <span className="ms-auto flex shrink-0 items-center gap-2 tabular-nums">
                {files.length} 个文件
                <DiffStat adds={adds} dels={dels} className="text-[13px]" />
              </span>
            )}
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
        <div ref={attachScroller} className="pane-scroll relative min-w-0 flex-1 overflow-y-auto">
          {diffScope !== "session" && git.error && !git.status ? (
            <PaneEmpty icon={DiffIcon}>{git.error}</PaneEmpty>
          ) : !result ? (
            <div className="flex h-full items-center justify-center">
              <Spinner />
            </div>
          ) : "error" in result ? (
            <PaneEmpty icon={DiffIcon}>{result.error}</PaneEmpty>
          ) : result.files.length === 0 ? (
            <PaneEmpty icon={DiffIcon}>{emptyText(diffScope)}</PaneEmpty>
          ) : (
            <>
              {result.files.map((file) => {
                const at = locate(file.path);
                const st = statusByPath.get(file.path);
                const isUntracked = diffScope !== "session" && untracked.has(file.path);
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
                    collapsed={collapsed(file.path)}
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
        {showTree && files && files.length > 0 && (
          <DiffFileTree
            sections={treeSections}
            files={fileByPath}
            untracked={diffScope === "session" ? new Set() : untracked}
            filter={treeFilter}
            onFilter={setTreeFilter}
            scroller={scroller}
            busy={gitBusy > 0}
            note={mixed && "同时有已暂存和未暂存改动的文件，切到“未暂存”或“已暂存”可逐块暂存或取消暂存"}
            onSelect={jumpToFile}
          />
        )}
      </div>
    </PaneFrame>
  );
}

function emptyText(scope: DiffScope): string {
  return SCOPES.find((s) => s.value === scope)?.empty ?? "这个提交没有改动文件";
}

function firstLine(file: DiffFile): number | undefined {
  return file.hunks[0]?.lines.find((l) => l.kind !== "ctx")?.new ?? file.hunks[0]?.lines[0]?.new;
}

/** The diff of scope, fetched again on every change of tick; a fetch that brings the same patch keeps what was drawn. */
function useDiff(
  nodeId: string,
  workspace: string,
  worktree: string,
  scope: DiffScope,
  repository: boolean | undefined,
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
      (files) => live && setReviewFetched({ key: reviewKey, result: { files, truncated: false } }),
      (err) => live && setReviewFetched({ key: reviewKey, result: { error: ConnectError.from(err).rawMessage } }),
    );
    return () => {
      live = false;
    };
  }, [scope, reviewKey, reviewRev, review, nodeId, workspace, tick]);

  const request = `${nodeId}|${workspace}|${worktree}|${scope}|${ignoreWhitespace}`;
  const [fetched, setFetched] = useState<{ request: string; result: Result }>();
  // The files of the last patch by their section: a refetch parses only the
  // files that changed and keeps the others as they were, so their views keep
  // what they drew.
  const parsed = useRef(new Map<string, DiffFile>());
  const last = useRef<{ request: string; patch: string; truncated: boolean }>(undefined);

  useEffect(() => {
    if (scope === "session" || !repository) return;
    let live = true;
    const commit = scope.startsWith("commit:") ? scope.slice("commit:".length) : "";
    const gitScope = scope === "staged" ? GitDiffScope.STAGED : scope === "unstaged" ? GitDiffScope.UNSTAGED : GitDiffScope.UNSPECIFIED;
    nodeApi(nodeId)
      .git.getGitDiff({ workspace, worktree, scope: gitScope, commit, ignoreWhitespace })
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
          setFetched({ request, result: { files, truncated: res.truncated } });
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
  }, [request, repository, tick]);

  if (scope === "session") {
    if (!review) return undefined;
    if (review.availability === ReviewAvailability.TOO_LARGE) return { error: "此目录无法审阅" };
    if (review.files.length === 0) return { files: [], truncated: false };
    return reviewFetched?.key === reviewKey ? reviewFetched.result : undefined;
  }
  return fetched?.request === request ? fetched.result : undefined;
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
      <SelectTrigger size="sm" aria-label="差异范围" className="w-auto min-w-0 max-w-40">
        <SelectValue />
      </SelectTrigger>
      <SelectPopup align="end" className="max-w-80">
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

function DiffMenu({ onFoldAll }: { onFoldAll: (collapsed: boolean) => void }) {
  const layout = useSetting("diffLayout");
  const wordDiff = useSetting("diffWordDiff");
  const ignoreWhitespace = useSetting("diffIgnoreWhitespace");
  return (
    <Menu>
      <MenuTrigger
        aria-label="更多差异选项"
        className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-subtle outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent [&_svg]:size-4"
      >
        <EllipsisIcon />
      </MenuTrigger>
      <MenuPopup align="end" className="w-44">
        <MenuItem onClick={() => onFoldAll(false)}>全部展开</MenuItem>
        <MenuItem onClick={() => onFoldAll(true)}>全部折叠</MenuItem>
        <MenuSeparator />
        <MenuRadioGroup value={layout} onValueChange={(v) => setSetting("diffLayout", v as typeof layout)}>
          <MenuRadioItem value="unified">统一</MenuRadioItem>
          <MenuRadioItem value="split">并排</MenuRadioItem>
        </MenuRadioGroup>
        <MenuSeparator />
        <MenuCheckboxItem checked={wordDiff} onCheckedChange={(v) => setSetting("diffWordDiff", v)}>
          词级差异
        </MenuCheckboxItem>
        <MenuCheckboxItem checked={ignoreWhitespace} onCheckedChange={(v) => setSetting("diffIgnoreWhitespace", v)}>
          忽略空白
        </MenuCheckboxItem>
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
