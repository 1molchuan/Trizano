// After t3code apps/web/src/components/chat/TimelinePendingApprovalRow.tsx (MIT, see web/LICENSE-t3code).

import { ChevronDownIcon, ShieldIcon, ShieldQuestionIcon } from "lucide-react";
import { useState } from "react";

import { PromptOptionKind, PromptState, type Item, type Prompt, type PromptOption } from "@molchuan/proto/node/v1/item";

import { Markdown } from "~/components/Markdown";
import { partitionApprovalOptions } from "~/components/session/composer/PendingPromptPanel";
import { Button } from "~/components/ui/button";
import { Menu, MenuItem, MenuPopup, MenuTrigger } from "~/components/ui/menu";
import { cn } from "~/lib/utils";

import { AnsweredRow } from "./AnsweredRow";
import { useTimelineCtx } from "./context";
import { WorkLine } from "./WorkLog";

/** A tool approval the agent waits on, answered in place. */
export function ApprovalRow({ item, prompt }: { item: Item; prompt: Prompt }) {
  const { onAnswer, onOpenFile, resolveMediaUrl } = useTimelineCtx();
  const [chosen, setChosen] = useState<string>();
  if (chosen !== undefined) {
    return <AnsweredRow item={item} prompt={{ ...prompt, state: PromptState.ANSWERED, answerOption: chosen }} />;
  }

  // Shown as answered at once, and offered again if the answer did not go through.
  const answer = async (o: PromptOption) => {
    setChosen(o.id);
    if (!(await onAnswer(item, o.id))) setChosen(undefined);
  };
  const { deny, allowOnce, allowAlways, more } = partitionApprovalOptions(prompt.options);
  return (
    <div role="group" aria-label={prompt.title} className="px-0.5 py-0.5">
      <WorkLine
        icon={<ShieldQuestionIcon />}
        wrap
        label={
          <span className="text-foreground">
            需要批准：<span className="select-text">{prompt.title}</span>
          </span>
        }
      />
      <div className="ms-7.5 flex min-w-0 flex-col gap-2 pb-1">
        {prompt.body && (
          <div className="max-h-[200px] overflow-auto">
            <Markdown text={prompt.body} onOpenFile={onOpenFile} resolveMediaUrl={resolveMediaUrl} className="text-sm" />
          </div>
        )}
        <div className="flex flex-wrap items-center gap-2">
          <span className="inline-flex items-center gap-1 text-warning-foreground text-xs">
            <ShieldIcon className="size-3 shrink-0" />
            等待你的决定
          </span>
          {deny && (
            <Button variant="secondary" size="xs" onClick={() => void answer(deny)}>
              {deny.label}
            </Button>
          )}
          {allowAlways && (
            <Button
              variant="outline"
              size="xs"
              title={allowAlways.label}
              className="max-w-64 truncate"
              onClick={() => void answer(allowAlways)}
            >
              {allowAlways.label}
            </Button>
          )}
          {allowOnce && (
            <Button size="xs" onClick={() => void answer(allowOnce)}>
              {allowOnce.label}
            </Button>
          )}
          {more.length > 0 && (
            <Menu>
              <MenuTrigger render={<Button variant="ghost" size="xs" />}>
                更多
                <ChevronDownIcon />
              </MenuTrigger>
              <MenuPopup align="start">
                {more.map((o) => (
                  <MenuItem
                    key={o.id}
                    className={cn(o.kind === PromptOptionKind.DENY && "text-destructive")}
                    onClick={() => void answer(o)}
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
  );
}
