import { ConnectError } from "@connectrpc/connect";
import { CopyIcon, MoreHorizontalIcon, RotateCwIcon, TerminalIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { ToolKind, type ToolCall } from "@trizano/proto/node/v1/item";

import { FileLink } from "~/components/panes/files/FileLink";
import { Button } from "~/components/ui/button";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { Spinner } from "~/components/ui/spinner";
import { useCopyToClipboard } from "~/hooks/useCopyToClipboard";
import { formatBytes } from "~/lib/format";
import { cn } from "~/lib/utils";
import { changesOf } from "~/lib/workLog";
import {
  fetchItemDetail,
  isBriefTool,
  trackExpandedTool,
  useItemDetail,
  utf8ByteLength,
} from "~/state/itemDetails";
import { timelineKey } from "~/state/store";
import { toast } from "~/state/toast";

import { useTimelineCtx } from "./context";
import { DiffView } from "./DiffView";

const blockClass =
  "overflow-auto rounded-lg bg-code px-3 py-2 font-mono text-code-foreground text-xs leading-5";

/** The file a read or edit works on, and the line a read starts at. */
export function toolFileOf(call: ToolCall): { path: string; line?: number } | undefined {
  if (call.kind !== ToolKind.READ && call.kind !== ToolKind.EDIT) return undefined;
  const firstChange = changesOf(call)[0];
  if (firstChange?.path) return { path: firstChange.path };
  const input = call.input ?? {};
  const path = input.file_path ?? input.notebook_path ?? input.path;
  if (typeof path !== "string" || path === "") return undefined;
  return { path, line: typeof input.offset === "number" ? input.offset : undefined };
}

/** One tool call, expanded: the command and its output, the diffs, or input and output. */
export function ToolDetail({ itemId, call }: { itemId: string; call: ToolCall }) {
  const { nodeId, detailSessionName } = useTimelineCtx();
  const sessionKey = timelineKey(nodeId, detailSessionName);
  const brief = isBriefTool(call);
  const detail = useItemDetail(sessionKey, itemId);

  useEffect(() => trackExpandedTool(sessionKey, itemId), [sessionKey, itemId]);
  useEffect(() => {
    if (brief) void fetchItemDetail(nodeId, detailSessionName, itemId).catch(() => {});
  }, [brief, nodeId, detailSessionName, itemId]);

  const retry = () => {
    void fetchItemDetail(nodeId, detailSessionName, itemId).catch(() => {});
  };
  const resolved = detail?.item?.body.case === "tool" ? detail.item.body.value : call;

  if (resolved.kind === ToolKind.EDIT && changesOf(resolved).length > 0) {
    return (
      <div className="flex max-h-96 flex-col gap-2 overflow-auto py-1">
        {changesOf(resolved).map((c, i) => (
          <DiffView
            key={`${c.path}-${i}`}
            change={c}
            itemId={itemId}
            changeIndex={i}
            error={detail?.error}
            onRetry={retry}
          />
        ))}
      </div>
    );
  }
  if (resolved.detail.case === "shell") {
    return (
      <ShellDetailBlock
        itemId={itemId}
        call={resolved}
        command={resolved.detail.value.command}
        exitCode={resolved.detail.value.exitCode}
        error={detail?.error}
        onRetry={retry}
      />
    );
  }
  const file = toolFileOf(resolved);
  const hasOutput = resolved.output !== "" || resolved.outputTotalBytes > 0n;
  return (
    <div className="flex max-h-96 flex-col gap-1.5 overflow-auto py-1 select-text">
      {file && (
        <div className="flex min-w-0 items-baseline gap-2 text-xs">
          <span className="shrink-0 text-muted-foreground">文件</span>
          <FileLink path={file.path} line={file.line} className="font-mono text-subtle" />
        </div>
      )}
      {resolved.input && Object.keys(resolved.input).length > 0 && (
        <>
          <span className="text-muted-foreground text-xs">输入</span>
          <pre className={cn(blockClass, "whitespace-pre-wrap break-all")}>{JSON.stringify(resolved.input, null, 2)}</pre>
        </>
      )}
      <span className="text-muted-foreground text-xs">输出</span>
      {hasOutput ? (
        <div className={cn(blockClass, "max-h-80 text-subtle")}>
          <ToolOutput call={resolved} error={detail?.error} onRetry={retry} />
        </div>
      ) : (
        <span className="text-muted-foreground text-xs">无输出</span>
      )}
    </div>
  );
}

function ToolOutput({
  call,
  error,
  onRetry,
  className,
}: {
  call: ToolCall;
  error?: string;
  onRetry: () => void;
  className?: string;
}) {
  if (call.outputTotalBytes === 0n) {
    return call.output ? <pre className={cn("whitespace-pre-wrap break-all", className)}>{call.output}</pre> : null;
  }
  const omitted = Math.max(0, Number(call.outputTotalBytes) - utf8ByteLength(call.output) - utf8ByteLength(call.outputTail));
  return (
    <div className={cn("min-w-0", className)}>
      {call.output && <pre className="whitespace-pre-wrap break-all">{call.output}</pre>}
      {error ? (
        <div className="my-1.5 flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1 rounded bg-destructive/10 px-2 py-1 font-sans whitespace-normal text-destructive-foreground text-xs">
          <span className="min-w-0 flex-1 break-words">{error}</span>
          <Button type="button" size="xs" variant="ghost" className="shrink-0" onClick={onRetry}>
            <RotateCwIcon className="size-3" />
            重试
          </Button>
        </div>
      ) : (
        <div className="my-1.5 flex min-w-0 flex-wrap items-center gap-1.5 rounded bg-muted/60 px-2 py-1 font-sans whitespace-normal text-muted-foreground text-xs">
          <Spinner className="size-3 shrink-0" />
          <span className="min-w-0 break-words">… 省略 {formatBytes(omitted)}，正在加载 …</span>
        </div>
      )}
      {call.outputTail && <pre className="whitespace-pre-wrap break-all">{call.outputTail}</pre>}
    </div>
  );
}

function ShellDetailBlock({
  itemId,
  call,
  command,
  exitCode,
  error,
  onRetry,
}: {
  itemId: string;
  call: ToolCall;
  command: string;
  exitCode: number | undefined;
  error?: string;
  onRetry: () => void;
}) {
  const { nodeId, detailSessionName, onRunCommand } = useTimelineCtx();
  const { copyToClipboard } = useCopyToClipboard();
  const [menuOpen, setMenuOpen] = useState(false);
  const [copyingOutput, setCopyingOutput] = useState(false);
  const hasOutput = call.output !== "" || call.outputTotalBytes > 0n;

  const handleCopyOutput = async () => {
    if (copyingOutput) return;
    if (call.outputTotalBytes === 0n) {
      copyToClipboard(call.output);
      return;
    }
    setCopyingOutput(true);
    try {
      const full = await fetchItemDetail(nodeId, detailSessionName, itemId);
      if (full.body.case === "tool") copyToClipboard(full.body.value.output);
      setMenuOpen(false);
    } catch (err) {
      toast("复制输出失败", ConnectError.from(err).rawMessage, { tone: "error" });
    } finally {
      setCopyingOutput(false);
    }
  };

  return (
    <div className="py-1">
      <div className="relative rounded-lg border border-border/60 bg-code font-mono text-code-foreground text-xs leading-5">
        <div className="max-h-80 overflow-auto px-3 py-2.5 pe-9 select-text">
          <pre className="whitespace-pre-wrap break-all">$ {command}</pre>
          {hasOutput && <ToolOutput call={call} error={error} onRetry={onRetry} className="mt-1.5 text-muted-foreground" />}
          {exitCode !== undefined && exitCode !== 0 && (
            <div className="mt-1.5 text-destructive-foreground">exit {exitCode}</div>
          )}
        </div>
        <Menu open={menuOpen} onOpenChange={setMenuOpen}>
          <MenuTrigger
            aria-label={copyingOutput ? "正在加载输出" : "命令操作"}
            aria-busy={copyingOutput || undefined}
            className="absolute top-1.5 right-1.5 inline-flex size-6 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring/70"
          >
            {copyingOutput ? <Spinner className="size-3.5" /> : <MoreHorizontalIcon className="size-3.5" />}
          </MenuTrigger>
          <MenuPopup align="end">
            <MenuItem onClick={() => copyToClipboard(command)}>
              <CopyIcon />
              复制命令
            </MenuItem>
            {hasOutput && (
              <MenuItem
                disabled={copyingOutput}
                closeOnClick={call.outputTotalBytes === 0n}
                onClick={() => void handleCopyOutput()}
              >
                {copyingOutput ? <Spinner className="size-3.5" /> : <CopyIcon />}
                {copyingOutput ? "正在加载…" : "复制输出"}
              </MenuItem>
            )}
            {onRunCommand && (
              <MenuItem onClick={() => onRunCommand(command)}>
                <TerminalIcon />
                在终端运行
              </MenuItem>
            )}
          </MenuPopup>
        </Menu>
      </div>
    </div>
  );
}
