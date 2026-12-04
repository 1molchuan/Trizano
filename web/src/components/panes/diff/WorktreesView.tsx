// Placeholder until its package lands (docs/plans/issue6-git-worktree.md).

import { GitBranchIcon } from "lucide-react";

import { GitTabs } from "~/components/panes/diff/GitTabs";
import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneFrame } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";

export function WorktreesView({ scope }: PaneProps & { worktree: string }) {
  return (
    <PaneFrame scope={scope} kind="diff" title="Git" tabs={<GitTabs scope={scope} tab="worktrees" />}>
      <PaneEmpty icon={GitBranchIcon}>Worktrees 视图尚未实现</PaneEmpty>
    </PaneFrame>
  );
}
