// The editor's entry for the rest of the app. Importing this file must not
// load Monaco: the editor itself comes in a chunk of its own on first use.

import { lazy, Suspense, type JSX } from "react";

import { activeEditor, useEditorStatus, type EditorStatus, type EolKind } from "~/components/editor/bridge";
import { EDITOR_LANGUAGES, languageLabel, type EditorLanguage } from "~/components/editor/language";
import { editorModels } from "~/components/editor/models";
import type { EditorTabProps } from "~/components/editor/types";

export type { EditorModels, EditorQuote, EditorScroll, EditorTabProps, RejectedHunk } from "~/components/editor/types";
export type { EditorLanguage, EditorStatus, EolKind };
export { activeEditor, EDITOR_LANGUAGES, editorModels, languageLabel, useEditorStatus };

const LazyEditorView = lazy(() => import("~/components/editor/EditorView"));

export function EditorTab(props: EditorTabProps): JSX.Element {
  return (
    <Suspense fallback={props.fallback}>
      <LazyEditorView {...props} />
    </Suspense>
  );
}
