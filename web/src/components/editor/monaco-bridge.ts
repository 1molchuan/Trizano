// Connects a mounted Monaco code editor to the lazy-safe activeEditor bridge.

import { panes } from "~/state/panes";

import { registerActiveEditor, type EditorStatus } from "./bridge";
import { modelPool, type ModelEntry } from "./models";
import { ensureLanguageId, monaco } from "./monaco";

export function bindActiveEditor(
  wsKey: string,
  path: string,
  editor: monaco.editor.IStandaloneCodeEditor,
  entry: ModelEntry<monaco.editor.ITextModel>,
): { dispose(): void } {
  const model = entry.model;
  // Behind a full Markdown preview the editor cannot take the focus: the source shows first.
  const onceShown = (run: () => void) => {
    if (!panes.showSource(wsKey, path)) return run();
    requestAnimationFrame(() => editor.getModel() === model && run());
  };
  const readStatus = (): EditorStatus => {
    const pos = editor.getPosition() ?? { lineNumber: 1, column: 1 };
    const opts = model.getOptions();
    return {
      wsKey,
      path,
      line: pos.lineNumber,
      column: pos.column,
      tabSize: opts.tabSize,
      insertSpaces: opts.insertSpaces,
      eol: model.getEndOfLineSequence() === monaco.editor.EndOfLineSequence.CRLF ? "CRLF" : "LF",
      language: model.getLanguageId(),
    };
  };

  const reg = registerActiveEditor({
    status: readStatus,
    trigger(actionId) {
      onceShown(() => {
        editor.focus();
        const action = editor.getAction(actionId);
        if (action) void action.run();
        else editor.trigger("menu", actionId, null);
      });
    },
    setIndentation(opts) {
      model.updateOptions(opts);
      reg.notify();
    },
    setEol(eol) {
      model.pushEOL(eol === "CRLF" ? monaco.editor.EndOfLineSequence.CRLF : monaco.editor.EndOfLineSequence.LF);
      reg.notify();
    },
    async setLanguage(langId) {
      const loaded = await ensureLanguageId(langId);
      modelPool.setLanguageOverride(wsKey, path, loaded);
      if (!entry.model.isDisposed()) monaco.editor.setModelLanguage(entry.model, loaded);
      if (entry.baseModel && !entry.baseModel.isDisposed()) monaco.editor.setModelLanguage(entry.baseModel, loaded);
      reg.notify();
    },
    revealPosition(line, column = 1) {
      const clamped = Math.max(1, Math.min(line, model.getLineCount()));
      const col = Math.max(1, Math.min(column, model.getLineMaxColumn(clamped)));
      onceShown(() => {
        editor.setPosition({ lineNumber: clamped, column: col });
        editor.revealLineInCenter(clamped);
        editor.focus();
      });
    },
  });

  const subs = [
    editor.onDidChangeCursorPosition(() => reg.notify()),
    model.onDidChangeOptions(() => reg.notify()),
    model.onDidChangeLanguage(() => reg.notify()),
    model.onDidChangeContent(() => reg.notify()),
  ];

  return {
    dispose() {
      for (const s of subs) s.dispose();
      reg.dispose();
    },
  };
}
