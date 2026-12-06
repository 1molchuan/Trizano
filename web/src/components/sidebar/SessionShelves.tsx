import { sessionKey, type TreeNode } from "./model";
import { SessionTree } from "./SessionTree";

/** The pinned shelf above the active grouping, from every listed machine. */
export function SessionShelves({ pinned }: { pinned: TreeNode[] }) {
  if (pinned.length === 0) return null;
  return (
    <section className="flex flex-col gap-0.5" aria-label="置顶">
      <h2 className="flex h-7 items-center px-(--sidebar-row-content-inset) text-sidebar-muted-foreground text-xs">置顶</h2>
      <ul className="flex flex-col">
        {pinned.map((node) => (
          <SessionTree key={sessionKey(node.placed.nodeId, node.placed.session.name)} node={node} place />
        ))}
      </ul>
    </section>
  );
}
