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
  /** The file awaits review: it shows as an inline diff against its baseline, with the hunks' actions. */
  reviewing: boolean;
  /** The review's rev; the file is read again when it changes and the tab has nothing unsaved. */
  reviewRev: number;
  /** Shown instead of the editor for what it does not edit: a binary file, one longer than ReadFile returns. */
  fallback: ReactNode;
  onQuote: (quote: EditorQuote) => void;
}

/** The open files' models, which outlive the tabs' components. */
export interface EditorModels {
  /** Whether the file has edits that were not saved. */
  useDirty(wsKey: string, path: string): boolean;
  dirtyPaths(wsKey: string): string[];
  /** Writes the file to the node; rejects as WriteFile does. */
  save(wsKey: string, path: string): Promise<void>;
  /** Drops the file's model and what was not saved of it. */
  close(wsKey: string, path: string): void;
}
