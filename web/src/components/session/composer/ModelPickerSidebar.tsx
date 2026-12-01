// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ModelPickerSidebar.tsx.

import { ArrowRightLeftIcon } from "lucide-react";

import type { Agent } from "@molchuan/proto/node/v1/agent";

import { AgentIcon } from "~/components/AgentIcon";
import { cn } from "~/lib/utils";

import { Hint } from "~/components/ui/hint";

/** Why an agent in the rail cannot be picked, if it cannot. */
export function blockedReason(agent: Agent, lockedAgent: string | undefined, canHandoff = false): string {
  if (agent.unavailableReason) return `${agent.title} 不可用：${agent.unavailableReason}`;
  if (lockedAgent && agent.id !== lockedAgent && !canHandoff) return "会话创建后不能更换智能体";
  return "";
}

/**
 * The picker's left rail: one button per agent of the node, unavailable ones
 * greyed out. In a session, the agents it can hand its context to wear a
 * handoff badge: picking one starts a new session rather than switching.
 */
export function ModelPickerSidebar({
  agents,
  lockedAgent,
  canHandoff = false,
  selected,
  onSelect,
}: {
  agents: Agent[];
  lockedAgent: string | undefined;
  canHandoff?: boolean;
  selected: string;
  onSelect: (agent: Agent) => void;
}) {
  return (
    <div
      role="toolbar"
      aria-orientation="vertical"
      aria-label="智能体"
      className="flex w-11 shrink-0 flex-col gap-1 overflow-y-auto bg-foreground/[0.03] p-1 [scrollbar-width:none]"
    >
      {agents.map((agent) => {
        const blocked = blockedReason(agent, lockedAgent, canHandoff);
        const isHandoffTarget = canHandoff && lockedAgent !== undefined && agent.id !== lockedAgent && !blocked;
        const pressed = agent.id === selected;
        return (
          // Over the list, not out past the picker.
          <Hint
            key={agent.id}
            side="right"
            label={<AgentHint agent={agent} blocked={blocked} handoff={isHandoffTarget} />}
          >
            <button
              type="button"
              aria-pressed={pressed}
              aria-disabled={blocked !== ""}
              aria-label={isHandoffTarget ? `交接给 ${agent.title}` : agent.title}
              onClick={() => !blocked && onSelect(agent)}
              className={cn(
                "relative flex size-9 shrink-0 cursor-pointer items-center justify-center rounded-md outline-none transition-colors hover:bg-foreground/10 focus-visible:bg-foreground/10 aria-pressed:bg-foreground/10",
                blocked && "cursor-not-allowed opacity-40 hover:bg-transparent",
              )}
            >
              <AgentIcon agent={agent.id} className={cn("size-5", isHandoffTarget && "opacity-75")} />
              {agent.warning && !blocked && (
                <span className="absolute top-1.5 right-1.5 size-1.5 rounded-full bg-warning ring-2 ring-popover" />
              )}
              {isHandoffTarget && (
                <span
                  aria-hidden
                  className="absolute right-0.5 bottom-0.5 flex size-3.5 items-center justify-center rounded-full bg-popover text-info-foreground ring-1 ring-border [&_svg]:size-2.5"
                >
                  <ArrowRightLeftIcon />
                </span>
              )}
            </button>
          </Hint>
        );
      })}
    </div>
  );
}

/** The agent's name, or that it cannot run, on a line of its own; why under it. */
function AgentHint({ agent, blocked, handoff }: { agent: Agent; blocked: string; handoff: boolean }) {
  const title = agent.unavailableReason ? `${agent.title} 不可用` : handoff ? `交接给 ${agent.title}` : agent.title;
  const detail = agent.unavailableReason || blocked || (handoff ? "带上当前上下文，在新会话里换它继续" : agent.warning);
  if (!detail) return title;
  return (
    <span className="block space-y-0.5">
      <span className="block font-medium">{title}</span>
      <span className="block break-words text-muted-foreground">{detail}</span>
    </span>
  );
}
