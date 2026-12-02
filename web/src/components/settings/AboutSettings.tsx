import { NodeState } from "@molchuan/proto/hub/v1/node";

import { pendingUpdate } from "~/components/NodeUpdate";
import { Badge } from "~/components/ui/badge";
import { useAppStore } from "~/state/store";

import { SettingsRow, SettingsSection } from "./SettingsSection";

/** Which node program each machine runs, and the update the hub still owes it. */
export function AboutSettings() {
  const nodes = useAppStore((s) => s.nodes);
  const order = useAppStore((s) => s.nodeOrder);
  return (
    <>
      <SettingsSection id="about" title="版本">
        {order.map((id) => {
          const { node } = nodes[id]!;
          const info = node.state === NodeState.ONLINE ? node.info! : undefined;
          const update = pendingUpdate(node);
          return (
            <SettingsRow
              key={id}
              id={`about-${id}`}
              title={
                <>
                  {node.title}
                  {update && <Badge variant="warning">{update}</Badge>}
                </>
              }
              description={info ? `节点 ${info.version} · 构建 ${info.build}` : "离线"}
            />
          );
        })}
      </SettingsSection>
      <p className="px-3 text-muted-foreground text-xs sm:px-4">Web 界面的部分代码来自 t3code（MIT 许可）。</p>
    </>
  );
}
