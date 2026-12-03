// "运行中 N" chip above the composer (Cursor §4.1 / §6): counts live native
// AGENT tasks and running delegated child sessions. Clicking opens the sole
// subagent's overlay directly, or lists all running subagents when there are several.

import { useMemo, useState } from "react";

import type { Item } from "@molchuan/proto/node/v1/item";
import { SessionState, TaskKind, TaskState, type Session } from "@molchuan/proto/node/v1/session";

import { SubagentDotSpinner } from "~/components/session/timeline/SubagentCard";
import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import type { SubagentRef } from "~/lib/subagents";
import { useAppStore, useDelegatedChildren, useTasks } from "~/state/store";

interface RunningSubagentEntry {
  key: string;
  title: string;
  role: string;
  ref: SubagentRef;
}

const pillClass =
  "glass-surface inline-flex cursor-pointer items-center gap-1.5 rounded-full border border-border/80 px-2.5 py-1 text-xs shadow-panel-sm transition-colors hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent";

export function SubagentsDock({
  nodeId,
  session,
  items,
  onOpenSubagent,
}: {
  nodeId: string;
  session: Session;
  items: Item[] | undefined;
  onOpenSubagent?: (ref: SubagentRef) => void;
}) {
  const [open, setOpen] = useState(false);
  const tasks = useTasks(nodeId, session.name);
  const delegated = useDelegatedChildren(nodeId, session.name);
  const nodes = useAppStore((s) => s.nodes);

  const running = useMemo<RunningSubagentEntry[]>(() => {
    const list: RunningSubagentEntry[] = [];
    const seenToolItems = new Set<string>();
    const itemsById = new Map((items ?? []).map((it) => [it.id, it]));

    for (const t of tasks) {
      if (t.kind !== TaskKind.AGENT || t.state !== TaskState.RUNNING || !t.toolItem) continue;
      if (seenToolItems.has(t.toolItem)) continue;
      seenToolItems.add(t.toolItem);
      const item = itemsById.get(t.toolItem);
      const call = item?.body.case === "tool" ? item.body.value : undefined;
      const sub = call?.detail.case === "subagent" ? call.detail.value : undefined;
      list.push({
        key: `native:${t.toolItem}`,
        title: call?.title || t.title || sub?.subagentType || "子代理",
        role: sub?.subagentType || "",
        ref: { kind: "native", toolItem: t.toolItem },
      });
    }

    for (const child of delegated) {
      if (child.session.state !== SessionState.RUNNING) continue;
      const agentTitle = nodes[child.nodeId]?.agents.find((a) => a.id === child.session.agent)?.title;
      list.push({
        key: `session:${child.nodeId}/${child.session.name}`,
        title: child.session.title || agentTitle || child.session.agent || "子代理",
        role: agentTitle || child.session.agent || "",
        ref: { kind: "session", nodeId: child.nodeId, session: child.session.name },
      });
    }

    return list;
  }, [tasks, delegated, items, nodes]);

  if (running.length === 0 || !onOpenSubagent) return null;

  if (running.length === 1) {
    const only = running[0]!;
    return (
      <button
        type="button"
        aria-label={`查看运行中的子代理：${only.title}`}
        onClick={() => onOpenSubagent(only.ref)}
        className={pillClass}
      >
        <SubagentDotSpinner className="size-3 text-muted-foreground" />
        <span className="font-medium text-foreground tabular-nums">运行中 1</span>
      </button>
    );
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger aria-label={`查看 ${running.length} 个运行中的子代理`} className={pillClass}>
        <SubagentDotSpinner className="size-3 text-muted-foreground" />
        <span className="font-medium text-foreground tabular-nums">运行中 {running.length}</span>
      </PopoverTrigger>
      <PopoverPopup side="top" align="start" className="w-72 max-w-[calc(100vw-2rem)] p-1">
        <ul aria-label="运行中的子代理" className="flex max-h-64 flex-col overflow-y-auto">
          {running.map((entry) => (
            <li key={entry.key}>
              <button
                type="button"
                onClick={() => {
                  setOpen(false);
                  onOpenSubagent(entry.ref);
                }}
                className="flex w-full cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-left text-xs outline-none hover:bg-accent focus-visible:bg-accent"
              >
                <SubagentDotSpinner className="size-3 text-muted-foreground" />
                <span className="min-w-0 flex-1 truncate font-medium text-foreground">{entry.title}</span>
                {entry.role && <span className="shrink-0 text-muted-foreground">{entry.role}</span>}
              </button>
            </li>
          ))}
        </ul>
      </PopoverPopup>
    </Popover>
  );
}
