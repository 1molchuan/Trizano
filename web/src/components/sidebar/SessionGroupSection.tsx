import { ChevronDownIcon } from "lucide-react";

import { cn } from "~/lib/utils";

import { SHOWN, sessionKey, type SessionGroup } from "./model";
import { SessionTree } from "./SessionTree";
import { sidebarView } from "./view";

/** A labelled segment of session trees for the time and status groupings. */
export function SessionGroupSection({ group }: { group: SessionGroup }) {
  const { key, label, folded, more, roots, hiddenCount, totalCount } = group;
  const open = !folded;
  return (
    <section className="flex flex-col" aria-label={label}>
      <button
        type="button"
        aria-expanded={open}
        onClick={() => sidebarView.setAllFolded([key], open)}
        className="group/grp-head flex h-7 w-full cursor-pointer items-center gap-1 px-(--sidebar-row-content-inset) text-left text-sidebar-muted-foreground text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring"
      >
        <span>{label}</span>
        <span className="text-[11px] opacity-80 tabular-nums">{totalCount}</span>
        <ChevronDownIcon
          className={cn(
            "size-3 shrink-0 transition",
            open ? "opacity-0 group-focus-visible/grp-head:opacity-100 group-hover/grp-head:opacity-100" : "-rotate-90",
          )}
        />
      </button>
      {open && (
        <ul className="flex flex-col">
          {roots.map((node) => (
            <SessionTree key={sessionKey(node.placed.nodeId, node.placed.session.name)} node={node} />
          ))}
          {(hiddenCount > 0 || (more && totalCount > SHOWN)) && (
            <li className="list-none">
              <button
                type="button"
                onClick={() => sidebarView.setMore(key, !more)}
                title={more ? undefined : `还有 ${hiddenCount} 个会话`}
                className="flex h-8 w-full cursor-pointer items-center rounded-lg ps-[34px] text-[13px] text-sidebar-muted-foreground/80 outline-none transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset"
              >
                {more ? "收起" : "更多"}
              </button>
            </li>
          )}
        </ul>
      )}
    </section>
  );
}
