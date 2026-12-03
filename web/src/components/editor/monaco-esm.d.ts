declare module "monaco-esm/editor/editor.api.js" {
  export {
    CancellationTokenSource,
    Emitter,
    KeyCode,
    KeyMod,
    MarkerSeverity,
    MarkerTag,
    Position,
    Range,
    Selection,
    SelectionDirection,
    Token,
    Uri,
    editor,
    languages,
  } from "monaco-editor";
}

declare module "monaco-esm/editor/editor.worker.js?worker" {
  const EditorWorker: { new (): Worker };
  export default EditorWorker;
}

declare module "monaco-esm/languages/definitions/*" {
  import type { languages } from "monaco-editor";
  export const conf: languages.LanguageConfiguration;
}

declare module "monaco-esm/*" {}
