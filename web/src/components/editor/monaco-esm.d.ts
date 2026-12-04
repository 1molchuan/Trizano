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

declare module "monaco-esm/language/json/json.worker.js?worker" {
  const JsonWorker: { new (): Worker };
  export default JsonWorker;
}

declare module "monaco-esm/language/json/monaco.contribution.js" {
  export interface JsonDefaults {
    readonly modeConfiguration: Record<string, boolean>;
    setModeConfiguration(config: Record<string, boolean>): void;
    setDiagnosticsOptions(options: {
      validate?: boolean;
      allowComments?: boolean;
      comments?: "error" | "warning" | "ignore";
      trailingCommas?: "error" | "warning" | "ignore";
      schemaValidation?: "error" | "warning" | "ignore";
      enableSchemaRequest?: boolean;
      schemas?: Array<{ uri: string; fileMatch?: string[]; schema?: Record<string, unknown> }>;
    }): void;
  }
  export const jsonDefaults: JsonDefaults;
}

declare module "monaco-esm/languages/features/json/jsonMode.js" {
  import type { JsonDefaults } from "monaco-esm/language/json/monaco.contribution.js";
  export function setupMode(defaults: JsonDefaults): { dispose(): void };
}

declare module "monaco-esm/languages/definitions/*" {
  import type { languages } from "monaco-editor";
  export const conf: languages.LanguageConfiguration;
}

declare module "monaco-esm/*" {}
