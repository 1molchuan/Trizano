import { CircleIcon, SparklesIcon, TerminalIcon } from "lucide-react";

import { SessionState, type Session } from "@molchuan/proto/node/v1/session";

import { Spinner } from "~/components/ui/spinner";
import { cn } from "~/lib/utils";

/** The mark of an agent kind, by agent id. */
export function AgentGlyph({ agent, className }: { agent: string; className?: string }) {
  if (agent === "claude") return <SparklesIcon className={cn("size-3.5 text-amber-600 dark:text-amber-400", className)} />;
  if (agent === "codex") return <TerminalIcon className={cn("size-3.5 text-sky-600 dark:text-sky-400", className)} />;
  return <CircleIcon className={cn("size-3.5 text-muted-foreground", className)} />;
}

/** What a session needs from the person: nothing, patience, an answer, or attention to a failure. */
export function SessionIndicator({ session }: { session: Session }) {
  if (session.attention) {
    return <span className="size-2 shrink-0 rounded-full bg-warning" title="等待你的决定" />;
  }
  switch (session.state) {
    case SessionState.RUNNING:
      return <Spinner className="size-3 shrink-0 text-muted-foreground" />;
    case SessionState.FAILED:
      return <span className="size-2 shrink-0 rounded-full bg-destructive" title={session.error} />;
    default:
      return null;
  }
}
