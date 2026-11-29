// Row layout follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/sidebar/SidebarThreadRow.tsx.

import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { Link, useParams } from "@tanstack/react-router";
import { ArchiveIcon, SquareTerminalIcon } from "lucide-react";
import {
  cloneElement,
  useEffect,
  useState,
  useSyncExternalStore,
  type ComponentProps,
  type ReactElement,
  type ReactNode,
} from "react";

import type { Session } from "@molchuan/proto/node/v1/session";
import type { Terminal } from "@molchuan/proto/node/v1/terminal";

import { AgentIcon } from "~/components/AgentIcon";
import { StatusPill, useSessionStatus } from "~/components/SessionBits";
import { SessionActionItems, renameSession, setArchived, useSessionActions } from "~/components/session/SessionActions";
import { Button } from "~/components/ui/button";
import { ContextMenu, ContextMenuPopup, ContextMenuTrigger } from "~/components/ui/context-menu";
import { Hint } from "~/components/ui/hint";
import { useSetting } from "~/lib/settings";
import { cn, isComposing } from "~/lib/utils";
import { sessionIdOf, useNode } from "~/state/store";

/**
 * A session in the sidebar: right click for its actions, double click its
 * title to rename it, hover for the archive button. place adds the machine
 * and workspace under the title, for the shelves that mix them.
 */
export function SessionRow({ nodeId, session, place = false }: { nodeId: string; session: Session; place?: boolean }) {
  const params = useParams({ strict: false });
  const id = sessionIdOf(session.name);
  const status = useSessionStatus(nodeId, session);
  const [renaming, setRenaming] = useState(false);
  const actions = useSessionActions(nodeId, session, { onRename: () => setRenaming(true) });

  if (renaming) {
    return (
      <li className={cn("flex list-none items-center pe-2", place ? "h-11 ps-2.5" : "h-9 ps-9")}>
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
  return (
    <ContextMenu>
      <ContextMenuTrigger
        render={
          <Row
            link={<Link to="/s/$node/$session" params={{ node: nodeId, session: id }} />}
            active={params.node === nodeId && params.session === id}
            icon={<AgentIcon agent={session.agent} className={cn(!status && "opacity-60")} />}
            title={session.title}
            subtitle={place ? <Place nodeId={nodeId} session={session} /> : undefined}
            onTitleDoubleClick={() => setRenaming(true)}
            meta={status ? <StatusPill status={status} /> : <Ago time={session.updateTime} />}
            action={<ArchiveButton onArchive={() => void setArchived(nodeId, session, true)} />}
          />
        }
      />
      {/* Focus stays where the menu leaves it, on the rename field. */}
      <ContextMenuPopup className="w-52" finalFocus={false}>
        <SessionActionItems actions={actions} />
      </ContextMenuPopup>
    </ContextMenu>
  );
}

/** An agent's own CLI running in a terminal of the workspace. */
export function TerminalRow({ nodeId, terminal }: { nodeId: string; terminal: Terminal }) {
  const params = useParams({ strict: false });
  const id = terminal.name.slice("terminals/".length);
  return (
    <Row
      link={<Link to="/t/$node/$terminal" params={{ node: nodeId, terminal: id }} />}
      active={params.node === nodeId && params.terminal === id}
      icon={<AgentIcon agent={terminal.agent} />}
      title={terminal.title}
      meta={<SquareTerminalIcon className="size-3.5 shrink-0 text-muted-foreground" aria-label="原生界面" />}
    />
  );
}

function Place({ nodeId, session }: { nodeId: string; session: Session }) {
  const node = useNode(nodeId)!;
  return (
    <span className="block truncate text-muted-foreground text-xs">
      {node.node.title} / {node.workspaces[session.workspace]?.title ?? session.workspace}
    </span>
  );
}

function Row({
  link,
  active,
  icon,
  title,
  subtitle,
  onTitleDoubleClick,
  meta,
  action,
  className,
  ...props
}: {
  link: ReactElement<{ className?: string; children?: ReactNode }>;
  active: boolean;
  icon: ReactNode;
  title: string;
  subtitle?: ReactNode;
  onTitleDoubleClick?: () => void;
  meta: ReactNode;
  /** Shown over meta while the row is hovered. */
  action?: ReactNode;
} & ComponentProps<"li">) {
  const linkClass = cn(
    "flex items-center gap-2.5 rounded-md pe-2 text-sm outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
    subtitle ? "h-11 ps-2.5" : "h-9 ps-9",
    active
      ? "bg-sidebar-selected text-sidebar-foreground not-dark:ring-1 not-dark:ring-sidebar-border/70 not-dark:ring-inset hover:bg-sidebar-selected"
      : "text-sidebar-foreground/90",
  );
  return (
    <li
      className={cn(
        "group/row relative list-none [content-visibility:auto]",
        subtitle ? "[contain-intrinsic-size:auto_2.75rem]" : "[contain-intrinsic-size:auto_2.25rem]",
        className,
      )}
      {...props}
    >
      {cloneElement(
        link,
        { className: linkClass },
        icon,
        <span className="min-w-0 flex-1" onDoubleClick={onTitleDoubleClick}>
          <span className="block truncate" title={title}>
            {title}
          </span>
          {subtitle}
        </span>,
        <span className={cn("flex shrink-0 items-center", action && "group-focus-within/row:invisible group-hover/row:invisible group-has-data-confirming/row:invisible")}>{meta}</span>,
      )}
      {action && (
        <span className="absolute inset-y-0 right-1.5 flex items-center opacity-0 focus-within:opacity-100 group-hover/row:opacity-100 has-data-confirming:opacity-100">
          {action}
        </span>
      )}
    </li>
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
        if (e.key === "Escape") e.currentTarget.value = title;
        e.currentTarget.blur();
      }}
      className="h-7 min-w-0 flex-1 rounded-md bg-sidebar px-2 text-sidebar-foreground text-sm outline-none ring-1 ring-ring/50 ring-inset focus:ring-ring"
    />
  );
}

function Ago({ time }: { time: Timestamp | undefined }) {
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
let timer: ReturnType<typeof setInterval> | undefined;

function subscribeMinute(listener: () => void) {
  clock.add(listener);
  if (!timer) {
    minute = Date.now();
    timer = setInterval(() => {
      minute = Date.now();
      for (const l of clock) l();
    }, 60_000);
  }
  return () => {
    clock.delete(listener);
    if (clock.size > 0) return;
    clearInterval(timer);
    timer = undefined;
  };
}

function useMinute(): number {
  return useSyncExternalStore(subscribeMinute, () => minute);
}
