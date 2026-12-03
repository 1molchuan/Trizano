// Compact Cursor-style file tabs for FilesPane: each tab observes its own
// unsaved state via editorModels.useDirty (a dot in the close slot that turns
// into a close button on hover) and shows "+N −M" when awaiting review.

import { XIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import type { ReviewFile } from "@molchuan/proto/node/v1/review";

import { editorModels } from "~/components/editor";
import { baseName } from "~/components/panes/files/files";
import { fileIcon } from "~/lib/fileIcon";
import { isExternalPath } from "~/lib/paths";
import { cn } from "~/lib/utils";

const FADE = 24;

function fade(start: boolean, end: boolean): string | undefined {
  if (!start && !end) return undefined;
  return `linear-gradient(to right, ${start ? "transparent" : "#000"}, #000 ${FADE}px, #000 calc(100% - ${FADE}px), ${end ? "transparent" : "#000"})`;
}

export function FileTabs(props: {
  wsKey: string;
  tabs: string[];
  active: string | null;
  editingPath?: string | null;
  reviewFiles: ReadonlyMap<string, ReviewFile>;
  onSelect: (path: string) => void;
  onClose: (path: string) => void;
}) {
  const list = useRef<HTMLDivElement>(null);
  const [more, setMore] = useState({ start: false, end: false });
  const measure = () => {
    const strip = list.current!;
    setMore({ start: strip.scrollLeft > 0, end: strip.scrollLeft + strip.clientWidth < strip.scrollWidth - 1 });
  };
  useEffect(() => {
    const observer = new ResizeObserver(measure);
    observer.observe(list.current!);
    return () => observer.disconnect();
  }, []);
  useEffect(() => {
    const strip = list.current!;
    const tab = strip.querySelector("[data-selected]")?.getBoundingClientRect();
    if (!tab) return;
    const box = strip.getBoundingClientRect();
    const past = tab.right + FADE - box.right;
    const before = tab.left - FADE - box.left;
    strip.scrollLeft += past > 0 ? past : Math.min(0, before);
    measure();
  }, [props.active, props.tabs.length]);

  return (
    <div
      ref={list}
      role="tablist"
      aria-label="打开的文件"
      className="me-1 flex min-w-0 flex-1 items-center gap-0.5 overflow-x-auto [scrollbar-width:none]"
      style={{ maskImage: fade(more.start, more.end) }}
      onScroll={measure}
      onWheel={(e) => {
        if (e.deltaY !== 0 && e.deltaX === 0) e.currentTarget.scrollLeft += e.deltaY;
      }}
    >
      {props.tabs.map((path) => (
        <FileTab
          key={path}
          wsKey={props.wsKey}
          path={path}
          selected={path === props.active}
          editing={path === props.editingPath}
          reviewFile={props.reviewFiles.get(path)}
          onSelect={props.onSelect}
          onClose={props.onClose}
        />
      ))}
    </div>
  );
}

function FileTab({
  wsKey,
  path,
  selected,
  editing,
  reviewFile,
  onSelect,
  onClose,
}: {
  wsKey: string;
  path: string;
  selected: boolean;
  editing: boolean;
  reviewFile: ReviewFile | undefined;
  onSelect: (path: string) => void;
  onClose: (path: string) => void;
}) {
  const dirty = editorModels.useDirty(wsKey, path) && !isExternalPath(path);
  const Icon = fileIcon(path);
  const name = baseName(path);
  const hasStats = reviewFile !== undefined && (reviewFile.added > 0 || reviewFile.removed > 0);

  return (
    <div
      data-selected={selected || undefined}
      onAuxClick={(e) => e.button === 1 && onClose(path)}
      className={cn(
        "group/ftab flex h-7 shrink-0 items-center gap-1 rounded-md ps-2 pe-0.5 text-[13px] transition-colors",
        selected ? "bg-selected text-foreground" : "text-subtle hover:bg-accent hover:text-foreground",
      )}
    >
      <button
        type="button"
        role="tab"
        aria-selected={selected}
        title={path}
        onClick={() => onSelect(path)}
        className="flex min-w-0 cursor-pointer items-center gap-1.5 pe-0.5 outline-none focus-visible:underline"
      >
        <Icon className="size-3.5 shrink-0 opacity-80" />
        <span className="max-w-44 truncate">{name}</span>
        {editing && (
          <span
            aria-label="智能体正在修改"
            title="智能体正在修改"
            className="size-1.5 shrink-0 rounded-full bg-clay status-pulse"
          />
        )}
        {hasStats && (
          <span className="inline-flex shrink-0 items-center gap-1 font-mono text-[11px] tabular-nums">
            {reviewFile.added > 0 && <span className="text-diff-addition-foreground">+{reviewFile.added}</span>}
            {reviewFile.removed > 0 && <span className="text-diff-deletion-foreground">−{reviewFile.removed}</span>}
          </span>
        )}
      </button>
      <button
        type="button"
        aria-label={`关闭 ${name}`}
        onClick={() => onClose(path)}
        className={cn(
          "flex size-5 shrink-0 cursor-pointer items-center justify-center rounded hover:bg-accent [&_svg]:size-3",
          dirty
            ? "text-foreground/75"
            : selected
              ? "opacity-60 hover:opacity-100"
              : "opacity-0 group-hover/ftab:opacity-60 hover:opacity-100 focus-visible:opacity-100",
        )}
      >
        {dirty && <span aria-label="未保存" className="size-1.5 rounded-full bg-foreground/75 group-hover/ftab:hidden group-focus-within/ftab:hidden" />}
        <XIcon className={cn(dirty && "hidden group-hover/ftab:block group-focus-within/ftab:block")} />
      </button>
    </div>
  );
}
