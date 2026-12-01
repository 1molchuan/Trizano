// The environment and context popover over the composer, after Claude
// Desktop's: where the session runs, how its context window is spent, and
// the files it produced.

import { CodeXmlIcon, HistoryIcon } from "lucide-react";
import { useMemo, useState, type ReactNode } from "react";
import { create } from "zustand";

import type { SlashCommand } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import type { Session } from "@molchuan/proto/node/v1/session";

import { PopoverPopup } from "~/components/ui/popover";
import { Spinner } from "~/components/ui/spinner";
import { sessionOutputs } from "~/lib/sessionOutputs";
import { cn } from "~/lib/utils";
import { isExternalPath } from "~/lib/paths";
import { wsKey } from "~/state/panes";
import { timelineKey, useAppStore, useNode } from "~/state/store";
import { loadTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

import { useSessionHandlers } from "~/components/session/useSessionHandlers";

import { ContextSection } from "./ContextSection";
import { EnvironmentSection } from "./EnvironmentSection";

/** Which composer's popover is open: a session's scope, or FOCUSED for the command palette's. */
export const useContextPopover = create<{ open: string | null }>(() => ({ open: null }));

/** The command palette's: the popover of the session shortcuts act on, the focused side of a split. */
export const FOCUSED = "focused";

export function showContext() {
  useContextPopover.setState({ open: FOCUSED });
}

/** Opens scope's popover, or closes whichever is open. */
export function setContextOpen(scope: string | null) {
  useContextPopover.setState({ open: scope });
}

/** What the popover's sections share: the session, where its panes open, and how to close it. */
export interface ContextScope {
  nodeId: string;
  session: Session;
  /** The panes' scope, the same as the session's timeline key. */
  scope: string;
  wsKey: string;
  /** The workspace's absolute directory, which paths shown relative are relative to. */
  root: string;
  /** Opens a file the session touched in its panes, from the worktree or outside the workspace too. */
  openFile: (path: string) => void;
  close: () => void;
}

export const ROW = "flex h-8 w-full min-w-0 items-center gap-3 rounded-lg px-2.5 text-start text-[15px] outline-none hover:bg-accent focus-visible:bg-accent";

/** path relative to the workspace root, which agents report either way; null when it lies outside. */
export function inWorkspace(path: string, root: string): string | null {
  if (!isExternalPath(path)) return path;
  return path.startsWith(`${root}/`) ? path.slice(root.length + 1) : null;
}

export function baseName(path: string): string {
  return path.slice(path.lastIndexOf("/") + 1);
}

interface Props {
  nodeId: string;
  session: Session;
  items: Item[] | undefined;
  commands: SlashCommand[];
  onSend: (text: string) => void;
}

/** The popup, for a Popover whose trigger is the composer's context ring: it stands over the composer, as Claude Desktop's does. */
export function ContextPopover({ composer, ...props }: Props & { composer: () => Element | null }) {
  return (
    <PopoverPopup
      side="top"
      align="end"
      sideOffset={8}
      anchor={composer}
      // Over the composer whatever its height: below the page header, whose buttons it would cover, it scrolls instead.
      collisionPadding={{ top: 60, right: 8, bottom: 8, left: 8 }}
      collisionAvoidance={{ side: "none" }}
      className="w-[280px] rounded-menu bg-background shadow-panel before:hidden *:data-[slot=popover-viewport]:p-0"
    >
      <ContextBody {...props} />
    </PopoverPopup>
  );
}

function ContextBody({ nodeId, session, items, commands, onSend }: Props) {
  const root = useNode(nodeId)!.workspaces[session.workspace]!.path;
  const scope = timelineKey(nodeId, session.name);
  const { onOpenFile } = useSessionHandlers(nodeId, session.name, scope);
  const earlier = useAppStore((s) => s.timelines[scope]?.earlier ?? 0);
  const at: ContextScope = {
    nodeId,
    session,
    scope,
    wsKey: wsKey(nodeId, session.workspace),
    root,
    openFile: (path) => onOpenFile(path),
    close: () => setContextOpen(null),
  };
  return (
    <div className="pane-scroll max-h-[min(80vh,760px,var(--available-height))] overflow-y-auto p-2">
      <Section title="环境">
        <EnvironmentSection at={at} />
      </Section>
      <hr className="mx-2 my-3 border-border" />
      <Section title="上下文">
        <ContextSection at={at} commands={commands} onSend={onSend} />
      </Section>
      <Outputs at={at} items={items} earlier={earlier} />
    </div>
  );
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section>
      <h3 className="flex h-7 items-center px-2.5 font-medium text-[13px]">{title}</h3>
      {children}
    </section>
  );
}

/** The files the loaded turns produced; the earlier turns, not loaded until asked for, may hold more. */
function Outputs({ at, items, earlier }: { at: ContextScope; items: Item[] | undefined; earlier: number }) {
  const outputs = useMemo(() => sessionOutputs(items ?? []), [items]);
  const [loading, setLoading] = useState(false);
  if (outputs.length === 0 && earlier === 0) return null;
  const loadEarlier = () => {
    setLoading(true);
    void attempt("无法加载更早的对话", () => loadTimeline(at.nodeId, at.session.name, true)).finally(() => setLoading(false));
  };
  return (
    <>
      <hr className="mx-2 my-3 border-border" />
      <Section title="输出">
        {outputs.map(({ path }) => (
          <button
            key={path}
            type="button"
            title={path}
            className={ROW}
            onClick={() => {
              at.openFile(path);
              at.close();
            }}
          >
            <CodeXmlIcon className="size-4 shrink-0 text-subtle" />
            <span className="truncate">{baseName(path)}</span>
          </button>
        ))}
        {earlier > 0 && (
          <button type="button" disabled={loading} className={cn(ROW, "text-muted-foreground disabled:cursor-default")} onClick={loadEarlier}>
            {loading ? <Spinner className="size-4 shrink-0" /> : <HistoryIcon className="size-4 shrink-0 text-subtle" />}
            <span className="truncate">{loading ? "正在加载更早轮次…" : "加载更早轮次的产出"}</span>
          </button>
        )}
      </Section>
    </>
  );
}
