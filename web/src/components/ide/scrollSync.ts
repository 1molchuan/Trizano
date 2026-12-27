// Keeps the Markdown preview and the editor beside it at the same place of
// the text, whichever of the two is scrolled.

import { useEffect, useRef } from "react";

import type { EditorScroll } from "~/components/editor";

/** Where a source line starts in the preview, in px from the top of its content. */
export interface LinePoint {
  line: number;
  top: number;
}

/** Interpolates between points ascending in both line and top. */
function interpolate(points: readonly LinePoint[], from: "line" | "top", to: "line" | "top", value: number): number {
  let low = 0;
  let high = points.length - 1;
  while (low < high - 1) {
    const mid = (low + high) >> 1;
    if (points[mid]![from] <= value) low = mid;
    else high = mid;
  }
  const a = points[low]!;
  const b = points[high]!;
  const span = b[from] - a[from];
  const part = span > 0 ? Math.max(0, Math.min(1, (value - a[from]) / span)) : 0;
  return a[to] + (b[to] - a[to]) * part;
}

/** The points of the blocks that carry their source line, with the text's two ends. */
function measure(el: HTMLElement, lineCount: number): LinePoint[] {
  const points: LinePoint[] = [{ line: 1, top: 0 }];
  const origin = el.getBoundingClientRect().top - el.scrollTop;
  for (const block of el.querySelectorAll<HTMLElement>("[data-line]")) {
    const point = { line: Number(block.dataset.line), top: block.getBoundingClientRect().top - origin };
    const last = points.at(-1)!;
    // Footnotes stand at the end wherever they were written.
    if (point.line > last.line && point.top >= last.top) points.push(point);
  }
  points.push({ line: Math.max(lineCount, points.at(-1)!.line) + 1, top: Math.max(el.scrollHeight, points.at(-1)!.top) });
  return points;
}

interface Metrics {
  top: number;
  height: number;
  view: number;
}

// The place kept level moves from the top of the view to its bottom as the
// text is scrolled through, so both sides reach their ends together.
const placeOf = ({ top, height, view }: Metrics) => (height > view ? (top * height) / (height - view) : 0);
const scrollFor = (place: number, { height, view }: Metrics) => (height > view ? (place * (height - view)) / height : 0);

/** Scrolls editor and preview together; the returned function is to be called once the preview shows another text. */
export function useScrollSync(editor: EditorScroll | null, preview: HTMLElement | null): () => void {
  const refresh = useRef<() => void>(() => {});

  useEffect(() => {
    if (!editor || !preview) return;
    // The side last scrolled by the reader, which the other one follows when the layout changes,
    // and the line the preview was scrolled to when that is it.
    let lead: "editor" | "preview" = "editor";
    let held = 1;
    let points: LinePoint[] | undefined;
    let moving = false;
    // Where each side was put, to tell the scrolling done here from the reader's.
    let editorAt = NaN;
    let previewAt = NaN;

    const previewMetrics = (): Metrics => ({ top: preview.scrollTop, height: preview.scrollHeight, view: preview.clientHeight });
    const linePoints = () => (points ??= measure(preview, editor.lineCount()));

    const movePreview = () => {
      const line = lead === "editor" ? editor.lineAt(placeOf(editor.metrics())) : held;
      preview.scrollTop = scrollFor(interpolate(linePoints(), "line", "top", line), previewMetrics());
      previewAt = preview.scrollTop;
    };
    const moveEditor = () => {
      moving = true;
      editor.scrollTo(scrollFor(editor.topOf(Math.min(held, editor.lineCount() + 1)), editor.metrics()));
      moving = false;
      editorAt = editor.metrics().top;
    };
    const onEditorScroll = () => {
      if (moving || Math.abs(editor.metrics().top - editorAt) <= 1) return;
      editorAt = NaN;
      lead = "editor";
      movePreview();
    };
    const onPreviewScroll = () => {
      if (Math.abs(preview.scrollTop - previewAt) <= 1) return;
      previewAt = NaN;
      lead = "preview";
      held = interpolate(linePoints(), "top", "line", placeOf(previewMetrics()));
      moveEditor();
    };
    const relayout = () => {
      points = undefined;
      movePreview();
    };

    refresh.current = relayout;
    const offScroll = editor.onScroll(onEditorScroll);
    const offContent = editor.onContentResize(() => lead === "editor" && movePreview());
    // The lines wrap anew at another width; the editor has them in place a frame later.
    let frame = 0;
    const offView = editor.onViewResize(() => {
      cancelAnimationFrame(frame);
      frame = requestAnimationFrame(() => (lead === "editor" ? movePreview() : moveEditor()));
    });
    preview.addEventListener("scroll", onPreviewScroll, { passive: true });
    // Images, highlighted code and the split's width change where the blocks are.
    const observer = new ResizeObserver(relayout);
    observer.observe(preview);
    observer.observe(preview.firstElementChild!);
    return () => {
      refresh.current = () => {};
      offScroll();
      offContent();
      offView();
      cancelAnimationFrame(frame);
      preview.removeEventListener("scroll", onPreviewScroll);
      observer.disconnect();
    };
  }, [editor, preview]);

  const stable = useRef(() => refresh.current());
  return stable.current;
}
