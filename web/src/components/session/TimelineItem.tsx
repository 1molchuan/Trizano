import {
  BotIcon,
  BrainIcon,
  CheckIcon,
  ChevronRightIcon,
  CircleDashedIcon,
  CircleDotIcon,
  CircleIcon,
  FilePenIcon,
  FileTextIcon,
  GlobeIcon,
  SearchIcon,
  ShieldQuestionIcon,
  SquareTerminalIcon,
  WrenchIcon,
  XIcon,
  type LucideIcon,
} from "lucide-react";
import { useState } from "react";

import {
  NoticeLevel,
  PromptOptionKind,
  PromptState,
  TodoState,
  ToolKind,
  ToolStatus,
  type FileChange,
  type Item,
  type Prompt,
  type ToolCall,
} from "@molchuan/proto/node/v1/item";

import { Markdown } from "~/components/Markdown";
import { Button } from "~/components/ui/button";
import { Spinner } from "~/components/ui/spinner";
import { cn } from "~/lib/utils";

export interface ItemActions {
  answer: (item: Item, option: string) => void;
}

export function TimelineItem({ item, actions }: { item: Item; actions: ItemActions }) {
  const body = item.body;
  switch (body.case) {
    case "user":
      return (
        <div className="flex justify-end">
          <div className="max-w-[80%] whitespace-pre-wrap break-words rounded-2xl rounded-br-sm border border-border bg-secondary px-4 py-3 text-sm leading-relaxed">
            {body.value.text}
          </div>
        </div>
      );
    case "text":
      return (
        <div className="min-w-0 px-1 py-0.5">
          <Markdown text={body.value.text} />
          {body.value.streaming && <StreamingDots />}
        </div>
      );
    case "reasoning":
      return <ReasoningRow text={body.value.text} streaming={body.value.streaming} />;
    case "tool":
      return <ToolRow call={body.value} />;
    case "prompt":
      return <PromptCard item={item} prompt={body.value} actions={actions} />;
    case "todos":
      return (
        <div className="rounded-xl border border-border/60 bg-card/40 px-3 py-2">
          <p className="mb-1.5 text-[10px] text-muted-foreground uppercase tracking-[0.14em]">待办</p>
          <ul className="space-y-1">
            {body.value.todos.map((t, i) => (
              <li key={i} className="flex items-start gap-2 text-sm">
                <TodoMark state={t.state} />
                <span className={cn(t.state === TodoState.COMPLETED && "text-muted-foreground line-through")}>{t.text}</span>
              </li>
            ))}
          </ul>
        </div>
      );
    case "notice":
      return (
        <p
          className={cn(
            "px-1 text-center text-xs",
            body.value.level === NoticeLevel.ERROR
              ? "text-destructive-foreground"
              : body.value.level === NoticeLevel.WARNING
                ? "text-warning-foreground"
                : "text-muted-foreground",
          )}
        >
          {body.value.text}
        </p>
      );
    case undefined:
      return null;
  }
}

function StreamingDots() {
  return (
    <span className="mt-1 inline-flex items-center gap-[3px]">
      <span className="size-1 animate-pulse rounded-full bg-muted-foreground/40" />
      <span className="size-1 animate-pulse rounded-full bg-muted-foreground/40 [animation-delay:200ms]" />
      <span className="size-1 animate-pulse rounded-full bg-muted-foreground/40 [animation-delay:400ms]" />
    </span>
  );
}

function ReasoningRow({ text, streaming }: { text: string; streaming: boolean }) {
  const [open, setOpen] = useState(false);
  const expanded = open || streaming;
  return (
    <div className="px-1">
      <button
        type="button"
        className="flex items-center gap-1.5 text-muted-foreground text-xs hover:text-foreground"
        onClick={() => setOpen(!open)}
      >
        <BrainIcon className="size-3.5" />
        {streaming ? "思考中…" : "思考过程"}
        <ChevronRightIcon className={cn("size-3 transition-transform", expanded && "rotate-90")} />
      </button>
      {expanded && text && (
        <div className="mt-1.5 border-border border-l-2 pl-3">
          <Markdown text={text} className="text-muted-foreground text-xs" />
        </div>
      )}
    </div>
  );
}

const toolIcons: Record<ToolKind, LucideIcon> = {
  [ToolKind.UNSPECIFIED]: WrenchIcon,
  [ToolKind.SHELL]: SquareTerminalIcon,
  [ToolKind.READ]: FileTextIcon,
  [ToolKind.EDIT]: FilePenIcon,
  [ToolKind.SEARCH]: SearchIcon,
  [ToolKind.FETCH]: GlobeIcon,
  [ToolKind.TASK]: BotIcon,
  [ToolKind.OTHER]: WrenchIcon,
};

function ToolRow({ call }: { call: ToolCall }) {
  const [open, setOpen] = useState(false);
  const Icon = toolIcons[call.kind];
  const changes = call.detail.case === "fileChanges" ? call.detail.value.changes : [];
  const expandable = call.output !== "" || changes.length > 0;
  return (
    <div className="rounded-lg px-1 py-0.5">
      <button
        type="button"
        className="flex w-full min-w-0 items-center gap-2 text-left disabled:cursor-default"
        onClick={() => setOpen(!open)}
        disabled={!expandable}
      >
        <Icon className="size-3.5 shrink-0 text-muted-foreground" />
        <span className="min-w-0 flex-1 truncate font-mono text-[12px] text-foreground/80">{call.title || call.name}</span>
        <ToolStatusMark status={call.status} />
      </button>
      {open && (
        <div className="mt-1.5 ml-5.5 space-y-2">
          {changes.map((c) => (
            <DiffBlock key={c.path} change={c} />
          ))}
          {call.output && (
            <pre className="max-h-80 overflow-auto rounded-lg border border-border bg-card/50 p-2.5 font-mono text-[11px] leading-4 whitespace-pre-wrap break-all text-foreground/80">
              {call.output}
            </pre>
          )}
        </div>
      )}
    </div>
  );
}

function ToolStatusMark({ status }: { status: ToolStatus }) {
  switch (status) {
    case ToolStatus.RUNNING:
      return <Spinner className="size-3 shrink-0 text-muted-foreground" />;
    case ToolStatus.COMPLETED:
      return <CheckIcon className="size-3.5 shrink-0 text-success" />;
    case ToolStatus.FAILED:
      return <XIcon className="size-3.5 shrink-0 text-destructive" />;
    case ToolStatus.CANCELED:
      return <XIcon className="size-3.5 shrink-0 text-muted-foreground" />;
    case ToolStatus.UNSPECIFIED:
      return null;
  }
}

function DiffBlock({ change }: { change: FileChange }) {
  return (
    <div className="overflow-hidden rounded-lg border border-border">
      <p className="border-border border-b bg-card/60 px-2.5 py-1 font-mono text-[11px] text-muted-foreground">{change.path}</p>
      <pre className="max-h-96 overflow-auto font-mono text-[11px] leading-4">
        {change.unifiedDiff.split("\n").map((line, i) => (
          <div
            key={i}
            className={cn(
              "px-2.5",
              line.startsWith("+++") || line.startsWith("---")
                ? "text-muted-foreground"
                : line.startsWith("+")
                  ? "bg-success/10 text-success-foreground"
                  : line.startsWith("-")
                    ? "bg-destructive/10 text-destructive-foreground"
                    : line.startsWith("@@")
                      ? "text-info-foreground"
                      : "text-foreground/70",
            )}
          >
            {line || " "}
          </div>
        ))}
      </pre>
    </div>
  );
}

function PromptCard({ item, prompt, actions }: { item: Item; prompt: Prompt; actions: ItemActions }) {
  if (prompt.state !== PromptState.PENDING) {
    const chosen = prompt.options.find((o) => o.id === prompt.answerOption);
    return (
      <p className="flex items-center gap-1.5 px-1 text-muted-foreground text-xs">
        <ShieldQuestionIcon className="size-3.5" />
        <span className="truncate">{prompt.title}</span>
        <span>·</span>
        <span>{prompt.state === PromptState.CANCELED ? "已取消" : (chosen?.label ?? prompt.answerOption)}</span>
      </p>
    );
  }
  return (
    <div className="rounded-xl border border-warning/40 bg-warning/6 p-3">
      <p className="mb-2 flex items-center gap-1.5 font-medium text-sm">
        <ShieldQuestionIcon className="size-4 text-warning-foreground" />
        {prompt.title}
      </p>
      {prompt.body && <Markdown text={prompt.body} className="mb-3 text-xs" />}
      <div className="flex flex-wrap gap-2">
        {prompt.options.map((o) => (
          <Button
            key={o.id}
            size="sm"
            variant={o.kind === PromptOptionKind.DENY ? "outline" : o.kind === PromptOptionKind.ALLOW_ONCE ? "default" : "secondary"}
            onClick={() => actions.answer(item, o.id)}
          >
            {o.label}
          </Button>
        ))}
      </div>
    </div>
  );
}

function TodoMark({ state }: { state: TodoState }) {
  switch (state) {
    case TodoState.COMPLETED:
      return <CheckIcon className="mt-0.5 size-3.5 shrink-0 text-success" />;
    case TodoState.IN_PROGRESS:
      return <CircleDotIcon className="mt-0.5 size-3.5 shrink-0 text-primary" />;
    case TodoState.PENDING:
      return <CircleIcon className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />;
    case TodoState.UNSPECIFIED:
      return <CircleDashedIcon className="mt-0.5 size-3.5 shrink-0 text-muted-foreground" />;
  }
}
