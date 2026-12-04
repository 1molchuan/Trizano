// The views of the Git pane, in the row under its column header.

import { panes, type GitTab } from "~/state/panes";
import { cn } from "~/lib/utils";

const TABS: { tab: GitTab; label: string }[] = [
  { tab: "changes", label: "变更" },
  { tab: "worktrees", label: "Worktrees" },
  { tab: "graph", label: "提交图" },
];

export function GitTabs({ scope, tab }: { scope: string; tab: GitTab }) {
  return (
    <div role="tablist" aria-label="Git 视图" className="flex items-center gap-0.5">
      {TABS.map((t) => (
        <button
          key={t.tab}
          type="button"
          role="tab"
          aria-selected={t.tab === tab}
          onClick={() => panes.showGit(scope, t.tab)}
          className={cn(
            "h-7 cursor-pointer rounded-md px-2.5 text-xs outline-none focus-visible:ring-2 focus-visible:ring-ring",
            t.tab === tab ? "bg-accent font-medium text-foreground" : "text-muted-foreground hover:bg-accent/60 hover:text-foreground",
          )}
        >
          {t.label}
        </button>
      ))}
    </div>
  );
}
