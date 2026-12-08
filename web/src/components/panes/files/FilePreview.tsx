// The open file, drawn by kind (research2/desktop-panes.md §6.5): images and
// media from /raw, Markdown rendered, other text as numbered, highlighted
// lines; binary files offer a download. A file outside the workspace (its
// path absolute) is read through ReadExternalFile and its media through
// /media, read-only.

import { Code, ConnectError } from "@connectrpc/connect";
import { FileQuestionIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";

import type { ReadFileResponse } from "@trizano/proto/node/v1/file";
import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { Markdown } from "~/components/Markdown";
import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { LargeTextView } from "~/components/panes/files/LargeTextView";
import {
  baseName,
  dirName,
  download,
  isRelativeRef,
  joinPath,
  mediaUrl,
  rawUrl,
  resolveNodeMediaUrl,
  takeExternal,
  versioned,
} from "~/components/panes/files/files";
import { copyText } from "~/components/session/SessionActions";
import { Dialog, DialogPopup } from "~/components/ui/dialog";
import { Skeleton } from "~/components/ui/skeleton";
import { isDesktop } from "~/lib/desktop";
import { isDocx, isMarkdown, isPdf, langOf } from "~/lib/fileIcon";
import { useHighlightedLines } from "~/lib/highlight";
import { openLocally } from "~/lib/openLocal";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import { isExternalPath } from "~/lib/paths";
import { nodeApi } from "~/rpc/client";
import { useNode } from "~/state/store";

/** Larger texts are shown plain: highlighting them would hold the page up. */
const HIGHLIGHT_MAX = 200_000;
/** Extra rows rendered above and below CodePreview's viewport so wheel scrolling stays seamless. */
const CODE_OVERSCAN_LINES = 15;
/** Top and bottom padding (px) inside CodePreview's code surface, matching py-2. */
const CODE_VERTICAL_PAD = 8;

/** What the preview draws of a file, read from the workspace or from outside it. */
type Shown = Pick<ReadFileResponse, "mimeType" | "text" | "binary" | "truncated">;

type Read = { path: string; file: Shown } | { path: string; error: ConnectError };

function readShown(nodeId: string, workspace: string, path: string): Promise<Shown> {
  if (!isExternalPath(path)) return nodeApi(nodeId).files.readFile({ workspace, path });
  const held = takeExternal(nodeId, path);
  return (held ? Promise.resolve(held) : nodeApi(nodeId).files.readExternalFile({ path })).then((f) => ({ ...f, truncated: false }));
}

export function FilePreview(props: {
  nodeId: string;
  workspace: Workspace;
  path: string;
  line?: number;
  lineNonce?: number;
  /** Bumped by every refresh, which reads the file again. */
  version: number;
  /** Markdown as source rather than rendered. */
  source: boolean;
  /** Unsaved buffer text to render directly without reading from the node. */
  text?: string;
  /** Opens a file a Markdown link names, as the link gives it. */
  onOpenLink: (from: string, ref: string, line?: number) => void;
}) {
  const { nodeId, workspace, path, version } = props;
  const node = useNode(nodeId)!.node;
  const external = isExternalPath(path);
  const pdf = isPdf(path);
  const docx = !external && isDocx(path);
  const hasText = props.text !== undefined;
  const [read, setRead] = useState<Read>();
  // What the page shows carries the refresh, so a changed image loads again; a download needs none.
  const url = (opts?: { download?: boolean }) =>
    versioned(external ? mediaUrl(nodeId, path, opts) : rawUrl(nodeId, workspace.name, path, opts), opts?.download ? 0 : version);
  // Images a Markdown file names relative to itself are beside it.
  const resolveMediaUrl = (ref: string, opts?: { download?: boolean }) => {
    const src = resolveNodeMediaUrl(nodeId, external ? undefined : workspace, isRelativeRef(ref.trim()) ? joinPath(dirName(path), ref.trim()) : ref, opts);
    return src && versioned(src, opts?.download ? 0 : version);
  };

  useEffect(() => {
    if (pdf || docx || hasText) return;
    let live = true;
    readShown(nodeId, workspace.name, path)
      .then(
        (file) => live && setRead({ path, file }),
        (err) => live && setRead({ path, error: ConnectError.from(err) }),
      );
    return () => {
      live = false;
    };
  }, [nodeId, workspace.name, path, version, pdf, docx, hasText]);

  if (pdf) {
    if (navigator.pdfViewerEnabled) {
      return <iframe src={url()} title={baseName(path)} className="size-full border-0" />;
    }
    const action = external
      ? { label: "复制路径", run: () => void copyText(path, "已复制路径") }
      : isDesktop()
        ? { label: "用本机默认程序打开", run: () => openLocally(node, workspace, path, "open") }
        : { label: "下载", run: () => download(url({ download: true })) };
    return <PaneEmpty action={action}>无法预览此文件。</PaneEmpty>;
  }

  if (docx) {
    const action = isDesktop()
      ? { label: "用本机默认程序打开", run: () => openLocally(node, workspace, path, "open") }
      : { label: "下载", run: () => download(url({ download: true })) };
    return <DocxPreview src={url()} fallbackAction={action} />;
  }

  const renderText = (text: string) => (
    <div className="flex h-full flex-col">
      <div className="relative min-h-0 flex-1">
        {isMarkdown(path) && !props.source ? (
          <div className="pane-scroll h-full overflow-auto">
            <Markdown
              text={text}
              resolveMediaUrl={resolveMediaUrl}
              onOpenFile={(ref, line) => props.onOpenLink(path, ref, line)}
              className="mx-auto max-w-[720px] px-4 py-4"
            />
          </div>
        ) : (
          <CodePreview key={path} path={path} text={text} line={props.line} lineNonce={props.lineNonce} />
        )}
      </div>
    </div>
  );

  if (props.text !== undefined) return renderText(props.text);

  // The previous file stays up while a refresh reads this one again; another file starts from the skeleton.
  if (read?.path !== path) return <FileSkeleton />;
  if ("error" in read) {
    return (
      <PaneEmpty icon={FileQuestionIcon} action={external ? { label: "复制路径", run: () => void copyText(path, "已复制路径") } : undefined}>
        {read.error.code === Code.NotFound ? "文件不存在或已被删除。" : read.error.rawMessage}
      </PaneEmpty>
    );
  }

  const { file } = read;
  const mime = file.mimeType;
  if (mime.startsWith("image/")) return <ImagePreview src={url()} name={baseName(path)} />;
  if (file.binary && mime.startsWith("video/")) return <video controls src={url()} className="size-full bg-background object-contain p-3" />;
  if (file.binary && mime.startsWith("audio/")) {
    return (
      <div className="flex h-full items-center justify-center p-6">
        <audio controls src={url()} className="w-full max-w-md" />
      </div>
    );
  }
  if (file.binary && external) {
    return <PaneEmpty action={{ label: "复制路径", run: () => void copyText(path, "已复制路径") }}>无法预览此文件。</PaneEmpty>;
  }
  if (file.binary) {
    return <PaneEmpty action={{ label: "下载", run: () => download(url({ download: true })) }}>无法预览此文件。</PaneEmpty>;
  }
  if (file.truncated) {
    return (
      <LargeTextView
        key={`${path}@${version}`}
        url={url()}
        downloadUrl={url({ download: true })}
        notice="文件较大，只读查看"
      />
    );
  }

  return renderText(file.text);
}

function FileSkeleton() {
  return (
    <div className="flex flex-col gap-2.5 p-4">
      <Skeleton className="h-4 w-3/5" />
      <Skeleton className="h-4 w-4/5" />
      <Skeleton className="h-4 w-2/5" />
    </div>
  );
}

/** Renders a workspace .docx file with docx-preview into white pages on a neutral gray background. */
function DocxPreview({ src, fallbackAction }: { src: string; fallbackAction: { label: string; run: () => void } }) {
  const container = useRef<HTMLDivElement>(null);
  const [state, setState] = useState<{ src: string; error?: string }>();

  useEffect(() => {
    let live = true;
    (async () => {
      const res = await fetch(src);
      if (!res.ok) throw new Error((await res.text()).trim() || `读取文件失败（${res.status}）`);
      const [buf, { renderAsync }] = await Promise.all([res.arrayBuffer(), import("docx-preview")]);
      if (!live) return;
      await renderAsync(buf, container.current!);
      if (live) setState({ src });
    })().catch((err) => {
      if (live) setState({ src, error: `无法预览此文件：${err instanceof Error ? err.message : String(err)}` });
    });
    return () => {
      live = false;
    };
  }, [src]);

  if (state?.src === src && state.error !== undefined) {
    return <PaneEmpty action={fallbackAction}>{state.error}</PaneEmpty>;
  }

  const loading = state?.src !== src;
  return (
    <div className="relative size-full">
      {loading && (
        <div className="absolute inset-0">
          <FileSkeleton />
        </div>
      )}
      <div
        ref={container}
        className={cn(
          "pane-scroll size-full overflow-auto bg-muted [&_.docx-wrapper]:w-max! [&_.docx-wrapper]:min-w-full! [&_.docx-wrapper]:min-h-full! [&_.docx-wrapper]:bg-transparent!",
          loading && "invisible",
        )}
      />
    </div>
  );
}

/** Fitted into the pane; a click shows it at full size. */
function ImagePreview({ src, name }: { src: string; name: string }) {
  const [full, setFull] = useState(false);
  return (
    <>
      <button
        type="button"
        aria-label="全尺寸预览"
        onClick={() => setFull(true)}
        className="flex size-full cursor-zoom-in items-center justify-center p-3 outline-none"
      >
        <img src={src} alt={name} className="max-h-full max-w-full object-contain" />
      </button>
      <Dialog open={full} onOpenChange={setFull}>
        <DialogPopup className="w-auto max-w-[min(92vw,1600px)] p-3" bottomStickOnMobile={false}>
          <img src={src} alt={name} className="max-h-[85vh] max-w-full object-contain" />
        </DialogPopup>
      </Dialog>
    </>
  );
}

/** Numbered lines, highlighted once Shiki is ready; the line asked for is centered and marked. */
function CodePreview({ path, text, line, lineNonce }: { path: string; text: string; line?: number; lineNonce?: number }) {
  // The newline that ends the last line starts no line of its own.
  const lines = useHighlightedLines(text.replace(/\n$/, ""), text.length <= HIGHLIGHT_MAX ? langOf(path) : undefined);
  const wrap = useSetting("codeWrap");
  const codeFontSize = useSetting("codeFontSize");
  const lineHeight = Math.round(codeFontSize * 1.5);
  const gutterWidth = `calc(${String(lines.length).length}ch + 1.75rem)`;
  // Width from the widest line, so the sideways extent holds still while rows virtualize.
  const widestChars = useMemo(() => text.split("\n").reduce((w, l) => Math.max(w, l.length), 0), [text]);

  const scrollRef = useRef<HTMLDivElement>(null);
  const target = useRef<HTMLDivElement>(null);
  const linesLenRef = useRef(lines.length);
  linesLenRef.current = lines.length;
  const lineHeightRef = useRef(lineHeight);
  lineHeightRef.current = lineHeight;
  const [scrollTop, setScrollTop] = useState(0);
  const [viewportHeight, setViewportHeight] = useState(600);

  useEffect(() => {
    const el = scrollRef.current;
    if (!el || wrap) return;
    const update = () => setViewportHeight(el.clientHeight || 600);
    update();
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, [wrap]);

  // Chromium's scrollIntoView returns a promise, which an effect must not.
  useEffect(() => {
    if (line === undefined) return;
    if (wrap) {
      target.current?.scrollIntoView({ block: "center" });
      return;
    }
    const el = scrollRef.current;
    if (!el || linesLenRef.current === 0) return;
    const clamped = Math.max(1, Math.min(line, linesLenRef.current));
    const lh = lineHeightRef.current;
    const rowTop = CODE_VERTICAL_PAD + (clamped - 1) * lh;
    const nextTop = Math.max(0, rowTop - (el.clientHeight - lh) / 2);
    el.scrollTop = nextTop;
    setScrollTop(nextTop);
  }, [line, lineNonce, wrap]);

  if (wrap) {
    // Fixed-width flex gutter replaces subgrid so per-row content-visibility: auto preserves line-number alignment.
    return (
      <div ref={scrollRef} className="pane-scroll h-full overflow-auto">
        <div className="code-surface w-full py-2">
          {lines.map((html, i) => (
            <div
              key={i}
              ref={i + 1 === line ? target : undefined}
              className={cn("flex", i + 1 === line && "bg-info-surface")}
              style={{ contentVisibility: "auto", containIntrinsicBlockSize: `auto ${lineHeight}px` }}
            >
              <span
                className="shrink-0 select-none ps-3 pe-4 text-end text-muted-foreground tabular-nums"
                style={{ width: gutterWidth }}
              >
                {i + 1}
              </span>
              <span className="shiki min-w-0 flex-1 pe-4" dangerouslySetInnerHTML={{ __html: html }} />
            </div>
          ))}
        </div>
      </div>
    );
  }

  const startIdx = Math.max(0, Math.floor((scrollTop - CODE_VERTICAL_PAD) / lineHeight) - CODE_OVERSCAN_LINES);
  const endIdx = Math.min(lines.length, Math.ceil((scrollTop + viewportHeight - CODE_VERTICAL_PAD) / lineHeight) + CODE_OVERSCAN_LINES);

  return (
    <div
      ref={scrollRef}
      onScroll={(e) => setScrollTop(e.currentTarget.scrollTop)}
      className="pane-scroll h-full overflow-auto"
    >
      <div
        className="code-surface w-max min-w-full"
        style={{
          minWidth: `calc(${widestChars}ch + ${gutterWidth} + 1rem)`,
          paddingTop: CODE_VERTICAL_PAD + startIdx * lineHeight,
          paddingBottom: CODE_VERTICAL_PAD + (lines.length - endIdx) * lineHeight,
        }}
      >
        {lines.slice(startIdx, endIdx).map((html, offset) => {
          const i = startIdx + offset;
          return (
            <div
              key={i}
              className={cn("flex", i + 1 === line && "bg-info-surface")}
              style={{ height: lineHeight, lineHeight: `${lineHeight}px` }}
            >
              <span
                className="shrink-0 select-none ps-3 pe-4 text-end text-muted-foreground tabular-nums"
                style={{ width: gutterWidth }}
              >
                {i + 1}
              </span>
              <span className="shiki pe-4" dangerouslySetInnerHTML={{ __html: html }} />
            </div>
          );
        })}
      </div>
    </div>
  );
}
