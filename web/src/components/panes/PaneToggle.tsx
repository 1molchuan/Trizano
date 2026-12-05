// Progressive right-panel triggers: Codex App style top-right toggle + git diff chip,
// plus the phone-only PaneMenu in the header.

import { PanelRightCloseIcon, PanelRightIcon, PanelRightOpenIcon } from "lucide-react";

import { TaskState, type Session } from "@trizano/proto/node/v1/session";

import { PANE_KINDS, PANES } from "~/components/panes/registry";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import { Menu, MenuCheckboxItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { useCachedGitStatus } from "~/lib/git";
import { keysOf } from "~/lib/keybindings";
import { cn } from "~/lib/utils";
import { currentPane, panes, useLayout, usePaneViewOf } from "~/state/panes";
import { useTasks } from "~/state/store";

/**
 * Compact "+N −M" and "↑ahead ↓behind" git pill shown in ChatHeader once the workspace
 * has uncommitted changes or upstream divergence. Clicking opens the diff pane directly.
 */
export function GitChangesChip({ scope, nodeId, workspace, worktree }: { scope: string; nodeId: string; workspace: string; worktree: string }) {
  const status = useCachedGitStatus(nodeId, workspace, worktree);
  if (!status || !status.repository) return null;

  const hasChanges = status.files.length > 0;
  const hasDivergence = status.ahead > 0 || status.behind > 0;
  if (!hasChanges && !hasDivergence) return null;

  const hasLines = status.insertions > 0 || status.deletions > 0;
  const summaryParts: string[] = [];
  if (hasChanges) summaryParts.push(`${status.files.length} 个变更文件`);
  if (status.ahead > 0) summaryParts.push(`领先上游 ${status.ahead} 个提交`);
  if (status.behind > 0) summaryParts.push(`落后上游 ${status.behind} 个提交`);
  const summary = summaryParts.join(" · ");

  return (
    <Hint
      label={
        <span className="flex items-center gap-2">
          查看 {summary} <Kbd keys={keysOf("pane.diff")} />
        </span>
      }
      side="bottom"
    >
      <button
        type="button"
        aria-label={`查看变更（${summary}）`}
        onClick={() => panes.open(scope, "diff")}
        className="inline-flex h-7 shrink-0 cursor-pointer items-center gap-1.5 rounded-full border border-border/80 bg-card/80 px-2.5 font-mono text-[11px] tabular-nums outline-none transition-colors hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring max-md:hidden"
      >
        {hasChanges &&
          (hasLines ? (
            <>
              {status.insertions > 0 && <span className="text-diff-addition-foreground">+{status.insertions}</span>}
              {status.deletions > 0 && <span className="text-diff-deletion-foreground">−{status.deletions}</span>}
            </>
          ) : (
            <span className="text-warning-foreground">{status.files.length} 处变更</span>
          ))}
        {hasChanges && hasDivergence && <span className="h-3 w-px bg-border" aria-hidden />}
        {hasDivergence && (
          <span className="inline-flex items-center gap-1">
            {status.ahead > 0 && <span className="text-info-foreground">↑{status.ahead}</span>}
            {status.behind > 0 && <span className="text-warning-foreground">↓{status.behind}</span>}
          </span>
        )}
      </button>
    </Hint>
  );
}

/**
 * Codex App style top-right panel toggle button: sits at the far right of ChatHeader
 * while collapsed (0px right-edge rail), and moves into the rightmost pane column's header
 * while expanded so the cursor toggles in place.
 */
export function PaneAreaToggle({
  scope,
  nodeId,
  session,
  expanded,
  className,
}: {
  scope: string;
  nodeId: string;
  session: Session;
  expanded: boolean;
  className?: string;
}) {
  const layout = useLayout(scope);
  const running = useTasks(nodeId, session.name).some((t) => t.state === TaskState.RUNNING);
  const empty = layout.columns.length === 0;
  const label = expanded ? "收起右侧面板" : empty ? "打开右侧面板" : "展开右侧面板";

  return (
    <Hint
      label={
        <span className="flex items-center gap-2">
          {label} <Kbd keys={keysOf("pane.toggleArea")} />
        </span>
      }
      side="bottom"
    >
      <button
        type="button"
        aria-label={label}
        aria-expanded={expanded}
        onClick={() => panes.toggleArea(scope)}
        className={cn(
          "relative flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-full outline-none transition-colors focus-visible:ring-2 focus-visible:ring-ring max-md:hidden [&_svg]:size-4",
          expanded
            ? "border border-border-strong bg-accent text-foreground"
            : "text-muted-foreground hover:bg-accent hover:text-foreground",
          className,
        )}
      >
        {expanded ? <PanelRightCloseIcon /> : <PanelRightOpenIcon />}
        {!expanded && running && (
          <span aria-hidden className="absolute top-0.5 right-0.5 size-1.5 rounded-full bg-info ring-2 ring-background" />
        )}
      </button>
    </Hint>
  );
}

/** A phone shows one pane at a time, full screen: the panes as one menu in the header. */
export function PaneMenu({ scope }: { scope: string }) {
  useLayout(scope);
  const { away } = usePaneViewOf(scope);
  return (
    <Menu>
      <MenuTrigger
        aria-label="窗格"
        className="flex size-7 cursor-pointer items-center justify-center rounded-lg text-foreground/75 outline-none hover:bg-accent hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring data-popup-open:bg-accent md:hidden [&_svg]:size-4"
      >
        <PanelRightIcon />
      </MenuTrigger>
      <MenuPopup align="end" className="w-44">
        {PANE_KINDS.map((kind) => {
          const shown = !away && currentPane(scope) === kind;
          return (
            <MenuCheckboxItem
              key={kind}
              checked={shown}
              onCheckedChange={() => (shown ? panes.close(scope, kind) : panes.open(scope, kind))}
            >
              {PANES[kind].title}
            </MenuCheckboxItem>
          );
        })}
      </MenuPopup>
    </Menu>
  );
}
