import { useMemo } from "react";

import { useSetting } from "~/lib/settings";
import { useAppStore } from "~/state/store";

import { allSessions, matchesQuery, shelves, type Placed } from "./model";
import { SessionRow } from "./SessionRow";

/** The groups above the machines: pinned sessions, then those working or waiting, from every machine. */
export function SessionShelves({ query }: { query: string }) {
  const nodes = useAppStore((s) => s.nodes);
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const sort = useSetting("sessionSort");
  const runningShelf = useSetting("runningShelf");
  const { pinned, running } = useMemo(() => {
    const all = allSessions(nodes, nodeOrder).filter((p) => matchesQuery(p.session.title, query));
    return shelves(all, sort, runningShelf);
  }, [nodes, nodeOrder, sort, runningShelf, query]);
  return (
    <>
      <Shelf title="置顶" sessions={pinned} />
      <Shelf title="进行中" sessions={running} />
    </>
  );
}

function Shelf({ title, sessions }: { title: string; sessions: Placed[] }) {
  if (sessions.length === 0) return null;
  return (
    <section className="flex flex-col gap-0.5" aria-label={title}>
      <h2 className="flex h-8 items-center px-(--sidebar-row-content-inset) font-medium text-muted-foreground text-xs uppercase tracking-wide">
        {title}
      </h2>
      <ul className="flex flex-col gap-px">
        {sessions.map((p) => (
          <SessionRow key={`${p.nodeId}/${p.session.name}`} nodeId={p.nodeId} session={p.session} place />
        ))}
      </ul>
    </section>
  );
}
