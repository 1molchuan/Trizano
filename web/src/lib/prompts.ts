import type { Prompt, PromptChoice, PromptQuestion } from "@trizano/proto/node/v1/item";

const RECOMMENDED = /\s*[（(](?:recommended|推荐)[)）]\s*$/i;

/** A choice's label without the mark that recommends it, which shows as a badge. The answer sent stays the full label. */
export function choiceText(choice: PromptChoice): string {
  return choice.recommended ? choice.label.replace(RECOMMENDED, "") : choice.label;
}

/** The answers of a question as they are shown. */
export function answerText(question: PromptQuestion, answer: readonly string[]): string {
  return answer
    .map((label) => {
      const choice = question.choices.find((c) => c.label === label);
      return choice ? choiceText(choice) : label;
    })
    .join("、");
}

/** What a question prompt asks, in one line. */
export const promptSummary = (prompt: Prompt): string => prompt.questions[0]?.question || prompt.title;
