// The diff pane: the workspace's uncommitted, staged or unstaged changes, a
// commit's, or this session's own, with a collapsible DiffFileTree, Git write
// operations (stage/unstage/discard/commit/push), hunk-level staging, and code
// line annotations wired straight into AnnotationDock.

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
import { useEffect, useMemo, useRef, useState } from "react";

import { GitChange, GitDiffScope, type Commit, type GitStatus } from "@molchuan/proto/node/v1/git";

import { DiffFileView } from "~/components/panes/diff/DiffFileView";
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
import { hunkPatch, parsePatch, patchSections, sessionPatch, type DiffFile, type DiffHunk } from "~/lib/diff";
import { fileIcon } from "~/lib/fileIcon";
import {
  commitChanges,
  discardFiles,
  gitPath,
  pushBranch,
  relativeTo,
  stageFiles,
  unstageFiles,
  useGitStatus,
} from "~/lib/git";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { setSetting, useSetting } from "~/lib/settings";
import { isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { annotationsStore } from "~/state/annotations";
import { panes, useDiffScope, wsKey, type DiffScope } from "~/state/panes";
import { useNode, useTimeline } from "~/state/store";
import { loadTimeline } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

/** Below this width side by side would leave too little of each line. */
const SPLIT_MIN_PX = 768;
/** Above this width the collapsible diff file tree shows beside the hunks by default. */
const TREE_DEFAULT_MIN_PX = 660;

const SCOPES: { value: DiffScope; label: string; empty: string }[] = [
  { value: "all", label: "未提交的全部改动", empty: "没有未提交的改动" },
  { value: "staged", label: "已暂存", empty: "没有已暂存的改动" },
  { value: "unstaged", label: "未暂存", empty: "没有未暂存的改动" },
  { value: "session", label: "本会话", empty: "本会话还没有改动文件" },
];

type Result = { files: DiffFile[]; truncated: boolean } | { error: string };

export function DiffPane({ scope, nodeId, session, workspace }: PaneProps) {
  const key = wsKey(nodeId, workspace.name);
  const node = useNode(nodeId)!.node;
  const git = useGitStatus(nodeId, workspace.name, { poll: true });
  const outsideGit = git.status?.repository === false;
  const chosen = useDiffScope(key);
  const diffScope = outsideGit ? "session" : chosen;
  const [tick, setTick] = useState(0);
  const result = useDiff(nodeId, workspace.name, session.name, diffScope, git.status, tick);
  const files = result && "files" in result ? result.files : undefined;

  const collapsedSetting = useSetting("diffCollapsed");
  const [fold, setFold] = useState(() => ({ all: collapsedSetting, flipped: new Set<string>() }));
  const collapsed = (path: string) => fold.all !== fold.flipped.has(path);
  const toggle = (path: string) =>
    setFold(({ all, flipped }) => {
      const next = new Set(flipped);
      if (!next.delete(path)) next.add(path);
      return { all, flipped: next };
    });

  const [body, setBody] = useState<HTMLDivElement | null>(null);
  const [scroller, setScroller] = useState<HTMLDivElement | null>(null);
  const width = useWidth(body);
  const split = useSetting("diffLayout") === "split" && width >= SPLIT_MIN_PX;
  const [treePref, setTreePref] = useState<boolean | null>(null);
  const showTree = treePref ?? width >= TREE_DEFAULT_MIN_PX;
  const editor = useSetting("editor");
  const canOpenIn = useCanOpenIn();
  const [commitMsg, setCommitMsg] = useState("");
  const [treeFilter, setTreeFilter] = useState("");
  const [gitBusy, setGitBusy] = useState(false);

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
      const absolute = path.startsWith("/") ? path : `${workspace.path}/${path}`;
      const relative = relativeTo(workspace.path, absolute);
      return { absolute, relative, shown: relative };
    }
    const at = gitPath(git.status!, path);
    return { ...at, shown: at.relative === at.absolute ? path : at.relative };
  };

  const runGitAction = async (fn: () => Promise<unknown>) => {
    setGitBusy(true);
    try {
      await fn();
      setTick((t) => t + 1);
    } finally {
      setGitBusy(false);
    }
  };

  const handleStage = (paths?: string[], all = false) =>
    void runGitAction(() => stageFiles(nodeId, workspace.name, { paths, all }));

  const handleUnstage = (paths?: string[], all = false) =>
    void runGitAction(() => unstageFiles(nodeId, workspace.name, { paths, all }));

  const handleDiscard = async (path: string, isUntracked: boolean) => {
    const ok = await confirm({
      title: `放弃「${path}」的未暂存改动？`,
      description: isUntracked ? "该未跟踪文件将被永久删除，无法恢复。" : "该文件未暂存的修改将被还原为索引内容，无法恢复。",
      action: "放弃改动",
      destructive: true,
    });
    if (!ok) return;
    await runGitAction(() => discardFiles(nodeId, workspace.name, { paths: [path] }));
  };

  const handleStageHunk = (file: DiffFile, hunk: DiffHunk) =>
    void runGitAction(() => stageFiles(nodeId, workspace.name, { patch: hunkPatch(file, hunk) }));

  const handleUnstageHunk = (file: DiffFile, hunk: DiffHunk) =>
    void runGitAction(() => unstageFiles(nodeId, workspace.name, { patch: hunkPatch(file, hunk) }));

  const handleCommit = async () => {
    const msg = commitMsg.trim();
    if (!msg) return;
    await runGitAction(async () => {
      if (stagedFiles.length === 0 && unstagedFiles.length > 0) {
        const st = await stageFiles(nodeId, workspace.name, { all: true });
        if (!st) return;
      }
      const res = await commitChanges(nodeId, workspace.name, msg);
      if (res) {
        setCommitMsg("");
        toast("已创建提交", res.sha ? `${res.sha} · ${msg}` : msg, { tone: "success", duration: 2500 });
      }
    });
  };

  const handlePush = async () => {
    await runGitAction(async () => {
      const setUpstream = !git.status?.upstream;
      const res = await pushBranch(nodeId, workspace.name, setUpstream);
      if (res) toast("推送成功", res.output || git.status?.branch || "已推送到远端", { tone: "success", duration: 2500 });
    });
  };

  const jumpToFile = (path: string) => {
    if (collapsed(path)) toggle(path);
    requestAnimationFrame(() => {
      // At once: on the way, smooth scrolling would draw every file it passes.
      scroller?.querySelector<HTMLElement>(`[data-diff-file="${CSS.escape(path)}"]`)?.scrollIntoView({ block: "start" });
    });
  };

  const adds = files?.reduce((n, f) => n + f.adds, 0) ?? 0;
  const dels = files?.reduce((n, f) => n + f.dels, 0) ?? 0;

  return (
    <PaneFrame
      scope={scope}
      kind="diff"
      title="更改"
      actions={
        <>
          <ScopeSelect
            nodeId={nodeId}
            workspace={workspace.name}
            status={git.status}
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
                  <Button variant="ghost" size="xs" disabled={gitBusy} onClick={() => handleStage(undefined, true)}>
                    <PlusIcon className="size-3" />
                    全部暂存
                  </Button>
                )}
                {stagedFiles.length > 0 && (
                  <Button variant="ghost" size="xs" disabled={gitBusy} onClick={() => handleUnstage(undefined, true)}>
                    <MinusIcon className="size-3" />
                    全部取消
                  </Button>
                )}
                <Button
                  variant="outline"
                  size="xs"
                  disabled={gitBusy || !git.status?.branch}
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
                  if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && commitMsg.trim() && !gitBusy) {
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
                disabled={gitBusy || !commitMsg.trim()}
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
        <div ref={setScroller} className="pane-scroll min-w-0 flex-1 overflow-y-auto">
          {git.error && !git.status ? (
            <PaneEmpty icon={DiffIcon}>{git.error}</PaneEmpty>
          ) : !result ? (
            <div className="flex h-full items-center justify-center">
              <Spinner />
            </div>
          ) : "error" in result ? (
            <PaneEmpty icon={DiffIcon}>{result.error}</PaneEmpty>
          ) : result.files.length === 0 ? (
            <PaneEmpty icon={DiffIcon}>{emptyText(diffScope, outsideGit)}</PaneEmpty>
          ) : (
            <>
              {result.files.map((file) => {
                const at = locate(file.path);
                const st = statusByPath.get(file.path);
                const isUntracked = diffScope !== "session" && untracked.has(file.path);
                const canStageFile = writableGit && (st ? st.unstaged !== GitChange.UNSPECIFIED : diffScope !== "staged");
                const canUnstageFile = writableGit && (st ? st.staged !== GitChange.UNSPECIFIED : diffScope === "staged");
                const canDiscardFile = writableGit && !!st && st.unstaged !== GitChange.UNSPECIFIED;
                const canStageHunk = writableGit && !isUntracked && diffScope === "unstaged";
                const canUnstageHunk = writableGit && !isUntracked && diffScope === "staged";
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
                    onToggle={() => toggle(file.path)}
                    onStageFile={canStageFile ? () => handleStage([file.path]) : undefined}
                    onUnstageFile={canUnstageFile ? () => handleUnstage([file.path]) : undefined}
                    onDiscardFile={canDiscardFile ? () => void handleDiscard(file.path, isUntracked) : undefined}
                    onStageHunk={canStageHunk ? (h) => handleStageHunk(file, h) : undefined}
                    onUnstageHunk={canUnstageHunk ? (h) => handleUnstageHunk(file, h) : undefined}
                    onAnnotateLine={(lineNo, lineText, note) => {
                      const snippet = lineText.trim() ? `${at.shown}:${lineNo}\n${lineText.trim()}` : `${at.shown}:${lineNo}`;
                      annotationsStore.add(scope, `diff:${at.shown}:${lineNo}`, snippet, note);
                      toast("已加入批注栏", `${at.shown}:${lineNo}`, { tone: "success", duration: 2000 });
                    }}
                    onOpenFile={file.change === "deleted" ? undefined : () => panes.openFile(scope, key, at.relative, firstLine(file))}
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
        {/* CodexHost-style right inspector file tree with filter */}
        {showTree && files && files.length > 0 && (
          <aside className="flex w-56 shrink-0 flex-col border-divider border-l bg-card/30">
            <div className="border-divider border-b p-2">
              <input
                value={treeFilter}
                onChange={(e) => setTreeFilter(e.target.value)}
                placeholder="筛选文件…"
                aria-label="筛选变更文件"
                className="h-7 w-full rounded-md border border-input bg-background/80 px-2 text-xs outline-none placeholder:text-placeholder focus:border-ring"
              />
            </div>
            <div className="pane-scroll min-h-0 flex-1 overflow-y-auto py-1.5">
              {writableGit && (stagedFiles.length > 0 || unstagedFiles.length > 0) ? (
                <>
                  {stagedFiles.length > 0 && (
                    <FileTreeGroup
                      title={`已暂存 (${stagedFiles.length})`}
                      paths={stagedFiles.map((f) => f.path).filter((p) => !treeFilter || p.toLowerCase().includes(treeFilter.toLowerCase()))}
                      onSelect={jumpToFile}
                      actionIcon="unstage"
                      onAction={(p) => handleUnstage([p])}
                    />
                  )}
                  {unstagedFiles.length > 0 && (
                    <FileTreeGroup
                      title={`未暂存 (${unstagedFiles.length})`}
                      paths={unstagedFiles.map((f) => f.path).filter((p) => !treeFilter || p.toLowerCase().includes(treeFilter.toLowerCase()))}
                      onSelect={jumpToFile}
                      actionIcon="stage"
                      onAction={(p) => handleStage([p])}
                    />
                  )}
                </>
              ) : (
                <FileTreeGroup
                  title={`已更改的文件 (${files.length})`}
                  paths={files.map((f) => f.path).filter((p) => !treeFilter || p.toLowerCase().includes(treeFilter.toLowerCase()))}
                  onSelect={jumpToFile}
                />
              )}
            </div>
          </aside>
        )}
      </div>
    </PaneFrame>
  );
}

function FileTreeGroup({
  title,
  paths,
  onSelect,
  actionIcon,
  onAction,
}: {
  title: string;
  paths: string[];
  onSelect: (path: string) => void;
  actionIcon?: "stage" | "unstage";
  onAction?: (path: string) => void;
}) {
  return (
    <div className="mb-2">
      <div className="px-2.5 py-1 font-medium text-[11px] text-muted-foreground">{title}</div>
      <ul className="flex flex-col gap-0.5 px-1">
        {paths.map((p) => {
          const Icon = fileIcon(p);
          const name = p.split("/").pop() ?? p;
          return (
            <li key={p} className="group/ft flex items-center gap-1 rounded-md px-1.5 py-1 text-xs hover:bg-accent">
              <button
                type="button"
                title={p}
                onClick={() => onSelect(p)}
                className="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 text-left"
              >
                <Icon className="size-3.5 shrink-0 text-subtle" />
                <span className="min-w-0 truncate text-foreground/90">{name}</span>
              </button>
              {actionIcon && onAction && (
                <button
                  type="button"
                  aria-label={actionIcon === "stage" ? `暂存 ${p}` : `取消暂存 ${p}`}
                  title={actionIcon === "stage" ? "暂存" : "取消暂存"}
                  onClick={() => onAction(p)}
                  className="flex size-4 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground opacity-0 hover:bg-background hover:text-foreground group-hover/ft:opacity-100"
                >
                  {actionIcon === "stage" ? <PlusIcon className="size-3" /> : <MinusIcon className="size-3" />}
                </button>
              )}
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function emptyText(scope: DiffScope, outsideGit: boolean): string {
  if (outsideGit) return "这个工作区不在 git 仓库里";
  return SCOPES.find((s) => s.value === scope)?.empty ?? "这个提交没有改动文件";
}

function firstLine(file: DiffFile): number | undefined {
  return file.hunks[0]?.lines.find((l) => l.kind !== "ctx")?.new ?? file.hunks[0]?.lines[0]?.new;
}

function useDiff(
  nodeId: string,
  workspace: string,
  sessionName: string,
  scope: DiffScope,
  status: GitStatus | undefined,
  tick: number,
): Result | undefined {
  const timeline = useTimeline(nodeId, sessionName);
  const items = timeline?.items;
  // The session's own changes are those of all its turns.
  const earlier = timeline?.earlier ?? 0;
  useEffect(() => {
    if (scope === "session" && earlier > 0) void attempt("无法加载更早的对话", () => loadTimeline(nodeId, sessionName, true));
  }, [scope, earlier, nodeId, sessionName]);
  const ignoreWhitespace = useSetting("diffIgnoreWhitespace");
  const own = useMemo(
    () => (scope === "session" && items ? { files: parsePatch(sessionPatch(items)), truncated: false } : undefined),
    [scope, items],
  );
  const request = `${nodeId}|${workspace}|${scope}|${ignoreWhitespace}`;
  const [fetched, setFetched] = useState<{ request: string; result: Result }>();
  // The files of the last patch by their section: a refetch parses only the
  // files that changed and keeps the others as they were, so their views keep
  // what they drew.
  const parsed = useRef(new Map<string, DiffFile>());

  useEffect(() => {
    if (scope === "session" || !status?.repository) return;
    let live = true;
    const commit = scope.startsWith("commit:") ? scope.slice("commit:".length) : "";
    const gitScope = scope === "staged" ? GitDiffScope.STAGED : scope === "unstaged" ? GitDiffScope.UNSTAGED : GitDiffScope.UNSPECIFIED;
    nodeApi(nodeId)
      .git.getGitDiff({ workspace, scope: gitScope, commit, ignoreWhitespace })
      .then(
        (res): Result => {
          const next = new Map<string, DiffFile>();
          const files = patchSections(res.unifiedDiff).map((section) => {
            const file = parsed.current.get(section) ?? parsePatch(section)[0]!;
            next.set(section, file);
            return file;
          });
          parsed.current = next;
          return { files, truncated: res.truncated };
        },
        (err): Result => ({ error: ConnectError.from(err).rawMessage }),
      )
      .then((result) => live && setFetched({ request, result }));
    return () => {
      live = false;
    };
  }, [request, status, tick]);

  return scope === "session" ? own : fetched?.request === request ? fetched.result : undefined;
}

function ScopeSelect(p: { nodeId: string; workspace: string; status: GitStatus | undefined; value: DiffScope; onChange: (s: DiffScope) => void }) {
  const [commits, setCommits] = useState<Commit[]>([]);
  const head = p.status?.head;
  useEffect(() => {
    if (!head) return;
    void attempt("无法列出提交", () => nodeApi(p.nodeId).git.listCommits({ workspace: p.workspace, limit: 20 })).then(
      (res) => res && setCommits(res.commits),
    );
  }, [p.nodeId, p.workspace, head]);

  const repository = p.status?.repository ?? true;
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
          <SelectItem key={s.value} value={s.value} disabled={!repository && s.value !== "session"}>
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
