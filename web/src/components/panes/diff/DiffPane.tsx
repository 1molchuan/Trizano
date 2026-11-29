// The diff pane: the workspace's uncommitted, staged or unstaged changes, a
// commit's, or this session's own, one file at a time. After t3code
// apps/web/src/components/DiffPanel.tsx (MIT, see web/LICENSE-t3code); the
// look is Claude Desktop's (research2/desktop-panes.md §8).

import { ConnectError } from "@connectrpc/connect";
import { DiffIcon, EllipsisIcon, GitBranchIcon, RefreshCwIcon } from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { GitChange, GitDiffScope, type Commit, type GitStatus } from "@molchuan/proto/node/v1/git";

import { DiffFileView } from "~/components/panes/diff/DiffFileView";
import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneButton, PaneFrame } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { DiffStat } from "~/components/session/timeline/DiffView";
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
import { parsePatch, sessionPatch, type DiffFile } from "~/lib/diff";
import { gitPath, relativeTo, useGitStatus } from "~/lib/git";
import { editorOf, openIn, useCanOpenIn } from "~/lib/openIn";
import { setSetting, useSetting } from "~/lib/settings";
import { nodeApi } from "~/rpc/client";
import { panes, useDiffScope, wsKey, type DiffScope } from "~/state/panes";
import { useNode, useTimeline } from "~/state/store";
import { attempt } from "~/state/toast";

/** Below this width side by side would leave too little of each line. */
const SPLIT_MIN_PX = 768;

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
  const width = useWidth(body);
  const split = useSetting("diffLayout") === "split" && width >= SPLIT_MIN_PX;
  const editor = useSetting("editor");
  const canOpenIn = useCanOpenIn();
  const untracked = new Set(git.status?.files.filter((f) => f.unstaged === GitChange.UNTRACKED).map((f) => f.path));

  /** Where a file of this diff is: shown and opened relative to the workspace when inside it. */
  const locate = (path: string) => {
    if (diffScope === "session") {
      const absolute = path.startsWith("/") ? path : `${workspace.path}/${path}`;
      const relative = relativeTo(workspace.path, absolute);
      return { absolute, relative, shown: relative };
    }
    const at = gitPath(git.status!, path);
    return { ...at, shown: at.relative === at.absolute ? path : at.relative };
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
        <div className="flex h-9 shrink-0 items-center gap-2 border-divider border-b px-3 text-[13px] text-subtle">
          <Branch status={git.status} />
          {files && files.length > 0 && (
            <span className="ms-auto flex shrink-0 items-center gap-2 tabular-nums">
              {files.length} 个文件
              <DiffStat adds={adds} dels={dels} className="text-[13px]" />
            </span>
          )}
        </div>
      }
    >
      <div ref={setBody} className="absolute inset-0 overflow-y-auto pane-scroll">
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
              return (
                <DiffFileView
                  key={file.path}
                  file={file}
                  shown={at.shown}
                  untracked={diffScope !== "session" && untracked.has(file.path)}
                  collapsed={collapsed(file.path)}
                  split={split}
                  editorTitle={editorOf(editor).title}
                  onToggle={() => toggle(file.path)}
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
    </PaneFrame>
  );
}

function emptyText(scope: DiffScope, outsideGit: boolean): string {
  if (outsideGit) return "这个工作区不在 git 仓库里";
  return SCOPES.find((s) => s.value === scope)?.empty ?? "这个提交没有改动文件";
}

/** The first line a file's changes touch on its new side. */
function firstLine(file: DiffFile): number | undefined {
  return file.hunks[0]?.lines.find((l) => l.kind !== "ctx")?.new ?? file.hunks[0]?.lines[0]?.new;
}

/**
 * The files of the diff in scope. Git's come from the node, fetched again
 * whenever the status changes (it keeps its identity while unchanged) or
 * tick moves; the session's are its own FileChanges.
 */
function useDiff(
  nodeId: string,
  workspace: string,
  sessionName: string,
  scope: DiffScope,
  status: GitStatus | undefined,
  tick: number,
): Result | undefined {
  const items = useTimeline(nodeId, sessionName)?.items;
  const ignoreWhitespace = useSetting("diffIgnoreWhitespace");
  const own = useMemo(
    () => (scope === "session" && items ? { files: parsePatch(sessionPatch(items)), truncated: false } : undefined),
    [scope, items],
  );
  const request = `${nodeId}|${workspace}|${scope}|${ignoreWhitespace}`;
  const [fetched, setFetched] = useState<{ request: string; result: Result }>();

  useEffect(() => {
    if (scope === "session" || !status?.repository) return;
    let live = true;
    const commit = scope.startsWith("commit:") ? scope.slice("commit:".length) : "";
    const gitScope = scope === "staged" ? GitDiffScope.STAGED : scope === "unstaged" ? GitDiffScope.UNSTAGED : GitDiffScope.UNSPECIFIED;
    nodeApi(nodeId)
      .git.getGitDiff({ workspace, scope: gitScope, commit, ignoreWhitespace })
      .then(
        (res): Result => ({ files: parsePatch(res.unifiedDiff), truncated: res.truncated }),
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

/** "main ↑1 ↓2", or the commit when HEAD is detached. */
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
