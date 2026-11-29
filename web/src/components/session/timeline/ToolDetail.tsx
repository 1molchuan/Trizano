import { ToolKind, type ToolCall } from "@molchuan/proto/node/v1/item";

import { changesOf } from "~/lib/workLog";
import { cn } from "~/lib/utils";

import { DiffView } from "./DiffView";

const blockClass =
  "overflow-auto whitespace-pre-wrap break-all rounded-lg bg-code px-3 py-2 font-mono text-code-foreground text-xs leading-5";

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
  return (
    <div className="ms-7 flex max-h-96 flex-col gap-1.5 overflow-auto py-1 select-text">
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
