import { useMemo } from "react";

import { useSetting } from "~/lib/settings";
import { useAppStore } from "~/state/store";

import { useSidebarView } from "./view";

import { allSessions, matchesQuery, sessionKey, shelves, treeOf, type DelegationIndex, type Placed } from "./model";
import { SessionTree } from "./SessionTree";

/** The pinned shelf above the machines, from every machine. */
export function SessionShelves({ query, delegation }: { query: string; delegation: DelegationIndex }) {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const sort = useSetting("sessionSort");
  const hideChildSessions = useSetting("hideChildSessions");
  const { pinned } = useMemo(() => {
    const all = allSessions(nodes, nodeOrder).filter(
      (p) => matchesQuery(p.session.title, query) && (!hideChildSessions || query !== "" || !delegation.nested.has(sessionKey(p.nodeId, p.session.name))),
    );
    return shelves(all, sort);
  }, [nodes, nodeOrder, sort, query, hideChildSessions, delegation.nested]);
  return <Shelf title="置顶" sessions={pinned} delegation={delegation} searching={query !== ""} />;
}

function Shelf({
  title,
  sessions,
  delegation,
  searching = false,
}: {
  title: string;
  sessions: Placed[];
  delegation: DelegationIndex;
  searching?: boolean;
}) {
  const expanded = useSidebarView((s) => s.expandedParents);
  const hideChildSessions = useSetting("hideChildSessions");
  if (sessions.length === 0) return null;
  return (
    <section className="flex flex-col gap-0.5" aria-label={title}>
      <h2 className="flex h-7 items-center px-(--sidebar-row-content-inset) text-sidebar-muted-foreground text-xs">{title}</h2>
      <ul className="flex flex-col">
        {sessions.map((p) => (
          <SessionTree
            key={sessionKey(p.nodeId, p.session.name)}
            node={treeOf(p, delegation, expanded, searching || hideChildSessions)}
            place
          />
        ))}
      </ul>
    </section>
  );
}
