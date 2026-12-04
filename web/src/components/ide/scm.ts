// Pure SCM helpers for the IDE's source control view: splitting git status
// entries into staged and unstaged groups and mapping GitChange to badges.

import { GitChange, type GitFile } from "@molchuan/proto/node/v1/git";

export type ScmChange = Exclude<GitChange, GitChange.UNSPECIFIED>;

export interface ScmEntry {
  file: GitFile;
  change: ScmChange;
}

export interface ScmBadge {
  letter: string;
  color: string;
  label: string;
}

const BADGES: Record<ScmChange, ScmBadge> = {
  [GitChange.MODIFIED]: { letter: "M", color: "text-warning-foreground", label: "已修改" },
  [GitChange.ADDED]: { letter: "A", color: "text-success-foreground", label: "新增" },
  [GitChange.DELETED]: { letter: "D", color: "text-destructive-foreground", label: "已删除" },
  [GitChange.RENAMED]: { letter: "R", color: "text-info-foreground", label: "已重命名" },
  [GitChange.COPIED]: { letter: "C", color: "text-info-foreground", label: "已复制" },
  [GitChange.TYPE_CHANGED]: { letter: "T", color: "text-warning-foreground", label: "类型变更" },
  [GitChange.UNTRACKED]: { letter: "U", color: "text-success-foreground", label: "未跟踪" },
  [GitChange.CONFLICTED]: { letter: "!", color: "text-destructive-foreground", label: "冲突" },
};

/** Maps a non-empty GitChange to its single-letter SCM status badge, color and Chinese label. */
export function scmBadge(change: ScmChange): ScmBadge {
  return BADGES[change];
}

/** Splits GitStatus.files into staged and unstaged SCM rows; a file changed in both appears in both. */
export function splitScmFiles(files: readonly GitFile[]): { staged: ScmEntry[]; unstaged: ScmEntry[] } {
  const staged: ScmEntry[] = [];
  const unstaged: ScmEntry[] = [];
  for (const file of files) {
    if (file.staged !== GitChange.UNSPECIFIED) staged.push({ file, change: file.staged });
    if (file.unstaged !== GitChange.UNSPECIFIED) unstaged.push({ file, change: file.unstaged });
  }
  return { staged, unstaged };
}

/** Paths to pass to UnstageFiles for a staged file: includes fromPath on renames so the index drops the old entry too. */
export function unstagePaths(file: Pick<GitFile, "path" | "fromPath">): string[] {
  return file.fromPath ? [file.fromPath, file.path] : [file.path];
}
