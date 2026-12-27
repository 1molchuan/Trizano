// The contract between the editor (Monaco, loaded on first use) and the
// panes that show it. docs/ide.md §13 tells who implements which side.

import type { ReactNode } from "react";

/** Lines of a file a person picked to quote in the composer. */
export interface EditorQuote {
  path: string;
  /** 1-based, both included. */
  startLine: number;
  endLine: number;
  text: string;
}

/** A rejected diff hunk to attach to the composer so the user can explain why. */
export interface RejectedHunk {
  path: string;
  /** 1-based, both included. */
  startLine: number;
  endLine: number;
  /** Baseline lines restored on disk (empty for a pure addition). */
  original: string;
  /** Agent lines that were rejected (empty for a pure deletion). */
  modified: string;
}

export interface EditorTabProps {
  nodeId: string;
  /** The workspace's resource name, as the node's FileService takes it. */
  workspace: string;
  /** Tells the workspaces of every node apart; the models are kept under it. */
  wsKey: string;
  /** Relative to the workspace's directory. */
  path: string;
  /** A line to reveal, and a nonce that changes when the same line is asked for again. */
  line?: number;
  lineNonce?: number;
  /** Bumped when following or jumping to a file without a line, so review mode scrolls to its first hunk. */
  revealHunkNonce?: number;
  /** The file awaits review: it shows as an inline diff against its baseline, with the hunks' actions. */
  reviewing: boolean;
  /** The review's rev; the file is read again when it changes and the tab has nothing unsaved. */
  reviewRev: number;
  /** Shown instead of the editor for what it does not edit: a binary file, one longer than ReadFile returns. */
  fallback: ReactNode;
  onQuote: (quote: EditorQuote) => void;
  /** True when another workspace file also awaits review (shows "下一个文件" in the review bar). */
  hasNextReviewFile?: boolean;
  /** Opens the next file awaiting review in list order. */
  onNextReviewFile?: () => void;
  /** Called after "拒绝并说明原因" rejects a hunk so the caller can quote it and focus the composer. */
  onRejectWithReason?: (hunk: RejectedHunk) => void;
  /** Called when the user types in the editor. */
  onUserEdit?: () => void;
  /** Called with the cursor's 1-based line and column when the editor shows and whenever the cursor moves. */
  onCursor?: (line: number, column: number) => void;
  /** Called with the editor's scroll position once it shows the file where it was left, and with null when it goes. */
  onScroller?: (scroller: EditorScroll | null) => void;
}

/** Where the editor is scrolled to, for a view that scrolls along. Lines are 1-based and may be fractional. */
export interface EditorScroll {
  lineCount(): number;
  /** In px: the scroll position, the height of the content and that of the view. */
  metrics(): { top: number; height: number; view: number };
  /** The line at y px from the top of the content. */
  lineAt(y: number): number;
  topOf(line: number): number;
  scrollTo(top: number): void;
  onScroll(listener: () => void): () => void;
  /** Called when the content changes its height. */
  onContentResize(listener: () => void): () => void;
  /** Called when the view changes its size. */
  onViewResize(listener: () => void): () => void;
}

/** The open files' models, which outlive the tabs' components. */
export interface EditorModels {
  /** Whether the file has edits that were not saved. */
  useDirty(wsKey: string, path: string): boolean;
  dirtyPaths(wsKey: string): string[];
  /** Whether the file is open in the editor, its text there. */
  useOpen(wsKey: string, path: string): boolean;
  /** The text of a file open in the editor, following edits with a short delay. */
  useText(wsKey: string, path: string): string;
  /** Whether the file changed on disk under unsaved edits. */
  useConflicted(wsKey: string, path: string): boolean;
  /** Writes the file to the node; rejects as WriteFile does. */
  save(wsKey: string, path: string): Promise<void>;
  /** Subscribes to successful file saves across the workspace model pool. */
  onSaved(listener: (wsKey: string, path: string) => void): () => void;
  /** 1-based line the cursor is on, or 0 when the model is not open. */
  cursorLine(wsKey: string, path: string): number;
  /** Drops the file's model and what was not saved of it. */
  close(wsKey: string, path: string): void;
}
