import { NodeKind, NodeState, type Node } from "@molchuan/proto/hub/v1/node";

import { Hint } from "~/components/ui/hint";
import { cn } from "~/lib/utils";

/**
 * What an online node running another build than the hub's waits for, or
 * nothing: the hub replaces the daemon of a local or ssh node as soon as no
 * turn runs there; a reverse node is updated by hand.
 */
export function pendingUpdate(node: Node): string | undefined {
  if (node.state !== NodeState.ONLINE || !node.pendingBuild) return undefined;
  return node.kind === NodeKind.REVERSE
    ? `节点程序有新版本 ${node.pendingBuild}，需要在这台机器上手动更新`
    : `节点程序有新版本 ${node.pendingBuild}，进行中的对话结束后自动更新`;
}

/** "待更新", told in full on hover, while the node waits for another build. */
export function PendingUpdateBadge({ node, className }: { node: Node; className?: string }) {
  const note = pendingUpdate(node);
  if (!note) return null;
  return (
    <Hint label={note}>
      <span
        className={cn(
          "inline-flex shrink-0 items-center rounded-sm bg-warning/8 px-1 text-[10px] text-warning-foreground leading-4 dark:bg-warning/16",
          className,
        )}
      >
        待更新
      </span>
    </Hint>
  );
}
