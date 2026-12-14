import { RefreshCwIcon } from "lucide-react";

import { Button } from "~/components/ui/button";
import { agentsRefreshing, useAppStore } from "~/state/store";
import { refreshAgents } from "~/state/sync";

export function RefreshModels({ nodeId }: { nodeId: string }) {
  const busy = useAppStore((s) => {
    const node = s.nodes[nodeId];
    return node && agentsRefreshing(node);
  });
  return (
    <Button
      variant="ghost"
      size="xs"
      title="重新探测这台机器上的智能体和模型"
      disabled={busy}
      aria-busy={busy}
      onClick={() => void refreshAgents(nodeId)}
    >
      <RefreshCwIcon className={busy ? "animate-spin" : undefined} />
      {busy ? "刷新中…" : "刷新模型"}
    </Button>
  );
}
