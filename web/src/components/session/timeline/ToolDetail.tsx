import { ToolKind, type ToolCall } from "@molchuan/proto/node/v1/item";

import { FileLink } from "~/components/panes/files/FileLink";
import { changesOf } from "~/lib/workLog";
import { cn } from "~/lib/utils";

import { DiffView } from "./DiffView";

const blockClass =
  "overflow-auto whitespace-pre-wrap break-all rounded-lg bg-code px-3 py-2 font-mono text-code-foreground text-xs leading-5";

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
export function ToolDetail({ call }: { call: ToolCall }) {
  if (call.kind === ToolKind.EDIT && changesOf(call).length > 0) {
    return (
      <div className="ms-7 flex max-h-96 flex-col gap-2 overflow-auto py-1">
        {changesOf(call).map((c) => (
          <DiffView key={c.path} change={c} />
        ))}
      </div>
    );
  }
  if (call.detail.case === "shell") {
    const { command, exitCode } = call.detail.value;
    return (
      <div className="ms-7 flex max-h-96 flex-col gap-1.5 overflow-auto py-1 select-text">
        <pre className={blockClass}>$ {command}</pre>
        {call.output && <pre className={cn(blockClass, "max-h-80 text-subtle")}>{call.output}</pre>}
        {exitCode !== undefined && exitCode !== 0 && (
          <span className="font-mono text-destructive-foreground text-xs">exit {exitCode}</span>
        )}
      </div>
    );
  }
  const file = toolFileOf(call);
  return (
    <div className="ms-7 flex max-h-96 flex-col gap-1.5 overflow-auto py-1 select-text">
      {file && (
        <div className="flex min-w-0 items-baseline gap-2 text-xs">
          <span className="shrink-0 text-muted-foreground">文件</span>
          <FileLink path={file.path} line={file.line} className="font-mono text-subtle" />
        </div>
      )}
      {call.input && Object.keys(call.input).length > 0 && (
        <>
          <span className="text-muted-foreground text-xs">输入</span>
          <pre className={blockClass}>{JSON.stringify(call.input, null, 2)}</pre>
        </>
      )}
      <span className="text-muted-foreground text-xs">输出</span>
      {call.output ? (
        <pre className={cn(blockClass, "max-h-80 text-subtle")}>{call.output}</pre>
      ) : (
        <span className="text-muted-foreground text-xs">无输出</span>
      )}
    </div>
  );
}
