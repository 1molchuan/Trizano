// Row layout follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/sidebar/SidebarThreadRow.tsx.

import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { Link, useLocation } from "@tanstack/react-router";
import { ArchiveIcon, ArchiveRestoreIcon, ChevronRightIcon, GitBranchIcon, SparklesIcon } from "lucide-react";
import {
  cloneElement,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  useSyncExternalStore,
  type ComponentProps,
  type MouseEvent,
  type ReactElement,
  type ReactNode,
} from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";
import type { Session } from "@trizano/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { STATUS, StatusDot, useSessionStatus, useTurnElapsed, type SessionStatus } from "~/components/SessionBits";
import { SessionActionItems, renameSession, requestArchive, setArchived, useSessionActions } from "~/components/session/SessionActions";
import { Button } from "~/components/ui/button";
import { ContextMenu, ContextMenuItem, ContextMenuPopup, ContextMenuTrigger } from "~/components/ui/context-menu";
import { Hint } from "~/components/ui/hint";
import { useSetting } from "~/lib/settings";
import { cn, isComposing } from "~/lib/utils";
import { visibleInterval } from "~/lib/visibility";
import { useFocusedContent } from "~/state/split";
import { sessionIdOf, useAppStore, useNode } from "~/state/store";

import { MAX_TREE_DEPTH, childPriority, type ChildStats } from "./model";

/** Where a row's icon starts at depth 0: the sidebar's row inset, under a workspace's folder icon. */
const INSET = 10;
/** One tree level: an icon and its gap, so a child's icon starts under its parent's title. */
const INDENT = 24;

/** The x of the middle of the icon of a row at depth, where the rail down its children runs. */
const railX = (depth: number) => INSET + depth * INDENT + 8;

/**
 * A session in the sidebar, one line high: the agent's mark with the status
 * as a dot on its corner, the title, and the time. Its place, branch and
 * delegation show in the hint on hover; right click for its actions (renaming
 * among them), double click the title of the one shown to rename it, hover
 * for the archive button. A row with delegated children swaps its mark for
 * the chevron on hover, in the same spot, so every icon of a level stays in
 * one column; open, its children hang under it on straight rails.
 */
export function SessionRow({
  nodeId,
  session,
  place = false,
  depth = 0,
  railEnds,
  childStats,
  childrenOpen = false,
  onToggleChildren,
}: {
  nodeId: string;
  session: Session;
  /** In a list across machines: says on a second line which machine and workspace. */
  place?: boolean;
  depth?: number;
  /** Per rail level: true when this row closes that ancestor's subtree. */
  railEnds?: readonly boolean[];
  childStats?: ChildStats;
  childrenOpen?: boolean;
  onToggleChildren?: () => void;
}) {
  const pathname = useLocation({ select: (l) => l.pathname });
  const inStage = pathname === "/" || pathname.startsWith("/s/");
  const focused = useFocusedContent();
  const id = sessionIdOf(session.name);
  const active = inStage && focused.kind === "session" && focused.nodeId === nodeId && focused.sessionName === session.name;
  const nodeOnline = useAppStore((s) => s.nodes[nodeId]?.node.state === NodeState.ONLINE);
  const awayNode = useAppStore((s) =>
    depth > 0 && session.parent?.nodeId && session.parent.nodeId !== nodeId ? s.nodes[nodeId]!.node.title : undefined,
  );
  const showTime = useSetting("sidebarShowTime");
  const showMachine = useSetting("sidebarShowMachine");
  const showWorkspace = useSetting("sidebarShowWorkspace");
  const showBranch = useSetting("sidebarShowBranch");
  const archived = session.archiveTime !== undefined;
  const rawStatus = useSessionStatus(nodeId, session);
  const status = archived ? undefined : rawStatus;
  const elapsed = useTurnElapsed(session.turnStartTime, nodeOnline && status === "working");
  const [renaming, setRenaming] = useState(false);
  const actions = useSessionActions(nodeId, session, { onRename: () => setRenaming(true) });
  const shownDepth = Math.min(depth, MAX_TREE_DEPTH);
  const kids = childStats && childStats.total > 0 ? childStats : undefined;
  const toggle = kids ? onToggleChildren : undefined;

  const link = useRef<HTMLAnchorElement>(null);
  useLayoutEffect(() => {
    if (active && !renaming) link.current!.scrollIntoView({ block: "nearest" });
  }, [active, renaming]);

  // A click opens the row at once. Double clicking renames only the row that
  // was already shown when the double click began: the first click of one on
  // another row opened it, so its second click must not rename it too.
  const shownAtClick = useRef(false);
  const noteClick = (e: MouseEvent<HTMLAnchorElement>) => {
    if (e.detail === 1) shownAtClick.current = active;
  };
  const renameShown = () => {
    if (shownAtClick.current) setRenaming(true);
  };

  if (renaming) {
    return (
      <li className="flex h-8 list-none items-center pe-2" style={{ paddingInlineStart: `${INSET + shownDepth * INDENT + 20}px` }}>
        <RenameInput
          title={session.title}
          onDone={(title) => {
            setRenaming(false);
            renameSession(nodeId, session, title);
          }}
        />
      </li>
    );
  }

  const childDot = !childrenOpen && kids ? childPriority(kids) : undefined;
  // A label describes the session itself. Its dot can still report a hidden child.
  const label = nodeOnline && status && SAID.has(status) ? status : undefined;
  const ownDot = label ? undefined : status;
  const dot = nodeOnline
    ? childDot === "completed" && (ownDot === "working" || ownDot === "parentHandling")
      ? ownDot
      : childDot ?? ownDot
    : undefined;
  const quiet = nodeOnline && !archived && !status && !active;
  const titleTone = !nodeOnline || archived
    ? "text-sidebar-muted-foreground"
    : label || status === "completed"
      ? "font-medium text-sidebar-foreground"
      : quiet
        ? "text-sidebar-muted-foreground"
        : "text-sidebar-foreground";
  const tail = archived ? (
    <span className="text-sidebar-muted-foreground text-xs">已归档</span>
  ) : label ? (
    <span className={cn("font-medium text-xs", STATUS[label].text)}>{STATUS[label].label}</span>
  ) : nodeOnline && status === "working" ? (
    <span className="text-sidebar-muted-foreground text-xs tabular-nums">{elapsed}</span>
  ) : showTime ? (
    <Ago time={session.updateTime} />
  ) : null;
  const subMachine = place || showMachine;
  const subWorkspace = place || showWorkspace;
  const subBranch = showBranch && session.worktreeBranch !== "";

  return (
    <ContextMenu>
      <ContextMenuTrigger
        render={
          <Row
            link={<Link ref={link} to="/s/$node/$session" params={{ node: nodeId, session: id }} onClick={noteClick} />}
            hint={<SessionHint nodeId={nodeId} session={session} status={status} elapsed={elapsed} childStats={childStats} />}
            active={active}
            dimmed={!nodeOnline || archived}
            draggable
            onDragStart={(e) => {
              e.dataTransfer.setData(
                "application/x-trizano-session",
                JSON.stringify({ nodeId, sessionName: session.name, title: session.title }),
              );
              e.dataTransfer.setData("text/plain", session.title);
              e.dataTransfer.effectAllowed = "copy";
            }}
            depth={shownDepth}
            railEnds={railEnds}
            railDown={childrenOpen && toggle !== undefined && depth < MAX_TREE_DEPTH}
            icon={
              <span
                className={cn(
                  "relative flex size-4 shrink-0 items-center justify-center transition-opacity",
                  quiet && "opacity-55",
                  toggle
                    ? "group-has-focus-visible/row:opacity-0 group-hover/row:opacity-0 pointer-coarse:opacity-0"
                    : quiet && "group-hover/row:opacity-100",
                )}
              >
                <AgentIcon agent={session.agent} className={depth > 0 ? "size-3.5" : undefined} />
                {dot && <StatusDot status={dot} className="absolute -right-0.5 -bottom-0.5 ring-2 ring-sidebar" />}
              </span>
            }
            toggle={toggle && <ChildrenToggle open={childrenOpen} onToggle={toggle} />}
            title={session.title}
            titleClass={titleTone}
            titleGenerating={nodeOnline && !archived && session.titleGenerating}
            subtitle={
              subMachine || subWorkspace || subBranch ? (
                <Subtitle
                  nodeId={nodeId}
                  session={session}
                  showMachine={subMachine}
                  showWorkspace={subWorkspace}
                  showBranch={subBranch}
                />
              ) : undefined
            }
            onTitleDoubleClick={renameShown}
            meta={
              <>
                {awayNode && <span className="text-[11px] text-sidebar-muted-foreground/80">@{awayNode}</span>}
                {kids && (
                  <span
                    className={cn(
                      "text-[10px] leading-4 tabular-nums",
                      childrenOpen
                        ? "px-0.5 text-sidebar-muted-foreground/70"
                        : kids.waiting + kids.failed > 0
                          ? cn("rounded bg-amber-500/18 px-1 dark:bg-amber-300/18", STATUS.waiting.text)
                          : "rounded bg-sidebar-accent/70 px-1 text-sidebar-muted-foreground",
                    )}
                  >
                    {kids.total}
                  </span>
                )}
                {tail}
              </>
            }
            action={
              archived ? (
                <RestoreButton onRestore={() => void setArchived(nodeId, session, false)} />
              ) : (
                <ArchiveButton onArchive={() => void setArchived(nodeId, session, true)} />
              )
            }
          />
        }
      />
      {/* Focus stays where the menu leaves it, on the rename field. */}
      <ContextMenuPopup className="w-66" finalFocus={false}>
        {!archived && <ArchiveOnly nodeId={nodeId} session={session} />}
        <SessionActionItems actions={actions} />
      </ContextMenuPopup>
    </ContextMenu>
  );
}

/** States a person has to act on, said in words at the end of the row. */
const SAID = new Set<SessionStatus>(["waiting", "approval", "question", "plan", "failed"]);

/**
 * Shows or hides a row's children. It lies over the row's mark, seen while
 * the row is hovered or focused, and always on touch screens, which have no
 * hover; a sibling of the row's link, which must not hold a button.
 */
function ChildrenToggle({ open, onToggle }: { open: boolean; onToggle: () => void }) {
  return (
    <button
      type="button"
      aria-label={open ? "折叠子会话" : "展开子会话"}
      aria-expanded={open}
      onClick={onToggle}
      className="flex size-4 cursor-pointer items-center justify-center rounded text-sidebar-muted-foreground opacity-0 outline-none transition-opacity after:absolute hover:text-sidebar-foreground focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ring group-has-focus-visible/row:opacity-100 group-hover/row:opacity-100 pointer-coarse:opacity-100 pointer-coarse:after:-inset-2"
    >
      <ChevronRightIcon className={cn("size-3.5 transition-transform", open && "rotate-90")} />
    </button>
  );
}

/** What a row keeps off its line: its state, place, branch, and where it sits in a delegation. */
function SessionHint({
  nodeId,
  session,
  status,
  elapsed,
  childStats,
}: {
  nodeId: string;
  session: Session;
  status: SessionStatus | undefined;
  elapsed: string | undefined;
  childStats?: ChildStats;
}) {
  const node = useNode(nodeId)!;
  const parentTitle = useAppStore((s) => {
    if (!session.parent?.session) return undefined;
    return s.nodes[session.parent.nodeId || nodeId]?.sessions[session.parent.session]?.title;
  });
  return (
    <span className="flex flex-col gap-0.5">
      <span className="font-medium">{session.title}</span>
      {status && (
        <span className={STATUS[status].text}>
          {STATUS[status].label}
          {elapsed && ` ${elapsed}`}
        </span>
      )}
      <span className="text-muted-foreground">
        {node.node.title} / {node.workspaces[session.workspace]?.title ?? session.workspace}
      </span>
      {session.worktreeBranch && <span className="text-muted-foreground">分支 {session.worktreeBranch}</span>}
      {parentTitle && <span className="text-muted-foreground">主代理：{parentTitle}</span>}
      {childStats && childStats.total > 0 && (
        <span className="text-muted-foreground">
          {childStats.total} 个子会话
          {childStats.waiting > 0 && ` · ${childStats.waiting} 个待处理`}
          {childStats.failed > 0 && ` · ${childStats.failed} 个失败`}
          {childStats.unread > 0 && ` · ${childStats.unread} 个未读`}
          {childStats.running > 0 && ` · ${childStats.running} 个运行中`}
        </span>
      )}
    </span>
  );
}

function Subtitle({
  nodeId,
  session,
  showMachine,
  showWorkspace,
  showBranch,
}: {
  nodeId: string;
  session: Session;
  showMachine: boolean;
  showWorkspace: boolean;
  showBranch: boolean;
}) {
  const node = useNode(nodeId)!;
  const where = [showMachine && node.node.title, showWorkspace && (node.workspaces[session.workspace]?.title ?? session.workspace)]
    .filter(Boolean)
    .join(" / ");
  return (
    <span className="flex items-center gap-1 overflow-hidden whitespace-nowrap text-sidebar-muted-foreground text-xs">
      {where && <span className="truncate">{where}</span>}
      {where && showBranch && (
        <span aria-hidden className="shrink-0">
          ·
        </span>
      )}
      {showBranch && (
        <>
          <GitBranchIcon className="size-3 shrink-0" aria-hidden />
          <span className="truncate">{session.worktreeBranch}</span>
        </>
      )}
    </span>
  );
}

function Rails({ depth, railEnds }: { depth: number; railEnds?: readonly boolean[] }) {
  return (
    <>
      {Array.from({ length: depth }, (_, level) => (
        <span
          key={level}
          aria-hidden
          className={cn(
            "pointer-events-none absolute top-0 w-px bg-sidebar-foreground/20 transition-colors group-hover/tree:bg-sidebar-foreground/45",
            railEnds?.[level] ? "bottom-1.5" : "bottom-0",
          )}
          style={{ left: railX(level) - 0.5 }}
        />
      ))}
    </>
  );
}

export function ChildPage({ railEnds, hidden, onClick }: { railEnds: boolean[]; hidden: number; onClick: () => void }) {
  const depth = Math.min(railEnds.length, MAX_TREE_DEPTH);
  return (
    <li className="relative list-none">
      <Rails depth={depth} railEnds={railEnds} />
      <button
        type="button"
        onClick={onClick}
        style={{ paddingInlineStart: INSET + (depth + 1) * INDENT }}
        className="flex h-8 w-full cursor-pointer items-center rounded-lg text-[13px] text-sidebar-muted-foreground/80 outline-none transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
      >
        {hidden ? `还有 ${hidden} 个子会话` : "收起"}
        {hidden > 0 && <ChevronRightIcon className="size-3" />}
      </button>
    </li>
  );
}

function Row({
  link,
  hint,
  active,
  dimmed,
  depth = 0,
  railEnds,
  railDown = false,
  icon,
  toggle,
  title,
  titleClass,
  titleGenerating = false,
  subtitle,
  onTitleDoubleClick,
  meta,
  action,
  className,
  ...props
}: {
  link: ReactElement<{ className?: string; style?: React.CSSProperties; children?: ReactNode }>;
  hint: ReactNode;
  active: boolean;
  dimmed: boolean;
  depth?: number;
  railEnds?: readonly boolean[];
  /** Open with children: the rail starts under this row's icon. */
  railDown?: boolean;
  icon: ReactNode;
  /** Laid over the icon. */
  toggle?: ReactNode;
  title: string;
  titleClass?: string;
  titleGenerating?: boolean;
  subtitle?: ReactNode;
  onTitleDoubleClick?: () => void;
  meta: ReactNode;
  /** Shown over meta while the row is hovered. */
  action?: ReactNode;
} & Omit<ComponentProps<"li">, "prefix">) {
  const linkClass = cn(
    "relative flex items-center gap-2 rounded-lg pe-2 outline-none transition-colors hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
    depth > 0 ? "text-[12.5px]" : "text-[13px]",
    subtitle ? "min-h-10 py-1" : "h-8",
    active && "bg-sidebar-selected hover:bg-sidebar-selected",
    dimmed && "opacity-55",
  );
  return (
    <li
      className={cn(
        "group/row relative list-none [content-visibility:auto]",
        subtitle ? "[contain-intrinsic-size:auto_2.5rem]" : "[contain-intrinsic-size:auto_2rem]",
        className,
      )}
      {...props}
    >
      <Rails depth={depth} railEnds={railEnds} />
      {railDown && (
        <span
          aria-hidden
          className="pointer-events-none absolute bottom-0 w-px bg-sidebar-foreground/20 transition-colors group-hover/tree:bg-sidebar-foreground/45"
          style={{ left: railX(depth) - 0.5, top: "calc(50% + 10px)" }}
        />
      )}
      <Hint label={hint} side="right">
        {cloneElement(
          link,
          { className: linkClass, style: { paddingInlineStart: `${INSET + depth * INDENT}px` } },
          icon,
          <span className="min-w-0 flex-1" onDoubleClick={onTitleDoubleClick}>
            <span className={cn("flex items-center gap-1 truncate", titleClass, titleGenerating && "animate-pulse opacity-80")}>
              {titleGenerating && <SparklesIcon className="size-3 shrink-0 text-primary" aria-hidden />}
              <span className="truncate">{title}</span>
            </span>
            {subtitle}
          </span>,
          <span
            className={cn(
              "flex shrink-0 items-center gap-1.5",
              action && "group-has-focus-visible/row:invisible group-hover/row:invisible group-has-data-confirming/row:invisible",
            )}
          >
            {meta}
          </span>,
        )}
      </Hint>
      {toggle && (
        <span className="absolute top-1/2 -translate-y-1/2" style={{ left: INSET + depth * INDENT }}>
          {toggle}
        </span>
      )}
      {action && (
        // Hidden, it takes no taps: on touch screens rows archive from the long-press menu.
        <span className="pointer-events-none absolute inset-y-0 right-1.5 flex items-center opacity-0 group-hover/row:pointer-events-auto group-has-focus-visible/row:pointer-events-auto group-has-focus-visible/row:opacity-100 group-hover/row:opacity-100 has-data-confirming:pointer-events-auto has-data-confirming:opacity-100">
          {action}
        </span>
      )}
    </li>
  );
}

function RestoreButton({ onRestore }: { onRestore: () => void }) {
  return (
    <Hint label="取回">
      <Button
        variant="ghost"
        size="icon-xs"
        className="text-sidebar-muted-foreground hover:text-sidebar-foreground"
        aria-label="取回"
        onClick={onRestore}
      >
        <ArchiveRestoreIcon className="size-3.5" />
      </Button>
    </Hint>
  );
}

const CONFIRM_MS = 3_000;

/** Archives on click; with confirmArchive on, the first click asks and a second within 3 s archives. */
function ArchiveButton({ onArchive }: { onArchive: () => void }) {
  const confirmFirst = useSetting("confirmArchive");
  const [confirming, setConfirming] = useState(false);
  useEffect(() => {
    if (!confirming) return;
    const timer = setTimeout(() => setConfirming(false), CONFIRM_MS);
    return () => clearTimeout(timer);
  }, [confirming]);

  if (confirming) {
    return (
      <Button data-confirming variant="ghost" size="xs" className="bg-sidebar text-destructive-foreground hover:bg-sidebar-accent" onClick={onArchive}>
        确认归档
      </Button>
    );
  }
  return (
    <Hint label="归档">
      <Button
        variant="ghost"
        size="icon-xs"
        className="text-sidebar-muted-foreground hover:text-sidebar-foreground"
        aria-label="归档"
        onClick={() => (confirmFirst ? setConfirming(true) : onArchive())}
      >
        <ArchiveIcon className="size-3.5" />
      </Button>
    </Hint>
  );
}

function RenameInput({ title, onDone }: { title: string; onDone: (title: string) => void }) {
  return (
    <input
      autoFocus
      aria-label="会话标题"
      defaultValue={title}
      onFocus={(e) => e.currentTarget.select()}
      onBlur={(e) => onDone(e.currentTarget.value.trim())}
      onKeyDown={(e) => {
        if (isComposing(e.nativeEvent) || (e.key !== "Enter" && e.key !== "Escape")) return;
        if (e.key === "Escape") {
          // Esc ends the rename only, not the phone's sidebar sheet around it.
          e.stopPropagation();
          e.currentTarget.value = title;
        }
        e.currentTarget.blur();
      }}
      className="h-7 min-w-0 flex-1 rounded-md bg-sidebar px-2 text-sidebar-foreground text-sm outline-none ring-1 ring-ring/50 ring-inset focus:ring-ring"
    />
  );
}

export function Ago({ time }: { time: Timestamp | undefined }) {
  const now = useMinute();
  if (!time) return null;
  return <span className="text-muted-foreground text-xs tabular-nums">{ago(now - Number(time.seconds) * 1000)}</span>;
}

function ago(ms: number): string {
  const minutes = Math.floor(ms / 60_000);
  if (minutes < 1) return "刚刚";
  if (minutes < 60) return `${minutes}分`;
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return `${hours}时`;
  return `${Math.floor(hours / 24)}天`;
}

// One clock for every row, ticking each minute while any row shows a time.
const clock = new Set<() => void>();
let minute = Date.now();
let stopClock: (() => void) | undefined;

function subscribeMinute(listener: () => void) {
  clock.add(listener);
  if (!stopClock) {
    minute = Date.now();
    stopClock = visibleInterval(() => {
      minute = Date.now();
      for (const l of clock) l();
    }, 60_000);
  }
  return () => {
    clock.delete(listener);
    if (clock.size > 0) return;
    stopClock?.();
    stopClock = undefined;
  };
}

function useMinute(): number {
  return useSyncExternalStore(subscribeMinute, () => minute);
}

// Read the complete tree only when the context menu is mounted.
function ArchiveOnly({ nodeId, session }: { nodeId: string; session: Session }) {
  const hasChildren = useAppStore(({ nodes }) => Object.entries(nodes).some(([id, node]) =>
    Object.values(node.sessions).some((s) => !s.archiveTime && s.parent?.session === session.name && (s.parent.nodeId || id) === nodeId),
  ));
  return hasChildren ? (
    <ContextMenuItem onClick={() => void requestArchive(nodeId, session, true)}>
      <ArchiveIcon />只归档这个会话（子会话留着）
    </ContextMenuItem>
  ) : null;
}
