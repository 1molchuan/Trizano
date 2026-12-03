// Bottom shimmering status line of a running turn: thinking, planning next moves, or waiting for subagents.

import type { WorkingPhase } from "~/lib/workLog";

const LABELS: Record<WorkingPhase, string> = {
  thinking: "正在思考",
  planning: "正在规划下一步",
  "waiting-subagent": "等待子代理",
};

export function WorkingRow({ phase }: { phase: WorkingPhase }) {
  return (
    <div role="status" className="py-0.5 text-sm leading-6">
      <span className="shimmer-text">{LABELS[phase]}</span>
    </div>
  );
}
