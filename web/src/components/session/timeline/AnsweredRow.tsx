import { PromptKind, type Item, type Prompt } from "@trizano/proto/node/v1/item";

import { answerText } from "~/lib/prompts";
import { cn } from "~/lib/utils";
import { entryLabel, refused } from "~/lib/workLog";

import { useGatedTool } from "./context";
import { PlanCard } from "./PlanCard";
import { LogRow, RowTime, WorkDetails } from "./WorkLog";

/** A prompt someone answered, or the turn canceled: what was decided, and for questions the answers. */
export function AnsweredRow({ item, prompt }: { item: Item; prompt: Prompt }) {
  const label = entryLabel(item, useGatedTool(prompt.toolItem));
  const plan = prompt.kind === PromptKind.PLAN;
  const line = (
    <LogRow
      label={
        <>
          <span className={cn(refused(prompt) ? "text-destructive-foreground" : "text-subtle")}>{label.verb}</span>
          {label.target && <span className="text-muted-foreground"> {label.target}</span>}
        </>
      }
      trailing={<RowTime time={item.createTime} />}
      chevron={plan}
      details={
        plan ? (
          <WorkDetails className="max-h-none">
            <PlanCard text={prompt.body} />
          </WorkDetails>
        ) : undefined
      }
    />
  );
  if (prompt.kind !== PromptKind.QUESTION) return line;
  return (
    <div>
      {line}
      <dl className="flex flex-col gap-1 pb-1 text-xs">
        {prompt.questions.map((q) => (
          <div key={q.question}>
            <dt className="text-muted-foreground">{q.question}</dt>
            <dd className="whitespace-pre-wrap text-foreground">{answerText(q, q.answer) || "—"}</dd>
          </div>
        ))}
        {prompt.questions.length === 0 && (
          <div>
            <dt className="text-muted-foreground">{prompt.body || prompt.title}</dt>
            <dd className="whitespace-pre-wrap text-foreground">{prompt.answerText || "—"}</dd>
          </div>
        )}
      </dl>
    </div>
  );
}
