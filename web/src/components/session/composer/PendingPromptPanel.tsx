// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerPendingUserInputPanel.tsx.

import { ChevronDownIcon, ChevronUpIcon, ShieldQuestionIcon } from "lucide-react";
import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from "react";

import { PromptKind, PromptOptionKind, PromptState, type Item, type Prompt, type PromptOption } from "@molchuan/proto/node/v1/item";

import { Markdown } from "~/components/Markdown";
import { Button } from "~/components/ui/button";
import { Kbd } from "~/components/ui/kbd";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { cn } from "~/lib/utils";

/** Answers a prompt; resolves to whether the node took the answer. */
export type AnswerFn = (item: Item, option: string, answers?: string[][], text?: string) => Promise<boolean>;

/** What a waiting question or plan puts into the composer. */
export interface PromptSlots {
  attached?: ReactNode; // the panel over the input
  placeholder?: string;
  primary?: ReactNode; // in place of the send button
  onSubmit?: () => void; // what Enter and the send button do instead of sending
}

function isPendingPrompt(it: Item): boolean {
  return (
    it.body.case === "prompt" &&
    it.body.value.state === PromptState.PENDING &&
    (it.body.value.kind === PromptKind.QUESTION ||
      it.body.value.kind === PromptKind.PLAN ||
      it.body.value.kind === PromptKind.TOOL_APPROVAL)
  );
}

/** The latest pending prompt the agent waits on (question, plan, or tool approval). */
export function pendingPrompt(items: Item[] | undefined): Item | undefined {
  return items?.findLast(isPendingPrompt);
}

/** Number of currently pending prompts waiting in the timeline. */
export function pendingPromptCount(items: Item[] | undefined): number {
  if (!items) return 0;
  let count = 0;
  for (const it of items) {
    if (isPendingPrompt(it)) count++;
  }
  return count;
}

interface Draft {
  item: string;
  index: number; // the question shown
  chosen: string[][]; // labels picked, per question
  own: string[]; // free answers of the questions not shown; the shown one's is the composer text
  collapsed: boolean;
}

const freshDraft = (item: Item, prompt: Prompt): Draft => ({
  item: item.id,
  index: 0,
  chosen: prompt.questions.map(() => []),
  own: prompt.questions.map(() => ""),
  collapsed: false,
});

/**
 * Turns the pending prompt into composer slots. The composer's text is the
 * free answer to the shown question, or the feedback that sends a plan back.
 * Once an answer is on its way the panel takes no other until the prompt
 * goes, or the answer failed.
 */
export function usePromptSlots({
  item,
  pendingCount = item ? 1 : 0,
  agentTitle,
  text,
  setText,
  onAnswer,
}: {
  item: Item | undefined;
  pendingCount?: number;
  agentTitle: string;
  text: string;
  setText: (text: string) => void;
  onAnswer: AnswerFn;
}): PromptSlots {
  const [held, setHeld] = useState<Draft>();
  const [answering, setAnswering] = useState<string>(); // the prompt an answer went to
  const prompt = item?.body.case === "prompt" ? item.body.value : undefined;
  const slots = (() => {
    if (!item || !prompt) return undefined;
    const draft = held?.item === item.id ? held : freshDraft(item, prompt);
    const update = (f: (d: Draft) => Draft) => setHeld((h) => f(h?.item === item.id ? h : freshDraft(item, prompt)));
    const busy = answering === item.id;
    const answer: AnswerFn = async (...args) => {
      if (busy) return false;
      setAnswering(item.id);
      const ok = await onAnswer(...args);
      if (ok) setText("");
      else setAnswering(undefined);
      return ok;
    };
    const args = { item, prompt, draft, update, text, setText, busy, pendingCount, onAnswer: answer };
    if (prompt.kind === PromptKind.PLAN) return planSlots({ ...args, agentTitle });
    if (prompt.kind === PromptKind.TOOL_APPROVAL) return approvalSlots(args);
    return questionSlots(args);
  })();
  useDigitShortcuts(slots?.choose);
  return slots ?? {};
}

/** Keys 1–9 pick a choice, unless the person is typing somewhere. */
function useDigitShortcuts(choose: ((i: number) => void) | undefined) {
  useEffect(() => {
    if (!choose) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || e.metaKey || e.ctrlKey || e.altKey) return;
      const target = e.target as HTMLElement;
      if (target.isContentEditable || target.closest("input, textarea, select, [role=dialog], [data-slot$=popup]")) return;
      const digit = Number.parseInt(e.key, 10);
      if (!(digit >= 1 && digit <= 9)) return;
      e.preventDefault();
      choose(digit - 1);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [choose]);
}

interface SlotArgs {
  item: Item;
  prompt: Prompt;
  draft: Draft;
  update: (f: (d: Draft) => Draft) => void;
  text: string;
  setText: (text: string) => void;
  busy: boolean; // an answer is on its way
  pendingCount: number;
  onAnswer: AnswerFn;
}

type Slots = PromptSlots & { choose?: (i: number) => void };

function questionSlots({ item, prompt, draft, update, text, setText, busy, onAnswer }: SlotArgs): Slots {
  const { index, chosen, own } = draft;
  const question = prompt.questions[index]!;
  const last = index === prompt.questions.length - 1;
  const ownAt = (i: number) => (i === index ? text : own[i]!).trim();
  const answerAt = (i: number) => {
    const typed = ownAt(i);
    if (!typed) return chosen[i]!;
    return prompt.questions[i]!.multiSelect ? [...chosen[i]!, typed] : [typed];
  };
  const canAdvance = question.optional || answerAt(index).length > 0;
  const submit = prompt.options.find((o) => o.kind === PromptOptionKind.ALLOW_ONCE)!;
  const decline = prompt.options.find((o) => o.kind === PromptOptionKind.DENY)!;

  const go = (to: number, typed = text) => {
    update((d) => ({ ...d, index: to, own: d.own.with(index, typed) }));
    setText(own[to]!);
  };
  const advance = () => {
    if (!canAdvance) return;
    if (!last) return go(index + 1);
    void onAnswer(item, submit.id, prompt.questions.map((_, i) => answerAt(i)));
  };
  const choose = (i: number) => {
    if (i >= question.choices.length || draft.collapsed || busy) return;
    const label = question.choices[i]!.label;
    const labels = chosen[index]!;
    const next = !question.multiSelect ? [label] : labels.includes(label) ? labels.filter((l) => l !== label) : [...labels, label];
    update((d) => ({ ...d, chosen: d.chosen.with(index, next) }));
    // For single-select, a picked choice answers instead of the typed text.
    if (!question.multiSelect) setText("");
    if (!question.multiSelect && !last) setTimeout(() => go(index + 1, ""), 200);
  };
  const picked = (label: string) => (question.multiSelect || !text.trim()) && chosen[index]!.includes(label);

  return {
    choose,
    placeholder: question.choices.length > 0 ? "选一个，或者直接写你的回答" : question.optional ? "选填，留空可直接继续" : "写下你的回答",
    onSubmit: advance,
    primary: (
      <div className="flex shrink-0 items-center gap-1">
        <Button variant="ghost" size="xs" className="text-muted-foreground" disabled={busy} onClick={() => void onAnswer(item, decline.id)}>
          跳过
        </Button>
        {index > 0 && (
          <Button variant="ghost" size="xs" disabled={busy} onClick={() => go(index - 1)}>
            上一题
          </Button>
        )}
        <button
          type="button"
          disabled={busy || !canAdvance}
          onClick={advance}
          className="h-7 cursor-pointer rounded-full bg-primary px-4 font-medium text-primary-foreground text-sm transition-opacity hover:bg-primary/90 disabled:cursor-default disabled:opacity-40"
        >
          {last ? "提交" : "下一题"}
        </button>
      </div>
    ),
    attached: (
      <div>
        <button
          type="button"
          onClick={() => update((d) => ({ ...d, collapsed: !d.collapsed }))}
          aria-expanded={!draft.collapsed}
          className="flex w-full cursor-pointer items-center gap-2 px-4 py-1.5 text-left text-sm"
        >
          <span className="shrink-0 text-muted-foreground">{question.header || prompt.title}</span>
          {draft.collapsed && <span className="min-w-0 flex-1 truncate text-foreground/80">{question.question}</span>}
          <span className="ms-auto flex shrink-0 items-center gap-1 text-muted-foreground text-xs tabular-nums">
            {prompt.questions.length > 1 && `${index + 1}/${prompt.questions.length}`}
            <ChevronDownIcon className={cn("size-3.5 transition-transform", draft.collapsed && "rotate-180")} />
          </span>
        </button>
        {!draft.collapsed && (
          <div className="max-h-[40dvh] overflow-y-auto ps-4 pe-3 pb-1">
            <Markdown text={question.question} className="text-foreground/85" />
            {question.multiSelect && <p className="mt-0.5 text-muted-foreground text-xs">可多选</p>}
            {question.choices.length > 0 && (
              <div className="-ms-2 mt-1.5">
                {question.choices.map((c, i) => (
                  <button
                    key={`${i}-${c.label}`}
                    type="button"
                    aria-pressed={picked(c.label)}
                    disabled={busy}
                    onClick={() => choose(i)}
                    className={cn(
                      "flex w-full cursor-pointer items-start gap-2.5 rounded-md py-1.5 ps-2 text-left outline-none transition-colors focus-visible:ring-1 focus-visible:ring-primary/25 focus-visible:ring-inset",
                      picked(c.label) ? "text-foreground" : "text-foreground/70 hover:bg-foreground/[0.04]",
                    )}
                  >
                    <span className="flex h-5 shrink-0 items-center">
                      <Mark multi={question.multiSelect} checked={picked(c.label)} />
                    </span>
                    <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                      <span className="font-medium text-sm">{c.label}</span>
                      {c.description && c.description !== c.label && <span className="text-2xs text-subtle">{c.description}</span>}
                    </span>
                    {i < 9 && (
                      <span className="flex h-5 w-7 shrink-0 items-center justify-center">
                        <Kbd>{i + 1}</Kbd>
                      </span>
                    )}
                  </button>
                ))}
              </div>
            )}
          </div>
        )}
      </div>
    ),
  };
}

function Mark({ multi, checked }: { multi: boolean; checked: boolean }) {
  return (
    <span
      aria-hidden
      className={cn(
        "relative inline-flex size-4 shrink-0 items-center justify-center border border-foreground/55 bg-background",
        multi ? "rounded-[4px]" : "rounded-full",
      )}
    >
      {checked &&
        (multi ? (
          <span className="-inset-px absolute flex items-center justify-center rounded-[4px] bg-primary text-primary-foreground">
            <svg viewBox="0 0 12 12" className="size-3" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
              <path d="M2.5 6.2 5 8.5 9.5 3.5" />
            </svg>
          </span>
        ) : (
          <span className="-inset-px absolute flex items-center justify-center rounded-full bg-primary before:size-1.5 before:rounded-full before:bg-primary-foreground" />
        ))}
    </span>
  );
}

function planSlots({ item, prompt, agentTitle, text, busy, onAnswer }: SlotArgs & { agentTitle: string }): Slots {
  const execute = prompt.options.find((o) => o.kind === PromptOptionKind.ALLOW_ONCE)!;
  const always = prompt.options.find((o) => o.kind === PromptOptionKind.ALLOW_ALWAYS);
  const keep = prompt.options.find((o) => o.kind === PromptOptionKind.DENY)!;
  const feedback = text.trim();
  const sendBack = () => void onAnswer(item, keep.id, undefined, feedback);
  return {
    placeholder: "写下修改意见，或直接执行计划",
    ...(feedback ? { onSubmit: sendBack } : {}),
    attached: (
      <PlanPanel key={item.id} title={`${agentTitle} 提出了计划`} body={prompt.body}>
        <Button variant="secondary" size="sm" disabled={busy} onClick={sendBack}>
          {feedback ? "按意见修改" : keep.label}
        </Button>
        <div className="flex">
          <Button size="sm" disabled={busy} className={cn(always && "rounded-e-none")} onClick={() => void onAnswer(item, execute.id)}>
            {execute.label}
          </Button>
          {always && (
            <Menu>
              <MenuTrigger
                disabled={busy}
                render={<Button size="sm" aria-label="更多执行方式" className="rounded-s-none border-s-primary-foreground/20 px-1.5" />}
              >
                <ChevronDownIcon />
              </MenuTrigger>
              <MenuPopup side="top" align="end">
                <MenuItem onClick={() => void onAnswer(item, always.id)}>{always.label}</MenuItem>
              </MenuPopup>
            </Menu>
          )}
        </div>
      </PlanPanel>
    ),
  };
}

/**
 * Splits tool-approval options into directly actionable controls:
 * primary deny, primary single-use allow, primary session/class allow,
 * and any extra options behind the overflow menu.
 */
export function partitionApprovalOptions(options: readonly PromptOption[]) {
  const deny = options.find((o) => o.kind === PromptOptionKind.DENY);
  const allowOnce =
    options.find((o) => o.kind === PromptOptionKind.ALLOW_ONCE) ??
    options.find((o) => o !== deny && o.kind !== PromptOptionKind.ALLOW_ALWAYS);
  const allowAlways = options.find((o) => o.kind === PromptOptionKind.ALLOW_ALWAYS && o !== allowOnce);
  const more = options.filter((o) => o !== deny && o !== allowOnce && o !== allowAlways);
  return { deny, allowOnce, allowAlways, more };
}

/** Docked tool-approval panel over the composer so a pending approval is always reachable regardless of scroll position. */
function approvalSlots({ item, prompt, draft, update, busy, pendingCount, onAnswer }: SlotArgs): PromptSlots & { choose?: (i: number) => void } {
  const { deny, allowOnce, allowAlways, more } = partitionApprovalOptions(prompt.options);
  const hasBody = prompt.body.trim().length > 0;
  const toggleCollapse = () => update((d) => ({ ...d, collapsed: !d.collapsed }));

  return {
    attached: (
      <div key={item.id} role="region" aria-label={prompt.title} className="flex flex-col gap-2 px-4 pt-2.5 pb-1.5">
        <div className="flex items-start justify-between gap-2">
          <div className="flex min-w-0 items-center gap-1.5 text-xs">
            <ShieldQuestionIcon className="size-3.5 shrink-0 text-amber-600 dark:text-amber-300" />
            <span className="truncate font-medium text-foreground">
              需要批准：<span className="select-text font-normal">{prompt.title}</span>
            </span>
          </div>
          {hasBody && (
            <button
              type="button"
              aria-label={draft.collapsed ? "展开详情" : "收起详情"}
              onClick={toggleCollapse}
              className="inline-flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
            >
              {draft.collapsed ? <ChevronDownIcon className="size-3.5" /> : <ChevronUpIcon className="size-3.5" />}
            </button>
          )}
        </div>
        {hasBody && !draft.collapsed && (
          <div className="max-h-[160px] overflow-auto rounded-lg border border-divider/70 bg-background/60 px-3 py-2">
            <Markdown text={prompt.body} className="text-xs" />
          </div>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-amber-600 text-xs dark:text-amber-300/90">等待你的批准</span>
          {pendingCount > 1 && (
            <span className="rounded-full bg-amber-500/12 px-2 py-0.5 text-2xs text-amber-700 tabular-nums dark:text-amber-300">
              还有 {pendingCount - 1} 项待处理
            </span>
          )}
          <div className="ms-auto flex flex-wrap items-center gap-2">
            {deny && (
              <Button variant="secondary" size="xs" disabled={busy} onClick={() => void onAnswer(item, deny.id)}>
                {deny.label}
              </Button>
            )}
            {allowAlways && (
              <Button
                variant="outline"
                size="xs"
                disabled={busy}
                title={allowAlways.label}
                className="max-w-64 truncate"
                onClick={() => void onAnswer(item, allowAlways.id)}
              >
                {allowAlways.label}
              </Button>
            )}
            {allowOnce && (
              <Button size="xs" disabled={busy} onClick={() => void onAnswer(item, allowOnce.id)}>
                {allowOnce.label}
              </Button>
            )}
            {more.length > 0 && (
              <Menu>
                <MenuTrigger disabled={busy} render={<Button variant="ghost" size="xs" />}>
                  更多
                  <ChevronDownIcon />
                </MenuTrigger>
                <MenuPopup side="top" align="end">
                  {more.map((o) => (
                    <MenuItem
                      key={o.id}
                      className={cn(o.kind === PromptOptionKind.DENY && "text-destructive")}
                      onClick={() => void onAnswer(item, o.id)}
                    >
                      {o.label}
                    </MenuItem>
                  ))}
                </MenuPopup>
              </Menu>
            )}
          </div>
        </div>
      </div>
    ),
  };
}

/** Plans taller than this show their start, faded out, until expanded. */
const PLAN_PEEK_PX = 300;

function PlanPanel({ title, body, children }: { title: string; body: string; children: ReactNode }) {
  const [expanded, setExpanded] = useState(false);
  const [long, setLong] = useState(false);
  const content = useRef<HTMLDivElement>(null);

  useLayoutEffect(() => {
    const el = content.current!;
    const observer = new ResizeObserver(() => setLong(el.offsetHeight > PLAN_PEEK_PX));
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  return (
    <div className="flex flex-col gap-2 px-4 pt-2.5 pb-1">
      <p className="text-muted-foreground text-xs">{title}</p>
      <div
        className={cn(
          long && !expanded && "max-h-[300px] overflow-hidden [mask-image:linear-gradient(to_bottom,black_calc(100%-40px),transparent)]",
          expanded && "max-h-[50dvh] overflow-y-auto",
        )}
      >
        <div ref={content}>
          <Markdown text={body} />
        </div>
      </div>
      <div className="flex items-center gap-2">
        {long && (
          <Button variant="link" size="xs" className="px-0 text-muted-foreground" onClick={() => setExpanded(!expanded)}>
            {expanded ? "收起计划" : "查看完整计划"}
          </Button>
        )}
        <div className="ms-auto flex items-center gap-2">{children}</div>
      </div>
    </div>
  );
}
