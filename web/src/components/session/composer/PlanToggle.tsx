import { BotIcon, PencilRulerIcon } from "lucide-react";

import type { Agent } from "@molchuan/proto/node/v1/agent";

import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { cn } from "~/lib/utils";

import { Hint } from "~/components/ui/hint";

/** Plan first or act: a second axis beside the permission mode, for agents that plan. */
export function PlanToggle({
  agent,
  value,
  onChange,
  busy,
}: {
  agent: Agent;
  value: boolean;
  onChange: (plan: boolean) => void;
  busy?: boolean;
}) {
  if (!agent.supportsPlan) return null;
  const Icon = value ? PencilRulerIcon : BotIcon;
  return (
    <Hint label={value ? "计划模式：先出计划，确认后才改动" : "执行模式：直接动手，点击进入计划模式"}>
      <Button
        variant="ghost"
        size="chip"
        aria-label="计划模式"
        aria-pressed={value}
        onClick={() => onChange(!value)}
        className={cn(value ? "bg-accent-selected text-foreground hover:bg-accent-selected" : "text-muted-foreground")}
      >
        <Icon className="size-4" />
        {/* The first label a narrow composer footer gives up; the tooltip still says which. */}
        <span className="@max-[36rem]/composer-footer:hidden">{value ? "计划" : "执行"}</span>
        {busy && <Spinner className="size-3" />}
      </Button>
    </Hint>
  );
}
