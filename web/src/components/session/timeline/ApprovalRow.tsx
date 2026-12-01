import { ShieldQuestionIcon } from "lucide-react";

import type { Item, Prompt } from "@molchuan/proto/node/v1/item";

import { showPendingPrompt } from "~/components/session/composer/PendingPromptPanel";

import { WorkLine } from "./WorkLog";

/**
 * A tool approval the agent waits on. It is answered in one place only, the
 * card over the composer; here it marks where it came up, and leads there.
 */
export function ApprovalRow({ item, prompt }: { item: Item; prompt: Prompt }) {
  return (
    <button
      type="button"
      onClick={() => showPendingPrompt(item.id)}
      className="w-full cursor-pointer rounded-md px-0.5 py-0.5 text-left outline-none transition-colors hover:bg-foreground/[0.03] focus-visible:ring-2 focus-visible:ring-ring/70 focus-visible:ring-inset"
    >
      <WorkLine
        icon={<ShieldQuestionIcon />}
        wrap
        label={<span className="text-foreground">需要批准：{prompt.title}</span>}
        trailing={<span className="shrink-0 text-warning-foreground text-xs">等待批准 · 前往下方确认</span>}
      />
    </button>
  );
}
