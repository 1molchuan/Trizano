// The editor's entry for the rest of the app. Importing this file must not
// load Monaco: the editor itself comes in a chunk of its own on first use.

import { lazy, Suspense, type JSX } from "react";

import { editorModels } from "~/components/editor/models";
import type { EditorTabProps } from "~/components/editor/types";

export type { EditorModels, EditorQuote, EditorTabProps, RejectedHunk } from "~/components/editor/types";
export { editorModels };

const LazyEditorView = lazy(() => import("~/components/editor/EditorView"));

export function EditorTab(props: EditorTabProps): JSX.Element {
  return (
    <Suspense fallback={props.fallback}>
      <LazyEditorView {...props} />
    </Suspense>
  );
}
