// First-class native subagent card & live execution trace, after Claude Desktop
// and CodexHost subagent presentation patterns: shows live thinking, tool calls,
// token/tool counters, elapsed timer, prompt, and final result inline.

import { timestampMs, type Timestamp } from "@bufbuild/protobuf/wkt";
import {
  BotIcon,
  BrainIcon,
  CheckCircle2Icon,
  CircleSlashIcon,
  CircleXIcon,
  EyeIcon,
  FileTextIcon,
  GlobeIcon,
  SearchIcon,
  SquareIcon,
  SquarePenIcon,
  TerminalIcon,
  WrenchIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ToolStatus, type Item, type ToolCall } from "@molchuan/proto/node/v1/item";
import { TaskState, type Task } from "@molchuan/proto/node/v1/session";

import { Markdown, type MediaUrlResolver } from "~/components/Markdown";
import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { formatElapsed, formatTokens } from "~/lib/format";
import { useSetting } from "~/lib/settings";
import { cn } from "~/lib/utils";
import {
  categoryOf,
  changesOf,
  entryLabel,
  liveSubagentActivity,
  sumStats,
  thoughtPreview,
  type Category,
} from "~/lib/workLog";
import { nodeApi } from "~/rpc/client";
import { useIdeMode } from "~/state/panes";
import { timelineKey } from "~/state/store";
import { attempt } from "~/state/toast";

import { useTimelineCtx } from "./context";
import { DiffStat } from "./DiffView";
import { ToolDetail, toolFileOf } from "./ToolDetail";
import { useDisclosureHold } from "./useDisclosureHold";
import { Chevron, LogRow, useFold, WorkDetails } from "./WorkLog";

const toolIcons: Record<Category, LucideIcon> = {
  shell: TerminalIcon,
  read: EyeIcon,
  edit: SquarePenIcon,
  search: SearchIcon,
  fetch: GlobeIcon,
  task: BotIcon,
  other: WrenchIcon,
};

const EMPTY_ITEMS: Item[] = [];

type SubagentVisualState = "running" | "completed" | "failed" | "canceled";

function resolveState(call: ToolCall, task?: Task): SubagentVisualState {
  if (task) {
    switch (task.state) {
      case TaskState.RUNNING:
        return "running";
      case TaskState.FAILED:
        return "failed";
      case TaskState.STOPPED:
        return "canceled";
      case TaskState.COMPLETED:
        return "completed";
    }
  }
  switch (call.status) {
    case ToolStatus.FAILED:
      return "failed";
    case ToolStatus.CANCELED:
      return "canceled";
    case ToolStatus.COMPLETED:
      return "completed";
    default:
      return "running";
  }
}

export function SubagentCard({ item, call, forceOpen = false }: { item: Item; call: ToolCall; forceOpen?: boolean }) {
  const { nodeId, childrenByParent, tasksByToolItem, onOpenFile, resolveMediaUrl } = useTimelineCtx();
  const expandDefault = useSetting("expandWorkGroups");
  const [open, toggle] = useFold(forceOpen, expandDefault);
  const hold = useDisclosureHold(toggle);
  const [showPrompt, setShowPrompt] = useState(false);
  const [stopping, setStopping] = useState(false);

  const children = childrenByParent.get(item.id) ?? EMPTY_ITEMS;
  const task = tasksByToolItem.get(item.id);
  const sub = call.detail.case === "subagent" ? call.detail.value : undefined;
  const state = resolveState(call, task);
  const running = state === "running";

  const childToolCount = children.reduce((n, c) => (c.body.case === "tool" ? n + 1 : n), 0);
  const toolUses = Math.max(sub?.toolUses ?? 0, task?.toolUses ?? 0, childToolCount);
  const tokens = Number(sub?.tokens || task?.tokens || 0n);
  const role = sub?.subagentType || (call.name && call.name !== "Task" && call.name !== "Agent" && call.name !== "invoke_subagent" ? call.name : "");
  const title = call.title || task?.title || role || "子代理";
  const promptText = sub?.prompt || extractPromptFromInput(call);
  const model = sub?.model || "";
  const background = sub?.background || task?.background || false;
  const activity = liveSubagentActivity(children, call, task);

  const elapsed = useSubagentElapsed(task?.createTime ?? item.createTime, task?.endTime, running);

  const stop = async () => {
    if (!task) return;
    setStopping(true);
    await attempt("无法停止子代理", () => nodeApi(nodeId).sessions.stopTask({ name: task.name }));
    setStopping(false);
  };

  return (
    <div
      className={cn(
        "rounded-xl border transition-colors",
        running
          ? "border-info/35 bg-card/85 shadow-2xs"
          : state === "failed"
            ? "border-destructive/35 bg-card/70"
            : "border-border/80 bg-card/65 hover:border-border",
      )}
    >
      {/* Stopping a running subagent is at hand while it stays folded; the button sits beside the toggle, not in it. */}
      <div className="flex items-start">
        <button
          type="button"
          aria-expanded={open}
          onClick={hold}
          className="flex min-w-0 flex-1 cursor-pointer flex-col gap-1 rounded-xl px-3 py-2.5 text-left outline-none focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-ring/70"
        >
          <div className="flex min-w-0 items-center gap-2">
            <StateIcon state={state} />
            {role && (
              <span className="shrink-0 rounded-md bg-accent/80 px-1.5 py-0.5 font-medium text-[11px] text-muted-foreground">
                {role}
              </span>
            )}
            <span className="min-w-0 flex-1 truncate font-medium text-foreground text-sm">{title}</span>
            <span className="flex shrink-0 items-center gap-2 text-muted-foreground text-xs tabular-nums">
              {toolUses > 0 && <span>{toolUses} 次工具</span>}
              {tokens > 0 && <span>{formatTokens(BigInt(tokens))}</span>}
              {elapsed && <span>{elapsed}</span>}
              <Chevron open={open} />
            </span>
          </div>
          {!open && activity && (
            <div className="flex min-w-0 items-center gap-1.5 ps-6 text-xs">
              <ActivityIcon kind={activity.kind} />
              <span className={cn("min-w-0 flex-1 truncate", activity.live ? "shimmer-text" : "text-muted-foreground")}>
                {activity.text}
              </span>
            </div>
          )}
        </button>
        {running && task && (
          <Button
            size="xs"
            variant="outline"
            className="me-2 mt-2 h-6 shrink-0 gap-1 px-2 text-xs"
            disabled={stopping}
            onClick={() => void stop()}
          >
            <SquareIcon className="size-2.5 fill-current" />
            停止
          </Button>
        )}
      </div>

      {open && (
        <div className="space-y-2.5 border-divider/70 border-t px-3 py-2.5">
          {(model || background || promptText) && (
            <div className="flex flex-wrap items-center gap-1.5 text-xs">
              {model && (
                <span className="rounded-md border border-border/70 bg-background/70 px-1.5 py-0.5 font-mono text-[11px] text-muted-foreground">
                  {model}
                </span>
              )}
              {background && (
                <span className="rounded-md bg-accent/70 px-1.5 py-0.5 text-[11px] text-muted-foreground">后台运行</span>
              )}
              {promptText && (
                <button
                  type="button"
                  aria-expanded={showPrompt}
                  onClick={() => setShowPrompt((v) => !v)}
                  className="inline-flex cursor-pointer items-center gap-1 rounded-md px-1.5 py-0.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
                >
                  <FileTextIcon className="size-3" />
                  <span>{showPrompt ? "收起任务指令" : "查看任务指令"}</span>
                </button>
              )}
            </div>
          )}

          {showPrompt && promptText && (
            <div className="max-h-48 overflow-auto rounded-lg bg-code/60 px-3 py-2 text-muted-foreground text-xs pane-scroll select-text">
              <Markdown text={promptText} onOpenFile={onOpenFile} resolveMediaUrl={resolveMediaUrl} className="text-xs" />
            </div>
          )}

          <SubagentTrace
            childrenItems={children}
            running={running}
            summary={task?.summary || sub?.progress}
            output={call.output}
            onOpenFile={onOpenFile}
            resolveMediaUrl={resolveMediaUrl}
          />
        </div>
      )}
    </div>
  );
}

/**
 * Reusable live execution trace of a native subagent (thoughts, tool calls,
 * intermediate/final text), shared between inline SubagentCard and TasksPane TaskRow.
 */
export function SubagentTrace({
  childrenItems,
  running,
  summary,
  output,
  onOpenFile,
  resolveMediaUrl,
  maxHeightClass = "max-h-96",
}: {
  childrenItems: Item[];
  running: boolean;
  summary?: string;
  output?: string;
  onOpenFile?: (path: string, line?: number) => void;
  resolveMediaUrl?: MediaUrlResolver;
  maxHeightClass?: string;
}) {
  const scrollerRef = useRef<HTMLDivElement>(null);
  const pinnedRef = useRef(true);

  useEffect(() => {
    const el = scrollerRef.current;
    if (el && running && pinnedRef.current) {
      el.scrollTop = el.scrollHeight;
    }
  }, [childrenItems, running, summary]);

  const handleScroll = () => {
    const el = scrollerRef.current;
    if (!el) return;
    pinnedRef.current = el.scrollHeight - el.scrollTop - el.clientHeight < 36;
  };

  const lastChildText = childrenItems.findLast((it) => it.body.case === "text");
  const lastTextContent = lastChildText?.body.case === "text" ? lastChildText.body.value.text.trim() : "";
  const trimmedOutput = (output ?? "").trim();
  const showSeparateOutput = !running && trimmedOutput !== "" && trimmedOutput !== lastTextContent;

  return (
    <div className="space-y-2">
      {childrenItems.length > 0 ? (
        <div
          ref={scrollerRef}
          onScroll={handleScroll}
          className={cn(
            "ms-1 space-y-1 overflow-y-auto border-divider border-s ps-3 pane-scroll",
            maxHeightClass,
          )}
        >
          {childrenItems.map((child, idx) => (
            <div key={child.id} data-item-id={child.id}>
              <SubagentStepRow
                item={child}
                isLast={idx === childrenItems.length - 1}
                onOpenFile={onOpenFile}
                resolveMediaUrl={resolveMediaUrl}
              />
            </div>
          ))}
        </div>
      ) : (
        <div className="flex items-center gap-2 text-muted-foreground text-xs">
          {running && <Spinner className="size-3 shrink-0" />}
          {summary ? (
            <Markdown text={summary} onOpenFile={onOpenFile} resolveMediaUrl={resolveMediaUrl} className="text-xs" />
          ) : (
            <span>{running ? "子代理正在执行…" : "暂无详细过程记录"}</span>
          )}
        </div>
      )}

      {showSeparateOutput && (
        <div className="space-y-1 border-divider/60 border-t pt-2 select-text">
          <div className="font-medium text-[11px] text-muted-foreground">返回结果</div>
          <div className="max-h-72 overflow-auto pane-scroll">
            <Markdown text={trimmedOutput} onOpenFile={onOpenFile} resolveMediaUrl={resolveMediaUrl} className="text-sm" />
          </div>
        </div>
      )}
    </div>
  );
}

function SubagentStepRow({
  item,
  isLast,
  onOpenFile,
  resolveMediaUrl,
}: {
  item: Item;
  isLast: boolean;
  onOpenFile?: (path: string, line?: number) => void;
  resolveMediaUrl?: MediaUrlResolver;
}) {
  const { nodeId, session } = useTimelineCtx();
  const ide = useIdeMode(nodeId && session ? timelineKey(nodeId, session.name) : "");
  const b = item.body;
  if (b.case === "reasoning") {
    const preview = thoughtPreview(b.value.text);
    const streaming = b.value.streaming;
    const label = (
      <span className={cn(streaming && "shimmer-text")}>
        <span>{streaming ? "思考中…" : "思考"}</span>
        {preview && <span className={cn(!streaming && "text-foreground/75")}> {preview}</span>}
      </span>
    );
    return (
      <div>
        <LogRow
          icon={<BrainIcon />}
          label={label}
          chevron={b.value.text.length > 0}
          details={
            b.value.text ? (
              <WorkDetails>
                <Markdown text={b.value.text} onOpenFile={onOpenFile} resolveMediaUrl={resolveMediaUrl} className="text-muted-foreground text-xs" />
              </WorkDetails>
            ) : undefined
          }
        />
        {streaming && isLast && b.value.text && (
          <div className="ms-7 line-clamp-3 whitespace-pre-wrap text-muted-foreground/85 text-xs leading-relaxed">
            {b.value.text.trim()}
          </div>
        )}
      </div>
    );
  }

  if (b.case === "tool") {
    const call = b.value;
    const cat = categoryOf(call);
    const Icon = toolIcons[cat];
    const lbl = entryLabel(item);
    const active = call.status === ToolStatus.RUNNING;
    const failed = call.status === ToolStatus.FAILED;
    const stat = sumStats(changesOf(call));
    const file = ide && onOpenFile ? toolFileOf(call) : undefined;
    return (
      <LogRow
        icon={active ? <Spinner className="size-3.5 text-info" /> : <Icon />}
        label={
          <span className={cn(active && "shimmer-text")}>
            <span className={cn(failed && "text-destructive-foreground")}>{lbl.verb}</span>
            {lbl.target && (
              <>
                {" "}
                <span className={cn(lbl.code && "font-mono text-[0.9em]", !active && "text-foreground/80")}>{lbl.target}</span>
              </>
            )}
          </span>
        }
        trailing={
          <>
            {stat.adds + stat.dels > 0 && <DiffStat adds={stat.adds} dels={stat.dels} />}
            {failed && <XIcon className="size-3 shrink-0 text-destructive-foreground" />}
          </>
        }
        details={<ToolDetail call={call} />}
        onClick={file ? () => onOpenFile!(file.path, file.line) : undefined}
      />
    );
  }

  if (b.case === "text" && b.value.text.trim()) {
    return (
      <div className="rounded-lg bg-background/60 px-2.5 py-2 text-sm select-text">
        <Markdown text={b.value.text} onOpenFile={onOpenFile} resolveMediaUrl={resolveMediaUrl} className="text-sm" />
      </div>
    );
  }

  return null;
}

function StateIcon({ state }: { state: SubagentVisualState }) {
  switch (state) {
    case "running":
      return <Spinner aria-label="子代理运行中" className="size-4 shrink-0 text-info" />;
    case "completed":
      return <CheckCircle2Icon aria-label="子代理已完成" className="size-4 shrink-0 text-emerald-600 dark:text-emerald-400" />;
    case "failed":
      return <CircleXIcon aria-label="子代理失败" className="size-4 shrink-0 text-destructive-foreground" />;
    case "canceled":
      return <CircleSlashIcon aria-label="子代理已停止" className="size-4 shrink-0 text-muted-foreground" />;
  }
}

function ActivityIcon({ kind }: { kind: "thinking" | "tool" | "summary" | "text" }) {
  switch (kind) {
    case "thinking":
      return <BrainIcon className="size-3 shrink-0 text-muted-foreground" />;
    case "tool":
      return <WrenchIcon className="size-3 shrink-0 text-muted-foreground" />;
    default:
      return <BotIcon className="size-3 shrink-0 text-muted-foreground" />;
  }
}

function useSubagentElapsed(start: Timestamp | undefined, end: Timestamp | undefined, running: boolean): string | undefined {
  const [now, setNow] = useState(Date.now);
  useEffect(() => {
    if (!running || !start) return;
    const id = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(id);
  }, [running, start]);
  if (!start) return undefined;
  if (!running && !end) return undefined;
  const endMs = running ? now : timestampMs(end!);
  const sec = Math.max(0, (endMs - timestampMs(start)) / 1000);
  return sec < 1 ? "1 秒" : formatElapsed(sec);
}

function extractPromptFromInput(call: ToolCall): string {
  const input = call.input;
  if (!input) return "";
  for (const key of ["prompt", "Prompt", "message", "Message", "task"]) {
    const v = input[key];
    if (typeof v === "string" && v.trim()) return v.trim();
  }
  return "";
}
