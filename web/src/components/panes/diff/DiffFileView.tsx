// One file of the diff pane: a sticky header, then its hunks unified or side
// by side. After t3code apps/web/src/components/DiffPanel.tsx (MIT, see
// web/LICENSE-t3code), drawn the Claude Desktop way.

import { ChevronRightIcon, FileTextIcon, SquareArrowOutUpRightIcon } from "lucide-react";
import { Fragment, useMemo } from "react";

import { PaneButton } from "~/components/panes/PaneFrame";
import { DiffStat } from "~/components/session/timeline/DiffView";
import { splitRows, type DiffFile, type DiffLine } from "~/lib/diff";
import { fileIcon, langOf } from "~/lib/fileIcon";
import { useHighlightedLines } from "~/lib/highlight";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";

/** Past this many changed lines a file is shown plain. */
const HIGHLIGHT_MAX = 2000;

const BADGE = {
  modified: ["M", "text-warning-foreground", "已修改"],
  added: ["A", "text-success-foreground", "新增"],
  deleted: ["D", "text-destructive-foreground", "已删除"],
  renamed: ["R", "text-info-foreground", "已重命名"],
  untracked: ["U", "text-muted-foreground", "未跟踪"],
} as const;

const NUMBER = "min-w-10 select-none pe-2 text-end text-muted-foreground/70 tabular-nums";
const LINE_BG = { add: "bg-diff-addition", del: "bg-diff-deletion", ctx: "" } as const;
const SIGN = { add: "+", del: "−", ctx: "" } as const;
const SIGN_COLOR = { add: "text-(--diff-addition-sign)", del: "text-(--diff-deletion-sign)", ctx: "" } as const;

export interface DiffFileProps {
  file: DiffFile;
  /** The path as shown: relative to the workspace when inside it. */
  shown: string;
  untracked: boolean;
  collapsed: boolean;
  split: boolean;
  editorTitle: string;
  onToggle(): void;
  /** Absent for a deleted file. */
  onOpenFile?: () => void;
  onOpenEditor?: () => void;
}

export function DiffFileView(p: DiffFileProps) {
  const { file } = p;
  const slash = p.shown.lastIndexOf("/");
  const Icon = fileIcon(file.path);
  const [letter, color, title] = BADGE[p.untracked ? "untracked" : file.change];

  return (
    <section className="border-divider border-b">
      <header className="sticky top-0 z-10 flex h-8 items-center gap-2 border-divider border-b bg-background ps-2 pe-1.5 text-[13px]">
        <button
          type="button"
          aria-expanded={!p.collapsed}
          onClick={p.onToggle}
          className="flex min-w-0 flex-1 cursor-pointer items-center gap-2 rounded-md text-start outline-none focus-visible:ring-2 focus-visible:ring-ring"
        >
          <ChevronRightIcon className={cn("size-3.5 shrink-0 text-muted-foreground transition-transform", !p.collapsed && "rotate-90")} />
          <Icon className="size-3.5 shrink-0 text-subtle" />
          <span className="min-w-0 truncate" title={file.fromPath ? `${file.fromPath} → ${file.path}` : file.path}>
            <span className="text-muted-foreground">{p.shown.slice(0, slash + 1)}</span>
            {p.shown.slice(slash + 1)}
          </span>
          <span title={title} className={cn("w-3 shrink-0 text-center font-mono font-semibold text-[11px]", color)}>
            {letter}
          </span>
          {!file.binary && <DiffStat adds={file.adds} dels={file.dels} className="ms-auto shrink-0 ps-2" />}
        </button>
        {p.onOpenFile && <PaneButton icon={FileTextIcon} label="在文件窗格中打开" onClick={p.onOpenFile} />}
        {p.onOpenEditor && <PaneButton icon={SquareArrowOutUpRightIcon} label={`在 ${p.editorTitle} 中打开`} onClick={p.onOpenEditor} />}
      </header>
      {!p.collapsed && <FileBody file={file} split={p.split} />}
    </section>
  );
}

function FileBody({ file, split }: { file: DiffFile; split: boolean }) {
  if (file.binary) return <Note>二进制文件，无法显示差异</Note>;
  if (file.hunks.length === 0) return <Note>{file.change === "renamed" ? "只是重命名，内容没有变化" : "内容没有变化"}</Note>;
  return split ? <SplitHunks file={file} /> : <UnifiedHunks file={file} />;
}

function Note({ children }: { children: string }) {
  return <p className="px-3 py-2 text-muted-foreground text-xs">{children}</p>;
}

/**
 * Each line's HTML, highlighted for the file's language in one pass over all
 * its lines. It goes in a .shiki span: index.css colors the spans under one
 * and clears their backgrounds, so the line's own cells stay outside it.
 */
function useLineHtml(file: DiffFile): Map<DiffLine, string> {
  const lines = useMemo(() => file.hunks.flatMap((h) => h.lines), [file]);
  const code = useMemo(() => lines.map((l) => l.text).join("\n"), [lines]);
  const html = useHighlightedLines(code, file.adds + file.dels > HIGHLIGHT_MAX ? undefined : langOf(file.path));
  return useMemo(() => new Map(lines.map((l, i) => [l, html[i]!])), [lines, html]);
}

function HunkHeader({ text, span }: { text: string; span: string }) {
  return <div className={cn(span, "truncate bg-info-surface/40 px-3 text-muted-foreground")}>{text}</div>;
}

function UnifiedHunks({ file }: { file: DiffFile }) {
  const html = useLineHtml(file);
  const wrap = useSetting("codeWrap");
  return (
    <div className="overflow-x-auto pane-scroll">
      <div className={cn("code-surface grid grid-cols-[auto_auto_1fr]", wrap ? "w-full" : "w-max min-w-full")}>
        {file.hunks.map((h, i) => (
          <Fragment key={i}>
            <HunkHeader text={h.header} span="col-span-3" />
            {h.lines.map((l, j) => (
              <div key={j} className={cn("col-span-3 grid grid-cols-subgrid", LINE_BG[l.kind])}>
                <div className={NUMBER}>{l.old}</div>
                <div className={NUMBER}>{l.new}</div>
                <div className="min-w-0 pe-3">
                  <span className={cn("inline-block w-4 select-none text-center", SIGN_COLOR[l.kind])}>{SIGN[l.kind]}</span>
                  <span className="shiki" dangerouslySetInnerHTML={{ __html: html.get(l)! }} />
                </div>
              </div>
            ))}
          </Fragment>
        ))}
      </div>
    </div>
  );
}

function SplitHunks({ file }: { file: DiffFile }) {
  const html = useLineHtml(file);
  return (
    <div className="code-surface grid grid-cols-[auto_minmax(0,1fr)_auto_minmax(0,1fr)]">
      {file.hunks.map((h, i) => (
        <Fragment key={i}>
          <HunkHeader text={h.header} span="col-span-4" />
          {splitRows(h).map((row, j) => (
            <div key={j} className="col-span-4 grid grid-cols-subgrid">
              <Side line={row.left} number={row.left?.old} html={html} />
              <Side line={row.right} number={row.right?.new} html={html} divided />
            </div>
          ))}
        </Fragment>
      ))}
    </div>
  );
}

/** One half of a side-by-side row; long lines wrap, as both halves share the width. */
function Side({ line, number, html, divided }: { line?: DiffLine; number?: number; html: Map<DiffLine, string>; divided?: boolean }) {
  const bg = line ? LINE_BG[line.kind] : "bg-muted/40";
  return (
    <>
      <div className={cn(NUMBER, bg, divided && "border-divider border-s")}>{number}</div>
      <div className={cn("min-w-0 whitespace-pre-wrap break-all pe-3", bg)}>
        {line && (
          <>
            <span className={cn("inline-block w-4 select-none text-center", SIGN_COLOR[line.kind])}>{SIGN[line.kind]}</span>
            <span className="shiki" dangerouslySetInnerHTML={{ __html: html.get(line)! }} />
          </>
        )}
      </div>
    </>
  );
}
