// The IDE window on a project, laid out as VS Code's workbench (docs/ide.md
// §16.2): the activity bar and the primary sidebar on one side, the agent's
// chat on the other, the editor between them over the terminal panel, and
// the status bar below it all.

import { useNavigate } from "@tanstack/react-router";
import {
  ArrowLeftRightIcon,
  BlocksIcon,
  CircleDotIcon,
  EllipsisIcon,
  FilesIcon,
  GitBranchIcon,
  PanelBottomIcon,
  PanelLeftIcon,
  PanelRightIcon,
  SearchIcon,
  Settings2Icon,
  XIcon,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { NodeState } from "@molchuan/proto/hub/v1/node";
import type { Item } from "@molchuan/proto/node/v1/item";
import { SessionState, type Session } from "@molchuan/proto/node/v1/session";
import type { Workspace } from "@molchuan/proto/node/v1/workspace";

import { EditorArea } from "~/components/ide/EditorArea";
import { ExtensionsView } from "~/components/ide/ExtensionsView";
import { IdeAgentPanel } from "~/components/ide/IdeAgentPanel";
import { StatusBar, TitleBar } from "~/components/ide/WindowBars";
import { ideLayout, useIdeLayout, type IdeLayout, type IdeView } from "~/components/ide/layout";
import { ideLink, type IdePlace } from "~/components/ide/route";
import { ScmView } from "~/components/ide/ScmView";
import { ExplorerView, ReviewView, SearchView } from "~/components/ide/views";
import { latestFileChange, useEditingPath, useRefreshes } from "~/components/panes/files/FileEditor";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { TerminalsPane } from "~/components/panes/terminal/TerminalsPane";
import { PanePlacementContext } from "~/components/panes/PaneFrame";
import { useOpenSettings } from "~/components/settings/navigation";
import { Hint } from "~/components/ui/hint";
import { Menu, MenuCheckboxItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { useGitStatus } from "~/lib/git";
import { keysOf, useCommand, keysLabel } from "~/lib/keybindings";
import { openIn, useCanOpenIn } from "~/lib/openIn";
import { getSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { panes, useDiffJump, useFiles, usePendingTerminalCommand, wsKey } from "~/state/panes";
import { useReview } from "~/state/review";
import { timelineKey, useAppStore, useNode, useSession, useTimeline } from "~/state/store";
import { openTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

const SIDEBAR = { min: 170, max: 640 };
const AUX = { min: 300, max: 900 };
const PANEL_MIN = 100;

const VIEWS: { view: IdeView; title: string; icon: LucideIcon; keys?: string }[] = [
  { view: "files", title: "资源管理器", icon: FilesIcon, keys: keysOf("pane.files") },
  { view: "search", title: "搜索", icon: SearchIcon },
  { view: "review", title: "待审阅", icon: CircleDotIcon },
  { view: "git", title: "源代码管理", icon: GitBranchIcon, keys: keysOf("pane.diff") },
  { view: "extensions", title: "扩展", icon: BlocksIcon },
];

export function Workbench({ place, workspace, picker }: { place: IdePlace; workspace: Workspace; picker: ReactNode }) {
  const { nodeId } = place;
  const key = wsKey(nodeId, workspace.name);
  const navigate = useNavigate();
  const node = useNode(nodeId)!;
  const layout = useIdeLayout();
  const session = useSession(nodeId, place.session ?? "");
  // The chat the panel shows: quotes and notes go to it, its agent is followed. The panes need a scope even with none.
  const scope = place.session && timelineKey(nodeId, place.session);
  const paneScope = scope ?? `ide:${key}`;
  const review = useReview(nodeId, workspace.name);
  const git = useGitStatus(nodeId, workspace.name).status;
  const active = useFiles(key).active;
  const [cursor, setCursor] = useState<{ path: string; line: number; column: number }>();
  const canOpenIn = useCanOpenIn();
  const openSettings = useOpenSettings();
  useEffect(() => panes.showIde(key, scope), [key, scope]);
  // The chat's "在终端运行" and its notes on diff lines come here, to the terminal panel and source control.
  const pendingCommand = usePendingTerminalCommand(key);
  useEffect(() => {
    if (pendingCommand) ideLayout.set({ panel: true });
  }, [pendingCommand]);
  const diffJump = useDiffJump((s) => s[key]);
  useEffect(() => {
    if (diffJump) ideLayout.set({ view: "git", sidebar: true });
  }, [diffJump]);
  useRefreshes(nodeId, workspace.name, key);
  const items = useTimeline(nodeId, place.session ?? "")?.items;
  useFollow(place, workspace, items);
  const running = session?.state === SessionState.RUNNING;
  const editingPath = useEditingPath(items, workspace, session?.worktreePath ?? "", running);

  useCommand("sidebar.toggle", () => ideLayout.toggle("sidebar"));
  useCommand("pane.terminal", () => ideLayout.toggle("panel"));
  useCommand("pane.toggleArea", () => ideLayout.toggle("aux"));
  useCommand("pane.files", () => ideLayout.set({ view: "files", sidebar: true }));
  useCommand("pane.diff", () => ideLayout.set({ view: "git", sidebar: true }));
  useCommand("editor.open", () => openIn(getSetting("editor"), node.node, workspace.path, { directory: true }), canOpenIn);

  // Once shown, the terminals stay mounted while the panel is folded, as their connections do.
  const [panelMounted, setPanelMounted] = useState(layout.panel);
  if (layout.panel && !panelMounted) setPanelMounted(true);

  const sidebarRef = useRef<HTMLDivElement>(null);
  const auxRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLDivElement>(null);
  const bodyRef = useRef<HTMLDivElement>(null);
  // Dragged right or down is positive; a sidebar on the right grows when dragged left.
  const clamp = (v: number, min: number, max: number) => Math.round(Math.max(min, Math.min(max, v)));
  const sidebarAt = (offset: number) => clamp(layout.sidebarWidth + (layout.swapped ? -offset : offset), SIDEBAR.min, SIDEBAR.max);
  const auxAt = (offset: number) => clamp(layout.auxWidth + (layout.swapped ? offset : -offset), AUX.min, AUX.max);
  const panelAt = (offset: number) => clamp(layout.panelHeight - offset, PANEL_MIN, bodyRef.current!.clientHeight * 0.75);

  const layoutButton = (label: string, Icon: LucideIcon, on: boolean, run: () => void, keys?: string) => (
    <Hint label={keys ? `${label} · ${keysLabel(keys)}` : label} side="bottom">
      <button
        type="button"
        aria-label={label}
        aria-pressed={on}
        onClick={run}
        className="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring aria-pressed:text-foreground [&_svg]:size-4"
      >
        <Icon />
      </button>
    </Hint>
  );
  const [PrimaryIcon, AuxIcon] = layout.swapped ? [PanelRightIcon, PanelLeftIcon] : [PanelLeftIcon, PanelRightIcon];

  return (
    <>
      <TitleBar
        place={place}
        actions={
          <>
            {layoutButton("主侧栏", PrimaryIcon, layout.sidebar, () => ideLayout.toggle("sidebar"), keysOf("sidebar.toggle"))}
            {layoutButton("终端面板", PanelBottomIcon, layout.panel, () => ideLayout.toggle("panel"), keysOf("pane.terminal"))}
            {layoutButton("智能体对话", AuxIcon, layout.aux, () => ideLayout.toggle("aux"), keysOf("pane.toggleArea"))}
            <Menu>
              <MenuTrigger
                aria-label="布局选项"
                className="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground outline-none hover:bg-accent hover:text-foreground data-popup-open:bg-accent [&_svg]:size-4"
              >
                <EllipsisIcon />
              </MenuTrigger>
              <MenuPopup align="end" className="w-60">
                <MenuCheckboxItem variant="switch" checked={layout.swapped} onCheckedChange={(swapped) => ideLayout.set({ swapped })}>
                  <span className="flex items-center gap-2">
                    <ArrowLeftRightIcon className="-mx-0.5 size-4 opacity-80" />
                    对话在左、文件在右
                  </span>
                </MenuCheckboxItem>
              </MenuPopup>
            </Menu>
          </>
        }
      >
        {picker}
      </TitleBar>
      <div className={cn("flex min-h-0 flex-1", layout.swapped && "flex-row-reverse")}>
        <ActivityBar layout={layout} reviewFiles={review?.files ?? 0} gitFiles={git?.files.length ?? 0} onSettings={() => openSettings("general")} />
        {layout.sidebar && (
          <>
            <div ref={sidebarRef} className="flex min-w-0 shrink-0 flex-col bg-sidebar" style={{ width: layout.sidebarWidth }}>
              {layout.view === "files" && <ExplorerView nodeId={nodeId} workspace={workspace} active={active} />}
              {layout.view === "search" && <SearchView nodeId={nodeId} workspace={workspace} />}
              {layout.view === "review" && <ReviewView nodeId={nodeId} workspace={workspace} review={review} />}
              {layout.view === "git" && <ScmView nodeId={nodeId} workspace={workspace} />}
              {layout.view === "extensions" && <ExtensionsView scope={paneScope} nodeId={nodeId} workspace={workspace} active={active} />}
            </div>
            <ResizeHandle
              orientation="vertical"
              label="调整主侧栏宽度"
              onDrag={(offset) => (sidebarRef.current!.style.width = `${sidebarAt(offset)}px`)}
              onCommit={(offset) => ideLayout.set({ sidebarWidth: sidebarAt(offset) })}
            />
          </>
        )}
        <div ref={bodyRef} className="flex min-w-0 flex-1 flex-col">
          <EditorArea
            nodeId={nodeId}
            workspace={workspace}
            scope={scope}
            worktreePath={session?.worktreePath ?? ""}
            review={review}
            editingPath={editingPath}
            onCursor={setCursor}
          />
          {panelMounted && (
            <div className={cn("flex shrink-0 flex-col", !layout.panel && "hidden")}>
              <ResizeHandle
                orientation="horizontal"
                label="调整终端面板高度"
                onDrag={(offset) => (panelRef.current!.style.height = `${panelAt(offset)}px`)}
                onCommit={(offset) => ideLayout.set({ panelHeight: panelAt(offset) })}
              />
              <div ref={panelRef} className="flex min-h-0 flex-col" style={{ height: layout.panelHeight }}>
                <TerminalPanel scope={paneScope} nodeId={nodeId} workspace={workspace} session={session} />
              </div>
            </div>
          )}
        </div>
        {layout.aux && (
          <ResizeHandle
            orientation="vertical"
            label="调整对话宽度"
            onDrag={(offset) => (auxRef.current!.style.width = `${auxAt(offset)}px`)}
            onCommit={(offset) => ideLayout.set({ auxWidth: auxAt(offset) })}
          />
        )}
        <aside
          ref={auxRef}
          aria-label="智能体对话"
          className={cn("flex min-w-0 shrink-0 flex-col bg-background", !layout.aux && "hidden")}
          style={{ width: layout.auxWidth }}
        >
          <IdeAgentPanel
            nodeId={nodeId}
            workspace={workspace.name}
            session={place.session}
            onSession={(s) => void navigate({ ...ideLink(nodeId, workspace.name, s), replace: true })}
          />
        </aside>
      </div>
      <StatusBar>
        <span className="flex items-center gap-1.5 px-1.5" title={node.node.transport}>
          <span className={cn("size-1.5 rounded-full", node.node.state === NodeState.ONLINE ? "bg-success" : "bg-muted-foreground/50")} />
          {node.node.title}
        </span>
        {git?.repository && git.branch && (
          <span className="flex items-center gap-1 px-1.5">
            <GitBranchIcon className="size-3" />
            {git.branch}
          </span>
        )}
        {review !== undefined && review.files > 0 && (
          <button
            type="button"
            onClick={() => ideLayout.set({ view: "review", sidebar: true })}
            className="flex h-full cursor-pointer items-center gap-1 px-1.5 hover:bg-accent hover:text-foreground"
          >
            <CircleDotIcon className="size-3" />
            {review.files} 个文件待审阅
          </button>
        )}
        {running && (
          <span className="flex items-center gap-1.5 px-1.5">
            <span className="size-1.5 rounded-full bg-clay status-pulse" />
            智能体正在工作
          </span>
        )}
        <span className="flex-1" />
        {cursor && cursor.path === active && (
          <span className="px-1.5 tabular-nums">
            行 {cursor.line}，列 {cursor.column}
          </span>
        )}
      </StatusBar>
    </>
  );
}

/** Goes to each file the agent of the panel's session changes, unless following is paused; not to what it changed before. */
function useFollow(place: IdePlace, workspace: Workspace, items: Item[] | undefined) {
  const key = wsKey(place.nodeId, workspace.name);
  const live = useAppStore((s) => s.stream === "live");
  const session = useSession(place.nodeId, place.session ?? "");
  // Followed even when it lands with the turn's end, as a quick agent's edits do.
  const latest = useMemo(
    () => (session ? latestFileChange(items, workspace, session.worktreePath, false) : null),
    [items, workspace, session],
  );
  const seen = useRef<{ of: string; key: string | null }>(undefined);
  useEffect(() => {
    if (live && place.session) void attempt("无法打开会话", () => openTimeline(place.nodeId, place.session!));
  }, [live, place.nodeId, place.session]);
  useEffect(() => {
    if (!place.session || !items) return;
    const now = latest?.key ?? null;
    if (seen.current?.of !== place.session) {
      seen.current = { of: place.session, key: now };
      return;
    }
    if (now === seen.current.key) return;
    seen.current.key = now;
    if (latest) panes.followFile(timelineKey(place.nodeId, place.session), key, latest.path);
  }, [key, place.session, items, latest]);
}

function ActivityBar(p: { layout: IdeLayout; reviewFiles: number; gitFiles: number; onSettings: () => void }) {
  const badge = (view: IdeView) => (view === "review" ? p.reviewFiles : view === "git" ? p.gitFiles : 0);
  return (
    <nav
      aria-label="活动栏"
      className={cn("flex w-11 shrink-0 flex-col items-center gap-0.5 border-divider bg-sidebar py-1", p.layout.swapped ? "border-s" : "border-e")}
    >
      {VIEWS.map(({ view, title, icon: Icon, keys }) => {
        const on = p.layout.sidebar && p.layout.view === view;
        const count = badge(view);
        return (
          <Hint key={view} label={keys ? `${title} · ${keysLabel(keys)}` : title} side={p.layout.swapped ? "left" : "right"}>
            <button
              type="button"
              aria-label={title}
              aria-pressed={on}
              onClick={() => ideLayout.showView(view)}
              className={cn(
                "relative flex size-11 cursor-pointer items-center justify-center text-muted-foreground outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [&_svg]:size-[22px]",
                on && "text-foreground",
              )}
            >
              {on && <span className={cn("absolute inset-y-1.5 w-0.5 rounded-full bg-foreground", p.layout.swapped ? "end-0" : "start-0")} />}
              <Icon strokeWidth={1.5} />
              {count > 0 && (
                <span className="absolute end-1.5 bottom-1.5 flex h-3.5 min-w-3.5 items-center justify-center rounded-full bg-info px-1 font-semibold text-[9px] text-white tabular-nums">
                  {count > 99 ? "99+" : count}
                </span>
              )}
            </button>
          </Hint>
        );
      })}
      <div className="flex-1" />
      <Hint label="设置" side={p.layout.swapped ? "left" : "right"}>
        <button
          type="button"
          aria-label="设置"
          onClick={p.onSettings}
          className="flex size-11 cursor-pointer items-center justify-center text-muted-foreground outline-none hover:text-foreground [&_svg]:size-[22px]"
        >
          <Settings2Icon strokeWidth={1.5} />
        </button>
      </Hint>
    </nav>
  );
}

/** The bottom panel: the workspace's terminals, their actions in the panel's title row. */
function TerminalPanel(p: { scope: string; nodeId: string; workspace: Workspace; session: Session | undefined }) {
  const [actions, setActions] = useState<HTMLElement | null>(null);
  return (
    <section aria-label="终端面板" className="flex min-h-0 flex-1 flex-col bg-background">
      <div className="flex h-8 shrink-0 items-center gap-2 ps-3 pe-1.5">
        <span className="border-foreground border-b py-1 font-medium text-[11px] uppercase tracking-wider">终端</span>
        <div className="flex-1" />
        <div ref={setActions} className="flex items-center gap-0.5" />
        <Hint label="收起面板" side="top">
          <button
            type="button"
            aria-label="收起面板"
            onClick={() => ideLayout.set({ panel: false })}
            className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-subtle outline-none hover:bg-accent hover:text-foreground [&_svg]:size-4"
          >
            <XIcon />
          </button>
        </Hint>
      </div>
      <PanePlacementContext value={{ mode: "columns", active: true, actions }}>
        <TerminalsPane scope={p.scope} nodeId={p.nodeId} workspace={p.workspace} session={p.session} />
      </PanePlacementContext>
    </section>
  );
}
