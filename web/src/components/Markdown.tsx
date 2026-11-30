import { CheckIcon, CodeIcon, CopyIcon, EyeIcon, Maximize2Icon, PlayIcon } from "lucide-react";
import { createContext, memo, use, useEffect, useId, useMemo, useState, type ComponentProps, type ReactElement } from "react";
import ReactMarkdown, { defaultUrlTransform, type Components } from "react-markdown";
import rehypeKatex from "rehype-katex";
import remarkGfm from "remark-gfm";
import remarkMath from "remark-math";

import { confirm } from "~/components/ui/confirm";
import { Dialog, DialogPopup } from "~/components/ui/dialog";
import { ImageLightbox, type ImageLightboxTarget } from "~/components/ui/ImageLightbox";
import { useCopyToClipboard } from "~/hooks/useCopyToClipboard";
import { desktopOpenExternal, isDesktop } from "~/lib/desktop";
import { isImagePath } from "~/lib/fileIcon";
import { useHighlightedLines } from "~/lib/highlight";
import { cn } from "~/lib/utils";

type CodeElement = ReactElement<{ className?: string; children?: string }>;

export type MediaUrlResolver = (path: string, opts?: { download?: boolean }) => string | null;

interface MarkdownActions {
  onOpenFile?: (path: string, line?: number) => void;
  onRunCommand?: (command: string) => void;
  resolveMediaUrl?: MediaUrlResolver;
  onPreviewImage?: (target: ImageLightboxTarget) => void;
}

const MarkdownActionsContext = createContext<MarkdownActions>({});

const SHELL_LANGS = new Set(["sh", "bash", "zsh", "shell"]);
const RISKY_SHELL = /\b(rm\s+-[^\s]*r|rm\s+-[^\s]*f|sudo\b|mkfs\b|dd\s+if=|chmod\s+777|shutdown\b|reboot\b)|\|\s*(sh|bash|zsh)\b|>\s*\/dev\//i;
// Matches workspace-like file paths with either a slash or an explicit :line suffix (avoids plain words like `ls`).
const FILE_REF_RE = /^((?:\.{1,2}\/)?[\w@.-]+(?:\/[\w@.-]+)+|[\w.-]+\.[a-zA-Z0-9]{1,8})(?::(\d+)(?:-\d+)?(?::\d+)?)?$/;
const EXTERNAL_PROTO_RE = /^(https?:|mailto:|tel:|javascript:|data:|blob:|#)/i;

/** Allows `file://` and `data:image/` URLs that react-markdown's default sanitizer strips to "". */
export function markdownUrlTransform(url: string): string {
  const trimmed = url.trim();
  if (/^file:\/\//i.test(trimmed)) return trimmed;
  if (/^data:image\//i.test(trimmed)) return trimmed;
  if (/^[A-Za-z]:[\\/]/.test(trimmed)) return trimmed;
  return defaultUrlTransform(url);
}

function safeDecode(raw: string): string {
  try {
    return decodeURIComponent(raw);
  } catch {
    return raw;
  }
}

function baseNameOf(path: string): string {
  const normalized = path.replace(/\\/g, "/");
  const idx = normalized.lastIndexOf("/");
  return idx >= 0 ? normalized.slice(idx + 1) : normalized;
}

/**
 * Parses `file://` URLs, absolute filesystem paths, `~/...` paths, and relative
 * file links from Markdown anchors/images into a clean path + optional 1-based line.
 */
export function parseLocalLinkHref(href: string | undefined): { path: string; line?: number } | null {
  if (!href) return null;
  const trimmed = href.trim();
  if (!trimmed || EXTERNAL_PROTO_RE.test(trimmed) || trimmed.startsWith("/nodes/")) return null;

  let body = trimmed;
  let line: number | undefined;

  const hashIdx = body.indexOf("#");
  if (hashIdx >= 0) {
    const hash = body.slice(hashIdx + 1);
    body = body.slice(0, hashIdx);
    const lm = /^L?(\d+)(?:-L?\d+)?$/i.exec(hash);
    if (lm) line = Number(lm[1]);
  }

  const queryIdx = body.indexOf("?");
  if (queryIdx >= 0) {
    body = body.slice(0, queryIdx);
  }

  if (/^file:\/\//i.test(body)) {
    body = body.replace(/^file:\/\/localhost/i, "").replace(/^file:\/\//i, "");
    body = safeDecode(body);
    // Normalize `file:///C:/Users/...` -> `C:/Users/...`
    if (/^\/[A-Za-z]:[\\/]/.test(body)) {
      body = body.slice(1);
    }
  } else {
    // Reject unknown URI schemes such as `conversation://...` or `vscode://...`,
    // while keeping Windows drive paths (`C:/...`).
    if (/^[a-zA-Z][a-zA-Z0-9+.-]*:\/\//.test(body)) return null;
    body = safeDecode(body);
  }

  // Strip optional `:line` or `:line-end` suffix (preserving Windows drive `C:`).
  const colonMatch = /^(.+?):(\d+)(?:-\d+)?(?::\d+)?$/.exec(body);
  if (colonMatch && colonMatch[1] && !/^[A-Za-z]$/.test(colonMatch[1])) {
    body = colonMatch[1];
    if (line === undefined) line = Number(colonMatch[2]);
  }

  if (!body) return null;
  return { path: body, line };
}

function parseFileRef(raw: string): { path: string; line?: number } | null {
  const trimmed = raw.trim();
  if (!trimmed || trimmed.length > 260 || trimmed.includes("://") || trimmed.startsWith("/")) return null;
  const m = FILE_REF_RE.exec(trimmed);
  if (!m) return null;
  const hasSlash = m[1]!.includes("/");
  const hasLine = m[2] !== undefined;
  if (!hasSlash && !hasLine) return null;
  return { path: m[1]!.replace(/^\.\//, ""), line: hasLine ? Number(m[2]) : undefined };
}

/** Lazily loads mermaid only when a diagram block is actually rendered. */
function MermaidBlock({ code }: { code: string }) {
  const id = useId().replace(/:/g, "");
  const [svg, setSvg] = useState<string>();
  const [error, setError] = useState<string>();
  const [view, setView] = useState<"preview" | "source">("preview");
  const [zoom, setZoom] = useState(false);
  const { copyToClipboard, isCopied } = useCopyToClipboard();
  const CopyIco = isCopied ? CheckIcon : CopyIcon;

  useEffect(() => {
    let alive = true;
    const dark = typeof document !== "undefined" && document.documentElement.classList.contains("dark");
    void import("mermaid")
      .then(async (mod) => {
        const mermaid = mod.default;
        mermaid.initialize({
          startOnLoad: false,
          securityLevel: "strict",
          theme: dark ? "dark" : "default",
        });
        const rendered = await mermaid.render(`mmd-${id}-${Date.now()}`, code);
        if (alive) {
          setSvg(rendered.svg);
          setError(undefined);
        }
      })
      .catch((err) => {
        if (alive) setError(err instanceof Error ? err.message : String(err));
      });
    return () => {
      alive = false;
    };
  }, [code, id]);

  return (
    <div className="chat-markdown-codeblock">
      <div className="flex h-8 items-center justify-between ps-3.5 pe-2">
        <span className="font-mono text-2xs text-muted-foreground">mermaid</span>
        <div className="flex items-center gap-1">
          <button
            type="button"
            aria-label={view === "preview" ? "查看源码" : "查看图表"}
            onClick={() => setView((v) => (v === "preview" ? "source" : "preview"))}
            className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md px-1.5 text-2xs text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          >
            {view === "preview" ? <CodeIcon className="size-3" /> : <EyeIcon className="size-3" />}
            <span>{view === "preview" ? "源码" : "预览"}</span>
          </button>
          {svg && view === "preview" && (
            <button
              type="button"
              aria-label="放大查看"
              onClick={() => setZoom(true)}
              className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            >
              <Maximize2Icon className="size-3" />
            </button>
          )}
          <button
            aria-label={isCopied ? "已复制" : "复制代码"}
            className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            onClick={() => copyToClipboard(code)}
            type="button"
          >
            <CopyIco className="size-3" />
          </button>
        </div>
      </div>
      {view === "source" || error || !svg ? (
        <pre className="code-surface">
          <code>{code}</code>
          {error && <div className="mt-2 text-destructive-foreground text-xs">Mermaid 渲染失败：{error}</div>}
        </pre>
      ) : (
        <div
          className="flex justify-center overflow-x-auto bg-card/50 p-4 [&_svg]:h-auto [&_svg]:max-w-full"
          dangerouslySetInnerHTML={{ __html: svg }}
        />
      )}
      {svg && (
        <Dialog open={zoom} onOpenChange={setZoom}>
          <DialogPopup className="w-auto max-w-[min(94vw,1400px)] p-4" bottomStickOnMobile={false}>
            <div
              className="max-h-[82vh] overflow-auto [&_svg]:mx-auto [&_svg]:h-auto [&_svg]:max-w-full"
              dangerouslySetInnerHTML={{ __html: svg }}
            />
          </DialogPopup>
        </Dialog>
      )}
    </div>
  );
}

/** Fenced block: language label, optional terminal runner, and copy button over highlighted code. */
function CodeBlock({ children }: ComponentProps<"pre">) {
  const code = children as CodeElement;
  const language = /language-(\S+)/.exec(code.props.className ?? "")?.[1];
  const text = String(code.props.children ?? "").replace(/\n$/, "");
  const actions = use(MarkdownActionsContext);
  const { copyToClipboard, isCopied } = useCopyToClipboard();
  const Icon = isCopied ? CheckIcon : CopyIcon;

  if (language?.toLowerCase() === "mermaid") {
    return <MermaidBlock code={text} />;
  }

  return <HighlightedCodeBlock codeClassName={code.props.className} language={language} text={text} Icon={Icon} isCopied={isCopied} copyToClipboard={copyToClipboard} onRunCommand={actions.onRunCommand} />;
}

function HighlightedCodeBlock({
  codeClassName,
  language,
  text,
  Icon,
  isCopied,
  copyToClipboard,
  onRunCommand,
}: {
  codeClassName?: string;
  language?: string;
  text: string;
  Icon: typeof CopyIcon;
  isCopied: boolean;
  copyToClipboard: (t: string) => void;
  onRunCommand?: (cmd: string) => void;
}) {
  const lines = useHighlightedLines(text, language);
  const runnable = !!onRunCommand && !!language && SHELL_LANGS.has(language.toLowerCase()) && text.trim() !== "";

  const handleRun = async () => {
    if (!onRunCommand) return;
    const trimmed = text.trim();
    const needsConfirm = trimmed.includes("\n") || RISKY_SHELL.test(trimmed);
    if (needsConfirm) {
      const ok = await confirm({
        title: "在终端中执行命令？",
        description: trimmed.length > 240 ? `${trimmed.slice(0, 240)}…` : trimmed,
        action: "执行",
        destructive: RISKY_SHELL.test(trimmed),
      });
      if (!ok) return;
    }
    onRunCommand(trimmed);
  };

  return (
    <div className="chat-markdown-codeblock">
      <div className="flex h-8 items-center justify-between ps-3.5 pe-2">
        <span className="font-mono text-2xs text-muted-foreground">{language}</span>
        <div className="flex items-center gap-1">
          {runnable && (
            <button
              type="button"
              aria-label="在终端运行"
              title="在工作区终端中运行"
              onClick={() => void handleRun()}
              className="inline-flex h-6 cursor-pointer items-center gap-1 rounded-md px-1.5 text-2xs text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            >
              <PlayIcon className="size-3" />
              <span>运行</span>
            </button>
          )}
          <button
            aria-label={isCopied ? "已复制" : "复制代码"}
            className="inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            onClick={() => copyToClipboard(text)}
            type="button"
          >
            <Icon className="size-3" />
          </button>
        </div>
      </div>
      <pre className="code-surface">
        <code className={cn("shiki", codeClassName)} dangerouslySetInnerHTML={{ __html: lines.join("\n") }} />
      </pre>
    </div>
  );
}

function InlineCode({ node: _node, className, children, ...props }: ComponentProps<"code"> & { node?: unknown }) {
  const { onOpenFile, resolveMediaUrl, onPreviewImage } = use(MarkdownActionsContext);
  if (!className && typeof children === "string") {
    const trimmed = children.trim();
    const isAbsImage =
      resolveMediaUrl &&
      onPreviewImage &&
      trimmed.length <= 400 &&
      (trimmed.startsWith("/") || trimmed.startsWith("~/")) &&
      isImagePath(trimmed);
    if (isAbsImage) {
      const src = resolveMediaUrl(trimmed);
      if (src) {
        const downloadUrl = resolveMediaUrl(trimmed, { download: true }) ?? undefined;
        return (
          <code
            {...props}
            role="button"
            tabIndex={0}
            title="点击预览图片"
            onClick={(e) => {
              e.preventDefault();
              onPreviewImage({
                src,
                title: baseNameOf(trimmed),
                subtitle: trimmed,
                downloadUrl,
                onOpenInFiles: onOpenFile ? () => onOpenFile(trimmed) : undefined,
              });
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                onPreviewImage({
                  src,
                  title: baseNameOf(trimmed),
                  subtitle: trimmed,
                  downloadUrl,
                  onOpenInFiles: onOpenFile ? () => onOpenFile(trimmed) : undefined,
                });
              }
            }}
            className="cursor-zoom-in underline decoration-clay/50 underline-offset-2 transition-colors hover:text-clay hover:decoration-clay"
          >
            {children}
          </code>
        );
      }
    }

    if (onOpenFile) {
      const ref = parseFileRef(children);
      if (ref) {
        return (
          <code
            {...props}
            role="button"
            tabIndex={0}
            title={ref.line ? `打开 ${ref.path} 第 ${ref.line} 行` : `打开 ${ref.path}`}
            onClick={(e) => {
              e.preventDefault();
              onOpenFile(ref.path, ref.line);
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                onOpenFile(ref.path, ref.line);
              }
            }}
            className="cursor-pointer underline decoration-clay/50 underline-offset-2 transition-colors hover:text-clay hover:decoration-clay"
          >
            {children}
          </code>
        );
      }
    }
  }
  return (
    <code className={className} {...props}>
      {children}
    </code>
  );
}

function MarkdownLink({ node: _node, href, children, onClick, ...props }: ComponentProps<"a"> & { node?: unknown }) {
  const { onOpenFile, resolveMediaUrl, onPreviewImage } = use(MarkdownActionsContext);
  const local = parseLocalLinkHref(href);

  // 1. Local or `file://` image link -> open full-size ImageLightbox immediately.
  if (local && isImagePath(local.path) && resolveMediaUrl && onPreviewImage) {
    const src = resolveMediaUrl(local.path);
    if (src) {
      const downloadUrl = resolveMediaUrl(local.path, { download: true }) ?? undefined;
      const inWorkspace = src.includes("/raw?");
      return (
        <a
          {...props}
          href={src}
          title="点击预览图片"
          onClick={(e) => {
            onClick?.(e);
            if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
            e.preventDefault();
            onPreviewImage({
              src,
              title: baseNameOf(local.path),
              subtitle: local.path,
              downloadUrl,
              onOpenInFiles: inWorkspace && onOpenFile ? () => onOpenFile(local.path, local.line) : undefined,
            });
          }}
        >
          {children}
        </a>
      );
    }
  }

  // 2. Local or `file://` non-image file link -> open in the workspace Files pane at line.
  if (local && onOpenFile) {
    return (
      <a
        {...props}
        href={href}
        title={local.line ? `打开 ${local.path} 第 ${local.line} 行` : `打开 ${local.path}`}
        onClick={(e) => {
          onClick?.(e);
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
          e.preventDefault();
          onOpenFile(local.path, local.line);
        }}
      >
        {children}
      </a>
    );
  }

  // 3. Direct `/nodes/...` image link -> open ImageLightbox.
  if (href && href.startsWith("/nodes/") && isImagePath(href) && onPreviewImage) {
    const downloadUrl = `${href}${href.includes("?") ? "&" : "?"}download=1`;
    return (
      <a
        {...props}
        href={href}
        title="点击预览图片"
        onClick={(e) => {
          onClick?.(e);
          if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
          e.preventDefault();
          onPreviewImage({
            src: href,
            title: baseNameOf(href.split("?", 1)[0] ?? href),
            downloadUrl,
          });
        }}
      >
        {children}
      </a>
    );
  }

  // 4. External http(s) links open in a new tab (or OS default browser on Tauri desktop).
  const isHttp = !!href && /^https?:\/\//i.test(href);
  return (
    <a
      {...props}
      href={href}
      target={isHttp ? "_blank" : props.target}
      rel={isHttp ? "noopener noreferrer" : props.rel}
      onClick={(e) => {
        onClick?.(e);
        if (isHttp && href && isDesktop()) {
          e.preventDefault();
          void desktopOpenExternal(href);
        }
      }}
    >
      {children}
    </a>
  );
}

function MarkdownImage({ node: _node, src, alt, className, ...props }: ComponentProps<"img"> & { node?: unknown }) {
  const { resolveMediaUrl, onPreviewImage, onOpenFile } = use(MarkdownActionsContext);
  const local = parseLocalLinkHref(src);
  const resolvedSrc = local && resolveMediaUrl ? (resolveMediaUrl(local.path) ?? src) : src;
  const downloadUrl = local && resolveMediaUrl ? (resolveMediaUrl(local.path, { download: true }) ?? undefined) : resolvedSrc;
  const title = alt || (local ? baseNameOf(local.path) : baseNameOf(resolvedSrc ?? ""));
  const inWorkspace = !!resolvedSrc && resolvedSrc.includes("/raw?");

  if (!resolvedSrc) return null;

  return (
    <img
      {...props}
      src={resolvedSrc}
      alt={alt ?? ""}
      loading="lazy"
      title="点击放大预览"
      onClick={() => {
        onPreviewImage?.({
          src: resolvedSrc,
          title,
          subtitle: local?.path,
          downloadUrl,
          onOpenInFiles: inWorkspace && local && onOpenFile ? () => onOpenFile(local.path, local.line) : undefined,
        });
      }}
      className={cn(
        "my-2 max-h-[380px] max-w-full cursor-zoom-in rounded-lg border border-border/70 bg-card/40 object-contain transition-opacity hover:opacity-95",
        className,
      )}
    />
  );
}

const components: Components = { pre: CodeBlock, code: InlineCode, a: MarkdownLink, img: MarkdownImage };
const REMARK_PLUGINS = [remarkGfm, remarkMath];
const REHYPE_PLUGINS = [rehypeKatex];

/** Splits markdown into settled top-level blocks outside fenced code and math blocks for fast streaming. */
export function splitSettledBlocks(text: string): string[] {
  const lines = text.split("\n");
  const blocks: string[] = [];
  let buf: string[] = [];
  let fence: string | null = null;
  let inMath = false;

  for (const line of lines) {
    const trimmed = line.trim();
    const fenceMatch = /^(`{3,}|~{3,})/.exec(trimmed);
    if (fenceMatch) {
      if (fence === null) fence = fenceMatch[1]![0]!;
      else if (trimmed.startsWith(fence.repeat(3))) fence = null;
    } else if (fence === null && trimmed === "$$") {
      inMath = !inMath;
    }
    if (fence === null && !inMath && trimmed === "" && buf.length > 0) {
      blocks.push(buf.join("\n"));
      buf = [];
      continue;
    }
    buf.push(line);
  }
  if (buf.length > 0) blocks.push(buf.join("\n"));
  return blocks;
}

const MarkdownSegment = memo(function MarkdownSegment({ text }: { text: string }) {
  return (
    <ReactMarkdown
      components={components}
      urlTransform={markdownUrlTransform}
      remarkPlugins={REMARK_PLUGINS}
      rehypePlugins={REHYPE_PLUGINS}
    >
      {text}
    </ReactMarkdown>
  );
});

/** Agent output and prompts, styled by the .chat-markdown rules in index.css. */
export function Markdown({
  text,
  className,
  streaming = false,
  onOpenFile,
  onRunCommand,
  resolveMediaUrl,
}: {
  text: string;
  className?: string;
  streaming?: boolean;
  onOpenFile?: (path: string, line?: number) => void;
  onRunCommand?: (command: string) => void;
  resolveMediaUrl?: MediaUrlResolver;
}) {
  const [preview, setPreview] = useState<ImageLightboxTarget | null>(null);
  const actions = useMemo(
    () => ({ onOpenFile, onRunCommand, resolveMediaUrl, onPreviewImage: setPreview }),
    [onOpenFile, onRunCommand, resolveMediaUrl],
  );
  const blocks = useMemo(() => (streaming && text.length > 600 ? splitSettledBlocks(text) : null), [streaming, text]);

  return (
    <MarkdownActionsContext value={actions}>
      <div className={cn("chat-markdown text-foreground", className)}>
        {blocks ? blocks.map((block, i) => <MarkdownSegment key={i} text={block} />) : <MarkdownSegment text={text} />}
      </div>
      <ImageLightbox target={preview} onClose={() => setPreview(null)} />
    </MarkdownActionsContext>
  );
}
