import { sessionKey, type TreeNode } from "./model";
import { SessionRow } from "./SessionRow";
import { sidebarView } from "./view";

/** A session's row and, open, its children's rows beneath it, however deep; indents stop at MAX_TREE_DEPTH. */
export function SessionTree({
  node,
  depth = 0,
  place = false,
  lasts = [],
}: {
  node: TreeNode;
  depth?: number;
  place?: boolean;
  lasts?: readonly boolean[];
}) {
  const { placed, children, stats, open } = node;
  const key = sessionKey(placed.nodeId, placed.session.name);
  const railEnds = Array.from({ length: depth }, (_, level) => !open && lasts.slice(level).every(Boolean));
  const rows = (
    <>
      <SessionRow
        nodeId={placed.nodeId}
        session={placed.session}
        place={place && depth === 0}
        depth={depth}
        railEnds={railEnds}
        childStats={children.length > 0 ? stats : undefined}
        childrenOpen={open}
        onToggleChildren={children.length > 0 ? () => sidebarView.setParentExpanded(key, !open) : undefined}
      />
      {open &&
        children.map((c, i) => (
          <SessionTree
            key={sessionKey(c.placed.nodeId, c.placed.session.name)}
            node={c}
            depth={depth + 1}
            lasts={[...lasts, i === children.length - 1]}
          />
        ))}
    </>
  );
  return depth === 0 && open ? (
    <li className="group/tree list-none">
      <ul className="flex flex-col">{rows}</ul>
    </li>
  ) : (
    rows
  );
}
