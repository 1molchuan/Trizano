import { QuoteIcon, XIcon } from "lucide-react";

import { annotationExcerpt, type TextAnnotation } from "~/lib/annotations";

/**
 * Numbered quote & annotation chips docked above the composer.
 * Hovering highlights the source message; clicking scrolls directly to it.
 */
export function AnnotationDock({
  annotations,
  onJump,
  onHover,
  onRemove,
  onClear,
}: {
  annotations: TextAnnotation[];
  onJump: (itemId: string) => void;
  onHover: (itemId: string | undefined) => void;
  onRemove: (id: string) => void;
  onClear: () => void;
}) {
  if (annotations.length === 0) return null;

  return (
    <div aria-label="已添加的引用与批注" className="mb-1.5 flex flex-wrap items-center gap-1.5">
      {annotations.map((ann, idx) => (
        <div
          key={ann.id}
          onMouseEnter={() => onHover(ann.itemId)}
          onMouseLeave={() => onHover(undefined)}
          className="glass-surface inline-flex max-w-full items-center gap-1.5 rounded-lg border border-border/80 py-1 ps-2 pe-1 text-xs shadow-2xs"
        >
          <button
            type="button"
            onClick={() => onJump(ann.itemId)}
            title={ann.note ? `引用：${ann.quote}\n批注：${ann.note}` : ann.quote}
            className="inline-flex min-w-0 cursor-pointer items-center gap-1.5 text-left"
          >
            <span className="inline-flex size-4 shrink-0 items-center justify-center rounded-full bg-clay/15 font-semibold text-[10px] text-clay-foreground tabular-nums">
              {idx + 1}
            </span>
            <QuoteIcon className="size-3 shrink-0 text-muted-foreground" />
            <span className="max-w-40 truncate text-foreground/90">{annotationExcerpt(ann.quote, 36)}</span>
            {ann.note && (
              <span className="max-w-36 truncate rounded bg-accent px-1.5 py-0.5 text-[11px] text-muted-foreground">
                {ann.note}
              </span>
            )}
          </button>
          <button
            type="button"
            aria-label={`移除引用 #${idx + 1}`}
            onClick={() => onRemove(ann.id)}
            className="flex size-5 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-accent hover:text-foreground"
          >
            <XIcon className="size-3" />
          </button>
        </div>
      ))}
      {annotations.length > 1 && (
        <button
          type="button"
          onClick={onClear}
          className="cursor-pointer rounded px-1.5 py-0.5 text-[11px] text-muted-foreground hover:bg-accent hover:text-foreground"
        >
          清空引用
        </button>
      )}
    </div>
  );
}
