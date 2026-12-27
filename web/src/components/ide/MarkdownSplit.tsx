// A Markdown file in the IDE window: its editor, the rendered text, or both
// side by side. The editor stays mounted in all three, so its cursor,
// selection and undo history do too.

import { memo, useCallback, useDeferredValue, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from "react";

import type { Workspace } from "@trizano/proto/node/v1/workspace";

import { editorModels, type EditorScroll } from "~/components/editor";
import { ideLayout, useIdeLayout } from "~/components/ide/layout";
import { useScrollSync } from "~/components/ide/scrollSync";
import { Markdown } from "~/components/Markdown";
import { documentText } from "~/components/markdownDocument";
import { markdownMediaResolver, useVersion } from "~/components/panes/files/files";
import { ResizeHandle } from "~/components/panes/ResizeHandle";
import { Button } from "~/components/ui/button";
import { cn } from "~/lib/utils";
import { panes, type FileView } from "~/state/panes";

/** How a Markdown file reads in the IDE window; index.css has the rules. */
export const IDE_MARKDOWN = "ide-markdown mx-auto max-w-[820px] px-8 py-6";

const clampRatio = (ratio: number) => Math.max(0.2, Math.min(0.8, ratio));

interface Props {
  nodeId: string;
  workspace: Workspace;
  wsKey: string;
  path: string;
  view: FileView;
  onOpenLink: (from: string, ref: string, line?: number) => void;
  /** Draws the editor, which hands its scroll position to onScroller. */
  editor: (onScroller: (scroller: EditorScroll | null) => void) => ReactNode;
}

export function MarkdownSplit({ nodeId, workspace, wsKey, path, view, onOpenLink, editor }: Props) {
  const open = editorModels.useOpen(wsKey, path);
  const conflict = editorModels.useConflicted(wsKey, path);
  // Until the file is read, and for one the editor does not take, there is only the editor's side.
  const shown = open ? view : "source";
  const ratio = useIdeLayout((s) => s.previewRatio);
  const [scroller, setScroller] = useState<EditorScroll | null>(null);
  const [preview, setPreview] = useState<HTMLDivElement | null>(null);
  const rendered = useScrollSync(scroller, preview);
  const box = useRef<HTMLDivElement>(null);
  const left = useRef<HTMLDivElement>(null);
  const ratioAt = (offset: number) => clampRatio(ratio + offset / box.current!.clientWidth);

  return (
    <div ref={box} className="relative flex size-full min-w-0">
      <div
        ref={left}
        inert={shown === "preview"}
        className={cn("h-full min-w-0", shown === "preview" ? "invisible absolute inset-0" : shown === "split" ? "shrink-0" : "w-full")}
        style={{ width: shown === "split" ? `${ratio * 100}%` : undefined }}
      >
        {editor(setScroller)}
      </div>
      {shown === "split" && (
        <ResizeHandle
          orientation="vertical"
          label="调整源码和预览的宽度"
          onDrag={(offset) => {
            left.current!.style.width = `${ratioAt(offset) * 100}%`;
          }}
          onCommit={(offset) => ideLayout.set({ previewRatio: ratioAt(offset) })}
        />
      )}
      {shown !== "source" && (
        <div className="relative z-10 flex h-full min-w-0 flex-1 flex-col bg-background">
          {shown === "preview" && conflict && (
            <div role="alert" className="flex shrink-0 items-center gap-2 border-divider border-b bg-warning-surface/60 px-3 py-1.5 text-xs">
              <span className="min-w-0 flex-1">磁盘上的文件已被修改，预览的是编辑器里未保存的内容。</span>
              <Button variant="secondary" size="xs" onClick={() => panes.showSource(wsKey, path)}>
                查看源码
              </Button>
            </div>
          )}
          <div
            key={path}
            ref={setPreview}
            tabIndex={0}
            role="region"
            aria-label="Markdown 预览"
            // The editor beside it decides where it stands when its content changes.
            className="pane-scroll min-h-0 flex-1 overflow-auto outline-none [overflow-anchor:none]"
          >
            <PreviewText nodeId={nodeId} workspace={workspace} wsKey={wsKey} path={path} onOpenLink={onOpenLink} onRendered={rendered} />
          </div>
        </div>
      )}
    </div>
  );
}

/** What the editor holds, saved or not, rendered shortly after each edit. */
function PreviewText({
  nodeId,
  workspace,
  wsKey,
  path,
  onOpenLink,
  onRendered,
}: Pick<Props, "nodeId" | "workspace" | "wsKey" | "path" | "onOpenLink"> & { onRendered: () => void }) {
  const text = useDeferredValue(editorModels.useText(wsKey, path));
  const version = useVersion(wsKey);
  const resolveMediaUrl = useMemo(() => markdownMediaResolver(nodeId, workspace, path, version), [nodeId, workspace, path, version]);
  const latest = useRef(onOpenLink);
  useLayoutEffect(() => {
    latest.current = onOpenLink;
  });
  const openFile = useCallback((ref: string, line?: number) => latest.current(path, ref, line), [path]);
  useEffect(onRendered, [text, onRendered]);
  return (
    // One element whatever the text, for the scroll sync to watch its size.
    <div>
      <DocumentMarkdown path={path} text={text} resolveMediaUrl={resolveMediaUrl} onOpenFile={openFile} className={IDE_MARKDOWN} />
    </div>
  );
}

const DocumentMarkdown = memo(function DocumentMarkdown({
  path,
  text,
  ...props
}: Pick<React.ComponentProps<typeof Markdown>, "resolveMediaUrl" | "onOpenFile" | "className"> & { path: string; text: string }) {
  return <Markdown text={documentText(path, text)} document skipHtml={/\.mdx$/i.test(path)} {...props} />;
});
