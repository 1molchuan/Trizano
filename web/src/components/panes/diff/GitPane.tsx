// The Git pane: the changes of a work tree, the work trees of the repository
// with the sessions in them, and the commit graph of every branch. It shows
// the session's own work tree until another one is picked in Worktrees.

import { CommitGraphView } from "~/components/panes/diff/CommitGraphView";
import { DiffPane } from "~/components/panes/diff/DiffPane";
import { WorktreesView } from "~/components/panes/diff/WorktreesView";
import type { PaneProps } from "~/components/panes/registry";
import { useGitView } from "~/state/panes";

export function GitPane(p: PaneProps) {
  const view = useGitView(p.scope);
  const worktree = view.worktree ?? p.session.worktreePath;
  switch (view.tab) {
    case "changes":
      return <DiffPane scope={p.scope} nodeId={p.nodeId} workspace={p.workspace} worktree={worktree} />;
    case "worktrees":
      return <WorktreesView {...p} worktree={worktree} />;
    case "graph":
      return <CommitGraphView {...p} worktree={worktree} />;
  }
}
