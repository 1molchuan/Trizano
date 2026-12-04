// The views of the IDE window's primary sidebar (docs/ide.md §16.2):
// the workspace's files, finding a file by name, what awaits review and
// source control.

import { CheckIcon, ChevronsDownUpIcon, FilePlusIcon, RefreshCwIcon, SearchIcon, XIcon } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";

import { ReviewAvailability } from "@molchuan/proto/node/v1/review";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { DiffPane } from "~/components/panes/diff/DiffPane";
import { FileTree } from "~/components/panes/files/FileTree";
import { baseName, charPositions, dirName, filesView, listingKey, useFilesView } from "~/components/panes/files/files";
import { PanePlacementContext } from "~/components/panes/PaneFrame";
import { acceptAllReview, rejectAllReview, ReviewFileList } from "~/components/session/composer/ChangesDock";
import { Hint } from "~/components/ui/hint";
import { Spinner } from "~/components/ui/spinner";
import { consumeNewFileSignal, useNewFileSignal } from "~/lib/commands";
import { fileIcon } from "~/lib/fileIcon";
import { cn, isComposing } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { panes, wsKey } from "~/state/panes";
import type { ReviewEntry } from "~/state/review";
import { attempt } from "~/state/toast";

const SEARCH_DEBOUNCE_MS = 80;
const SEARCH_LIMIT = 100;

/** A view's title row, as VS Code's: the name in small capitals, its actions at the end. */
export function ViewHeader({ title, children }: { title: string; children?: ReactNode }) {
  return (
    <div className="flex h-9 shrink-0 items-center gap-0.5 ps-4 pe-2">
      <h2 className="min-w-0 flex-1 truncate font-medium text-[11px] text-muted-foreground uppercase tracking-wider">{title}</h2>
      {children}
    </div>
  );
}

/** A 22px icon button of a view's title row. */
export function ViewButton({ label, onClick, children, className }: { label: string; onClick: () => void; children: ReactNode; className?: string }) {
  return (
    <Hint label={label} side="bottom">
      <button
        type="button"
        aria-label={label}
        onClick={onClick}
        className={cn(
          "flex size-[22px] shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring [&_svg]:size-4",
          className,
        )}
      >
        {children}
      </button>
    </Hint>
  );
}

export function ExplorerView({ nodeId, workspace, active }: { nodeId: string; workspace: Workspace; active: string | null }) {
  const key = wsKey(nodeId, workspace.name);
  const [creating, setCreating] = useState<string | null>(null);
  const newFileSignal = useNewFileSignal();
  useEffect(() => {
    if (newFileSignal?.wsKey !== key) return;
    consumeNewFileSignal();
    setCreating(pickedFolder());
  }, [newFileSignal, key]);

  /** The folder a new file goes in: the one picked in the tree, or the picked file's. */
  const pickedFolder = () => {
    const cursor = useFilesView.getState().cursor[key];
    if (!cursor) return "";
    const entry = useFilesView.getState().listings[listingKey(key, dirName(cursor))]?.entries.find((e) => e.path === cursor);
    return entry?.directory ? cursor : dirName(cursor);
  };

  const create = async (path: string) => {
    setCreating(null);
    if (path === "") return;
    const made = await attempt("无法新建文件", () => nodeApi(nodeId).files.writeFile({ workspace: workspace.name, path, text: "", expectedSha256: "" }));
    if (!made) return;
    filesView.refresh(key);
    panes.showFile(key, path);
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <ViewHeader title="资源管理器">
        <ViewButton label="新建文件" onClick={() => setCreating(pickedFolder())}>
          <FilePlusIcon />
        </ViewButton>
        <ViewButton label="刷新" onClick={() => filesView.refresh(key)}>
          <RefreshCwIcon />
        </ViewButton>
        <ViewButton label="全部折叠" onClick={() => filesView.collapseAll(key)}>
          <ChevronsDownUpIcon />
        </ViewButton>
      </ViewHeader>
      <div className="flex h-6 shrink-0 items-center px-4 font-semibold text-[11px] uppercase tracking-wide" title={workspace.path}>
        <span className="truncate">{workspace.title}</span>
      </div>
      {creating !== null && (
        <input
          autoFocus
          aria-label="新文件的路径"
          defaultValue={creating === "" ? "" : `${creating}/`}
          placeholder="新文件的路径，如 src/main.ts"
          onBlur={() => setCreating(null)}
          onKeyDown={(e) => {
            if (isComposing(e.nativeEvent)) return;
            if (e.key === "Enter") void create(e.currentTarget.value.trim().replace(/^\/+/, ""));
            if (e.key === "Escape") setCreating(null);
          }}
          className="mx-2 mb-1 h-6 shrink-0 rounded border border-ring bg-background px-1.5 text-[13px] outline-none"
        />
      )}
      <div className="min-h-0 flex-1">
        <FileTree nodeId={nodeId} wsKey={key} workspace={workspace} active={active} onOpen={(path) => panes.showFile(key, path)} />
      </div>
    </div>
  );
}

export function SearchView({ nodeId, workspace }: { nodeId: string; workspace: Workspace }) {
  const key = wsKey(nodeId, workspace.name);
  const [query, setQuery] = useState("");
  const [found, setFound] = useState<{ path: string; positions: number[] }[]>();
  const q = query.trim();

  useEffect(() => {
    if (q === "") {
      setFound(undefined);
      return;
    }
    let live = true;
    const timer = setTimeout(async () => {
      const res = await attempt("无法查找文件", () => nodeApi(nodeId).files.searchFiles({ workspace: workspace.name, query: q, limit: SEARCH_LIMIT }));
      if (live && res) setFound(res.matches.filter((m) => !m.directory).map((m) => ({ path: m.path, positions: charPositions(m.path, m.positions) })));
    }, SEARCH_DEBOUNCE_MS);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [nodeId, workspace.name, q]);

  return (
    <div className="flex h-full min-h-0 flex-col">
      <ViewHeader title="搜索" />
      <label className="mx-3 mb-2 flex h-7 shrink-0 items-center gap-1.5 rounded border border-input bg-background px-2 text-[13px] focus-within:border-ring">
        <SearchIcon className="size-3.5 shrink-0 text-muted-foreground" />
        <input
          autoFocus
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="按文件名搜索"
          className="min-w-0 flex-1 bg-transparent outline-none placeholder:text-muted-foreground"
        />
      </label>
      {found && (
        <p className="shrink-0 px-4 pb-1 text-[11px] text-muted-foreground">{found.length === 0 ? "没有匹配的文件" : `${found.length} 个文件`}</p>
      )}
      <ul className="pane-scroll min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        {found?.map((hit) => {
          const Icon = fileIcon(hit.path);
          const name = baseName(hit.path);
          const nameStart = [...hit.path].length - [...name].length;
          const marked = new Set(hit.positions);
          return (
            <li key={hit.path}>
              <button
                type="button"
                title={hit.path}
                onClick={() => panes.showFile(key, hit.path)}
                className="flex w-full cursor-pointer items-center gap-1.5 rounded px-2 py-0.5 text-left text-[13px] outline-none hover:bg-accent focus-visible:bg-accent"
              >
                <Icon className="size-3.5 shrink-0 opacity-80" />
                <span className="shrink-0">
                  {[...name].map((ch, i) => (
                    <span key={i} className={cn(marked.has(nameStart + i) && "font-semibold text-info-foreground")}>
                      {ch}
                    </span>
                  ))}
                </span>
                <span className="min-w-0 truncate text-muted-foreground text-xs [direction:rtl]">
                  <bdi>{dirName(hit.path)}</bdi>
                </span>
              </button>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

export function ReviewView({ nodeId, workspace, review }: { nodeId: string; workspace: Workspace; review: ReviewEntry | undefined }) {
  const key = wsKey(nodeId, workspace.name);
  const [busy, setBusy] = useState(false);
  const files = review?.review?.files;
  const run = async (act: () => Promise<boolean>) => {
    setBusy(true);
    await act().finally(() => setBusy(false));
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <ViewHeader title="待审阅">
        {files && files.length > 0 && (
          <>
            <ViewButton label="全部拒绝" className="hover:text-diff-deletion-foreground" onClick={() => !busy && void run(() => rejectAllReview(nodeId, workspace.name, files.length))}>
              <XIcon />
            </ViewButton>
            <ViewButton label="全部接受" className="hover:text-diff-addition-foreground" onClick={() => !busy && void run(() => acceptAllReview(nodeId, workspace.name))}>
              <CheckIcon />
            </ViewButton>
          </>
        )}
      </ViewHeader>
      {!review?.review ? (
        <div className="flex justify-center py-6">
          <Spinner />
        </div>
      ) : review.review.availability === ReviewAvailability.TOO_LARGE ? (
        <p className="px-4 text-muted-foreground text-xs">这个目录太大，无法审阅；编辑器照常可用。</p>
      ) : files!.length === 0 ? (
        <p className="px-4 text-muted-foreground text-xs">没有待审阅的改动。智能体改了文件后会列在这里。</p>
      ) : (
        <>
          <p className="flex shrink-0 items-center gap-2 px-4 pb-1 text-[12px] text-muted-foreground tabular-nums">
            {files!.length} 个文件
            <span className="font-mono text-[11px] text-diff-addition-foreground">+{review.added}</span>
            <span className="font-mono text-[11px] text-diff-deletion-foreground">−{review.removed}</span>
          </p>
          <ReviewFileList files={files!} onOpen={(path) => panes.showFile(key, path)} className="pane-scroll min-h-0 flex-1 px-2 text-[13px]" />
        </>
      )}
    </div>
  );
}

/** Source control: the changes pane's git, its actions in a row under the view's title. */
export function GitView({ scope, nodeId, workspace }: { scope: string; nodeId: string; workspace: Workspace }) {
  const [actions, setActions] = useState<HTMLElement | null>(null);
  return (
    <div className="flex h-full min-h-0 flex-col">
      <ViewHeader title="源代码管理" />
      <div ref={setActions} className="flex h-8 shrink-0 items-center gap-0.5 px-2" />
      <PanePlacementContext value={{ mode: "columns", active: true, actions }}>
        <DiffPane scope={scope} nodeId={nodeId} workspace={workspace} />
      </PanePlacementContext>
    </div>
  );
}
