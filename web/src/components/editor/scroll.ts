// The editor's scroll position as lines of its text, for a view beside it
// that scrolls along.

import { monaco } from "./monaco";
import type { EditorScroll } from "./types";

export function editorScroll(editor: monaco.editor.ICodeEditor): EditorScroll {
  // While the editor is taken down it has no model, and still tells of a last scroll.
  const lineCount = () => editor.getModel()?.getLineCount() ?? 1;
  // Where a line starts; past the last one, the end of the text.
  const lineTop = (line: number) =>
    line <= lineCount() ? editor.getTopForLineNumber(line) : editor.getTopForLineNumber(lineCount()) + editor.getOption(monaco.editor.EditorOption.lineHeight);

  return {
    lineCount,
    metrics: () => ({ top: editor.getScrollTop(), height: editor.getScrollHeight(), view: editor.getLayoutInfo().height }),
    lineAt(y) {
      let low = 1;
      let high = lineCount();
      while (low < high) {
        const mid = Math.ceil((low + high) / 2);
        if (lineTop(mid) <= y) low = mid;
        else high = mid - 1;
      }
      const top = lineTop(low);
      const height = lineTop(low + 1) - top;
      return low + (height > 0 ? Math.max(0, Math.min(1, (y - top) / height)) : 0);
    },
    topOf(line) {
      const whole = Math.floor(line);
      const top = lineTop(whole);
      return top + (lineTop(whole + 1) - top) * (line - whole);
    },
    scrollTo: (top) => editor.setScrollTop(top, monaco.editor.ScrollType.Immediate),
    onScroll(listener) {
      const sub = editor.onDidScrollChange((e) => e.scrollTopChanged && listener());
      return () => sub.dispose();
    },
    onContentResize(listener) {
      const sub = editor.onDidContentSizeChange((e) => e.contentHeightChanged && listener());
      return () => sub.dispose();
    },
    onViewResize(listener) {
      const sub = editor.onDidLayoutChange(listener);
      return () => sub.dispose();
    },
  };
}
