import { useImperativeHandle, useLayoutEffect, useMemo, useRef, useState, type Ref } from "react";

import type { GetReviewFileResponse } from "@trizano/proto/node/v1/review";

import type { DiffLine } from "~/lib/diff";
import { langOf } from "~/lib/fileIcon";
import { renderTokens, useHighlightedTokens } from "~/lib/highlight";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { hunkWordDiffs, overlayRanges, renderDiffSpans } from "~/lib/wordDiff";

import type { ReviewBlock } from "./hunks";

export interface ReviewCodeHandle {
  /** False if the first activation only brought the selection into view. */
  ensureVisible(): boolean;
}

interface Props {
  ref: Ref<ReviewCodeHandle>;
  path: string;
  pair: GetReviewFileResponse;
  rows: DiffLine[];
  blocks: ReviewBlock[];
  active: number;
  compact: boolean;
  onSelect(index: number): void;
  onEdit?(line: number): void;
  onQuote?(text: string, start: number, end: number): void;
}

/** Contiguous rows remain one target even if two changes share context. */
function layout(rows: DiffLine[], blocks: ReviewBlock[], compact: boolean) {
  const lines: { row?: DiffLine; block: number; line: number }[] = [];
  const offsets: number[] = [];
  let block = 0;
  let line = 1;
  for (const [index, row] of rows.entries()) {
    if (blocks[block]?.end === index) block++;
    const current = blocks[block];
    if (current?.start === index) offsets.push(lines.length);
    if (row.new !== undefined) line = row.new;
    if (compact && row.kind === "ctx" && index >= (blocks[block - 1]?.end ?? -3) + 3 && index < (current?.start ?? Infinity) - 3) {
      if (!lines.length || lines.at(-1)?.row) lines.push({ block: -1, line });
      continue;
    }
    const selected = row.kind === "ctx" ? -1 : block;
    lines.push({ row, block: selected, line: row.new ?? current?.line ?? line });
  }
  return { lines, offsets };
}

/** A read-only view of the two disk snapshots, independent of the source model and undo stack. */
export function ReviewCode({ ref, path, pair, rows, blocks, active, compact, onSelect, onEdit, onQuote }: Props) {
  const box = useRef<HTMLDivElement>(null);
  const [scroll, setScroll] = useState({ top: 0, height: 800 });
  const [quote, setQuote] = useState<{ text: string; start: number; end: number }>();
  const { lines, offsets } = useMemo(() => layout(rows, blocks, compact), [rows, blocks, compact]);
  const fontSize = useSetting("codeFontSize");
  const rowHeight = Math.ceil(fontSize * 1.55);
  const lang = pair.baseText.length + pair.text.length < 512 * 1024 ? langOf(path) : undefined;
  const original = useHighlightedTokens(pair.baseText, lang);
  const saved = useHighlightedTokens(pair.text, lang);
  const wordDiff = useSetting("diffWordDiff");
  const wordRanges = useMemo(
    () => wordDiff && rows.length < 10000 ? hunkWordDiffs([{ header: "", raw: "", lines: rows }]) : undefined,
    [wordDiff, rows],
  );

  const block = blocks[active];
  const ensureVisible = () => {
    const host = box.current;
    if (!host || !block) return false;
    const start = offsets[active]! * rowHeight;
    const end = start + (block.end - block.start) * rowHeight;
    if (start < host.scrollTop + host.clientHeight && end > host.scrollTop) return true;
    host.scrollTop = Math.max(0, start - host.clientHeight / 3);
    return false;
  };
  useImperativeHandle(ref, () => ({ ensureVisible }));
  useLayoutEffect(() => {
    const host = box.current!;
    const measure = () => setScroll({ top: host.scrollTop, height: host.clientHeight });
    const observer = new ResizeObserver(measure);
    observer.observe(host);
    measure();
    return () => observer.disconnect();
  }, []);
  useLayoutEffect(() => {
    ensureVisible();
    setQuote(undefined);
  }, [active, lines, rowHeight]);

  const readSelection = () => {
    const selection = window.getSelection();
    const range = selection?.rangeCount ? selection.getRangeAt(0) : null;
    if (!range || range.collapsed || !box.current?.contains(range.commonAncestorContainer)) {
      setQuote(undefined);
      return;
    }
    const rowLine = (node: Node) =>
      Number((node instanceof Element ? node : node.parentElement)?.closest<HTMLElement>("[data-line]")?.dataset.line);
    const start = rowLine(range.startContainer);
    const end = rowLine(range.endContainer);
    if (start && end) setQuote({ text: selection!.toString(), start, end });
  };

  const first = Math.max(0, Math.floor(scroll.top / rowHeight) - 25);
  const last = Math.ceil((scroll.top + scroll.height) / rowHeight) + 25;
  return (
    <div className="relative min-h-0 flex-1">
      <div
        ref={box}
        className="pane-scroll size-full overflow-auto font-mono whitespace-pre"
        style={{ fontSize, lineHeight: rowHeight + "px" }}
        onScroll={(e) => setScroll({ top: e.currentTarget.scrollTop, height: e.currentTarget.clientHeight })}
        onMouseUp={onQuote && readSelection}
      >
        <div style={{ height: lines.length * rowHeight, paddingTop: first * rowHeight }} className="w-max min-w-full">
          {lines.slice(first, last).map(({ row, block: index, line }, i) => {
            if (!row) return <div key={first + i} className="select-none bg-accent/50 ps-12 text-muted-foreground">⋯</div>;
            const tokens = (row.new ? saved[row.new - 1] : original[row.old! - 1]) ?? [];
            const ranges = wordRanges?.get(row);
            const html = ranges && row.kind !== "ctx" ? renderDiffSpans(overlayRanges(tokens, ranges), row.kind) : renderTokens(tokens);
            const selected = index >= 0 && index === active;
            return (
              <div
                key={first + i}
                data-line={line}
                data-active={selected || undefined}
                className={cn("flex", row.kind === "add" && "bg-diff-addition", row.kind === "del" && "bg-diff-deletion")}
                style={{ height: rowHeight }}
                onClick={() => index >= 0 && onSelect(index)}
                onDoubleClick={() => onEdit?.(line)}
              >
                <span className={cn(
                  "sticky left-0 me-3 inline-flex w-[13ch] shrink-0 justify-end gap-2 border-l-[3px] bg-background/90 text-muted-foreground tabular-nums select-none",
                  selected ? "border-primary" : "border-transparent",
                )}>
                  <span className="w-[5ch] text-right">{row.old}</span>
                  <span className="w-[5ch] text-right">{row.new}</span>
                  <span className="w-[1ch]">{row.kind === "del" ? "−" : row.kind === "add" ? "+" : ""}</span>
                </span>
                <span className="shiki" dangerouslySetInnerHTML={{ __html: html }} />
                {row.noNewline && <span className="ms-3 select-none text-muted-foreground" title="末尾无换行符">⏎̸</span>}
              </div>
            );
          })}
        </div>
      </div>
      {quote && onQuote && (
        <button
          type="button"
          className="absolute top-2 right-4 rounded-md border bg-popover px-2 py-1 text-xs shadow-panel-sm"
          onMouseDown={(event) => event.preventDefault()}
          onClick={() => onQuote(quote.text, quote.start, quote.end)}
        >
          添加到对话
        </button>
      )}
    </div>
  );
}
