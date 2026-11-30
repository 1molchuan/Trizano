// The environment and context popover over the composer, after Claude
// Desktop's: where the session runs, how its context window is spent, and
// the files it produced.

import { CodeXmlIcon } from "lucide-react";
import { useEffect, useMemo, type ReactNode } from "react";
import { create } from "zustand";

import type { SlashCommand } from "@molchuan/proto/node/v1/agent";
import type { Item } from "@molchuan/proto/node/v1/item";
import type { Session } from "@molchuan/proto/node/v1/session";

import { PopoverPopup } from "~/components/ui/popover";
import { sessionOutputs } from "~/lib/sessionOutputs";
import { cn } from "~/lib/utils";
import { panes, wsKey } from "~/state/panes";
import { timelineKey, useAppStore, useNode } from "~/state/store";
import { loadTimeline } from "~/state/sync";
import { attempt } from "~/state/toast";

import { ContextSection } from "./ContextSection";
import { EnvironmentSection } from "./EnvironmentSection";

/** Whether the popover is open; the command palette opens it too. */
export const useContextPopover = create<{ open: boolean }>(() => ({ open: false }));

export function showContext() {
  useContextPopover.setState({ open: true });
}

export function setContextOpen(open: boolean) {
  useContextPopover.setState({ open });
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
  close: () => void;
}

export const ROW = "flex h-8 w-full min-w-0 items-center gap-3 rounded-lg px-2.5 text-start text-[15px] outline-none hover:bg-accent focus-visible:bg-accent";

/** path relative to the workspace root, which agents report either way; null when it lies outside. */
export function inWorkspace(path: string, root: string): string | null {
  if (!path.startsWith("/")) return path;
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
  // The session's outputs are those of all its turns.
  const earlier = useAppStore((s) => s.timelines[timelineKey(nodeId, session.name)]?.earlier ?? 0);
  useEffect(() => {
    if (earlier > 0) void attempt("无法加载更早的对话", () => loadTimeline(nodeId, session.name, true));
  }, [earlier, nodeId, session.name]);
  const at: ContextScope = {
    nodeId,
    session,
    scope: timelineKey(nodeId, session.name),
    wsKey: wsKey(nodeId, session.workspace),
    root,
    close: () => setContextOpen(false),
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
      <Outputs at={at} items={items} />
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

function Outputs({ at, items }: { at: ContextScope; items: Item[] | undefined }) {
  const outputs = useMemo(() => sessionOutputs(items ?? []), [items]);
  if (outputs.length === 0) return null;
  return (
    <>
      <hr className="mx-2 my-3 border-border" />
      <Section title="输出">
        {outputs.map(({ path }) => {
          const relative = inWorkspace(path, at.root);
          return (
            <button
              key={path}
              type="button"
              title={path}
              disabled={relative === null}
              className={cn(ROW, "disabled:hover:bg-transparent")}
              onClick={() => {
                panes.openFile(at.scope, at.wsKey, relative!);
                at.close();
              }}
            >
              <CodeXmlIcon className="size-4 shrink-0 text-subtle" />
              <span className="truncate">{baseName(path)}</span>
            </button>
          );
        })}
      </Section>
    </>
  );
}
