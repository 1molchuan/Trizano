// Row layout follows t3code (MIT License, see web/LICENSE-t3code):
// apps/web/src/components/sidebar/SidebarThreadRow.tsx.

import type { Timestamp } from "@bufbuild/protobuf/wkt";
import { Link, useParams } from "@tanstack/react-router";
import { SquareTerminalIcon } from "lucide-react";
import { cloneElement, useSyncExternalStore, type ReactElement, type ReactNode } from "react";

import type { Session } from "@molchuan/proto/node/v1/session";
import type { Terminal } from "@molchuan/proto/node/v1/terminal";

import { AgentIcon } from "~/components/AgentIcon";
import { StatusPill, useSessionStatus } from "~/components/SessionBits";
import { cn } from "~/lib/utils";
import { sessionIdOf } from "~/state/store";

export function SessionRow({ nodeId, session }: { nodeId: string; session: Session }) {
  const params = useParams({ strict: false });
  const id = sessionIdOf(session.name);
  const status = useSessionStatus(nodeId, session);
  return (
    <Row
      link={<Link to="/s/$node/$session" params={{ node: nodeId, session: id }} />}
      active={params.node === nodeId && params.session === id}
      icon={<AgentIcon agent={session.agent} className={cn(!status && "opacity-60")} />}
      title={session.title}
    >
      {status ? <StatusPill status={status} /> : <Ago time={session.updateTime} />}
    </Row>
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
    >
      <SquareTerminalIcon className="size-3.5 shrink-0 text-muted-foreground" aria-label="原生界面" />
    </Row>
  );
}

function Row(props: {
  link: ReactElement<{ className?: string; children?: ReactNode }>;
  active: boolean;
  icon: ReactNode;
  title: string;
  children: ReactNode;
}) {
  const className = cn(
    "flex h-9 items-center gap-2.5 rounded-md ps-9 pe-2 text-sm outline-none hover:bg-sidebar-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset",
    props.active
      ? "bg-sidebar-selected text-sidebar-foreground not-dark:ring-1 not-dark:ring-sidebar-border/70 not-dark:ring-inset hover:bg-sidebar-selected"
      : "text-sidebar-foreground/90",
  );
  return (
    <li className="list-none [contain-intrinsic-size:auto_2.25rem] [content-visibility:auto]">
      {cloneElement(
        props.link,
        { className },
        props.icon,
        <span className="min-w-0 flex-1 truncate" title={props.title}>
          {props.title}
        </span>,
        props.children,
      )}
    </li>
  );
}

function Ago({ time }: { time: Timestamp | undefined }) {
  const now = useMinute();
  if (!time) return null;
  return <span className="shrink-0 text-muted-foreground text-xs tabular-nums">{ago(now - Number(time.seconds) * 1000)}</span>;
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
