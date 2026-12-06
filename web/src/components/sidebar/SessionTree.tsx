import { useAppStore } from "~/state/store";

import { sessionKey, type TreeNode } from "./model";
import { SessionRow } from "./SessionRow";
import { sidebarView } from "./view";

/** A session's row and, open, its children's rows beneath it, however deep; indents stop at MAX_TREE_DEPTH. */
export function SessionTree({ node, depth = 0, place = false }: { node: TreeNode; depth?: number; place?: boolean }) {
  const { placed, children, stats, open } = node;
  const key = sessionKey(placed.nodeId, placed.session.name);
  const parentNodeId = placed.session.parent?.nodeId || placed.nodeId;
  const remoteTitle = useAppStore((s) =>
    depth > 0 && parentNodeId !== placed.nodeId ? (s.nodes[placed.nodeId]?.node.title ?? placed.nodeId) : undefined,
  );
  return (
    <>
      <SessionRow
        nodeId={placed.nodeId}
        session={placed.session}
        place={place && depth === 0}
        depth={depth}
        childStats={children.length > 0 ? stats : undefined}
        childrenOpen={open}
        onToggleChildren={children.length > 0 ? () => sidebarView.setParentExpanded(key, !open) : undefined}
        remoteNodeTitle={remoteTitle}
      />
      {open && children.map((c) => <SessionTree key={sessionKey(c.placed.nodeId, c.placed.session.name)} node={c} depth={depth + 1} />)}
    </>
  );
}
