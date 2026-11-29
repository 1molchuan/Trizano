import { NodeState } from "@molchuan/proto/hub/v1/node";

import { Badge } from "~/components/ui/badge";
import { useAppStore } from "~/state/store";

import { SettingsRow, SettingsSection } from "./SettingsSection";

/** Which node program each machine runs; the hub's own machine runs the hub's build. */
export function AboutSettings() {
  const nodes = useAppStore((s) => s.nodes);
  const order = useAppStore((s) => s.nodeOrder);
  const hubBuild = nodes.local?.node.info?.build;
  return (
    <>
      <SettingsSection id="about" title="版本">
        {order.map((id) => {
          const { node } = nodes[id]!;
          const info = node.state === NodeState.ONLINE ? node.info! : undefined;
          return (
            <SettingsRow
              key={id}
              id={`about-${id}`}
              title={
                <>
                  {node.title}
                  {info && hubBuild && info.build !== hubBuild && <Badge variant="warning">与 hub 不同，重连时会自动升级</Badge>}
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
