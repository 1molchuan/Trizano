// The editor's entry for the rest of the app. Importing this file must not
// load Monaco: the editor itself comes in a chunk of its own on first use.
// Placeholder until P1-B (docs/ide.md §13) lands.

import type { JSX } from "react";

import type { EditorModels, EditorTabProps } from "~/components/editor/types";

export type { EditorModels, EditorQuote, EditorTabProps } from "~/components/editor/types";

export function EditorTab({ fallback }: EditorTabProps): JSX.Element {
  return <>{fallback}</>;
}

export const editorModels: EditorModels = {
  useDirty: () => false,
  dirtyPaths: () => [],
  save: async () => {},
  close: () => {},
};
