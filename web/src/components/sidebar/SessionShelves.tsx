import { useMemo } from "react";

import { useSetting } from "~/lib/settings";
import { useAppStore } from "~/state/store";

import { useSidebarView } from "./view";

import { allSessions, matchesQuery, sessionKey, shelves, treeOf, type DelegationIndex, type Placed } from "./model";
import { SessionRow } from "./SessionRow";
import { SessionTree } from "./SessionTree";

/** The groups above the machines: pinned sessions, then those working or waiting, from every machine. */
export function SessionShelves({ query, delegation }: { query: string; delegation: DelegationIndex }) {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const sort = useSetting("sessionSort");
  const runningShelf = useSetting("runningShelf");
  const hideChildSessions = useSetting("hideChildSessions");
  const { pinned, running } = useMemo(() => {
    const all = allSessions(nodes, nodeOrder).filter(
      (p) => matchesQuery(p.session.title, query) && (!hideChildSessions || query !== "" || !delegation.nested.has(sessionKey(p.nodeId, p.session.name))),
    );
    return shelves(all, sort, runningShelf);
  }, [nodes, nodeOrder, sort, runningShelf, query, hideChildSessions, delegation.nested]);
  return (
    <>
      <Shelf title="置顶" sessions={pinned} delegation={delegation} searching={query !== ""} />
      <Shelf title="进行中" sessions={running} />
    </>
  );
}

function Shelf({
  title,
  sessions,
  delegation,
  searching = false,
}: {
  title: string;
  sessions: Placed[];
  delegation?: DelegationIndex;
  searching?: boolean;
}) {
  const expanded = useSidebarView((s) => s.expandedParents);
  const hideChildSessions = useSetting("hideChildSessions");
  if (sessions.length === 0) return null;
  return (
    <section className="flex flex-col gap-0.5" aria-label={title}>
      <h2 className="flex h-7 items-center px-(--sidebar-row-content-inset) text-sidebar-muted-foreground text-xs">{title}</h2>
      <ul className="flex flex-col">
        {sessions.map((p) => {
          const key = sessionKey(p.nodeId, p.session.name);
          return delegation ? (
            <SessionTree key={key} node={treeOf(p, delegation, expanded, searching || hideChildSessions)} place />
          ) : (
            <SessionRow key={key} nodeId={p.nodeId} session={p.session} place />
          );
        })}
      </ul>
    </section>
  );
}
