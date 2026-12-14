import { ModelPicker } from "~/components/session/composer/ModelPicker";
import { ModeMenu } from "~/components/session/composer/ModeMenu";
import { PlanToggle } from "~/components/session/composer/PlanToggle";
import { RefreshModels } from "~/components/session/composer/RefreshModels";
import { resolvePrefs, usePrefs, writePrefs, type NewSessionPrefs } from "~/lib/prefs";
import { useAppStore } from "~/state/store";

import { useOnlineNodes } from "./nodes";
import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

/** Whom a new session on each machine starts with; the new-session page keeps it too. */
export function NewSessionSettings() {
  const online = useOnlineNodes();
  return (
    <SettingsSection id="new-session" title="默认智能体与模型">
      {online.length === 0 ? <SettingsEmpty>没有在线的机器</SettingsEmpty> : online.map((id) => <NodeDefaults key={id} nodeId={id} />)}
    </SettingsSection>
  );
}

function NodeDefaults({ nodeId }: { nodeId: string }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const choice = resolvePrefs(usePrefs(nodeId), data.agents);
  const agent = data.agents.find((a) => a.id === choice?.agent);
  const choose = (next: Partial<NewSessionPrefs>) => writePrefs(nodeId, { ...choice!, ...next });
  return (
    <SettingsRow
      id={`new-session-${nodeId}`}
      title={data.node.title}
      description={agent ? "在这台机器上新建会话时预选这些。新建页上换了选择，这里也跟着变。" : "这台机器上没有可用的智能体。"}
      control={
        choice && agent ? (
          <div className="flex flex-wrap items-center gap-1">
            <ModelPicker
              nodeId={nodeId}
              agents={data.agents}
              value={choice}
              onChange={(next) => {
                const switched = data.agents.find((a) => a.id === next.agent)!;
                choose(next.agent === choice.agent ? next : { ...next, mode: switched.defaultMode, plan: false });
              }}
            />
            <ModeMenu agent={agent} value={choice.mode} onChange={(mode) => choose({ mode })} />
            <PlanToggle agent={agent} value={choice.plan} onChange={(plan) => choose({ plan })} />
          </div>
        ) : <RefreshModels nodeId={nodeId} />
      }
    />
  );
}
