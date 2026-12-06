import { MessageSquareIcon } from "lucide-react";
import { Fragment } from "react";

import { AgentIcon } from "~/components/AgentIcon";
import { parseDelegationSegments, type DelegationToken } from "~/lib/delegationTokens";
import { cn } from "~/lib/utils";

/** A delegation or session link drawn in the text: its icon and name in the kind's color, unframed. */
export function DelegationBadge({ token, className }: { token: DelegationToken; className?: string }) {
  return (
    <span
      className={cn(
        "inline-flex max-w-72 items-center gap-0.5 align-middle font-medium text-[0.9em] leading-none",
        token.kind === "delegate" ? "text-violet-700 dark:text-violet-400" : "text-emerald-700 dark:text-emerald-400",
        className,
      )}
    >
      {token.kind === "delegate" ? (
        <AgentIcon agent={token.agentId} className="size-3.5 shrink-0" />
      ) : (
        <MessageSquareIcon className="size-3.5 shrink-0" />
      )}
      <span className="truncate">{token.label}</span>
    </span>
  );
}

/** Raw composer text with its delegation and session links drawn as badges. */
export function DelegationText({ text }: { text: string }) {
  return parseDelegationSegments(text).map((seg, i) =>
    seg.kind === "text" ? <Fragment key={i}>{seg.text}</Fragment> : <DelegationBadge key={i} token={seg} />,
  );
}
