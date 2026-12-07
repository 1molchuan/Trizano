import { useEffect, useState } from "react";

import type { NodeSettings } from "@trizano/proto/node/v1/system";

import { Button } from "~/components/ui/button";
import { Switch } from "~/components/ui/switch";
import { Textarea } from "~/components/ui/textarea";
import { isMac } from "~/lib/platform";
import { nodeApi } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";

import { SettingSelect, SettingSwitch } from "./controls";
import { patchNodeSettings, useOnlineNodes } from "./nodes";
import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

export function ChatSettings() {
  const online = useOnlineNodes();
  return (
    <>
      <SettingsSection title="聊天">
        <SettingsRow
          id="send-shortcut"
          title="发送方式"
          description="所有输入框都照它。习惯用 Enter 换行（手机、中文输入法）时选后一种。"
          setting="sendShortcut"
          control={
            <SettingSelect
              setting="sendShortcut"
              options={[
                { value: "enter", label: "Enter 发送（Shift+Enter 换行）" },
                { value: "mod-enter", label: `${isMac ? "⌘Enter" : "Ctrl+Enter"} 发送（Enter 换行）` },
              ]}
            />
          }
        />
        <SettingsRow
          id="show-reasoning"
          title="显示思考过程"
          description="关掉后时间线里不显示智能体的思考条目。"
          setting="showReasoning"
          control={<SettingSwitch setting="showReasoning" aria-label="显示思考过程" />}
        />
        <SettingsRow
          id="expand-work-groups"
          title="工作过程默认展开"
          description="时间线里已结束的工作过程（工具调用、思考）一开始就展开。"
          setting="expandWorkGroups"
          control={<SettingSwitch setting="expandWorkGroups" aria-label="工作过程默认展开" />}
        />
      </SettingsSection>

      {/* Auto-title naming & custom instructions modeled on t3code ThreadTitleInstructionsSettings */}
      <SettingsSection id="auto-title" title="会话自动命名">
        {online.length === 0 ? (
          <SettingsEmpty>没有在线的机器</SettingsEmpty>
        ) : (
          online.map((nodeId, idx) => <NodeAutoTitleSettings key={nodeId} nodeId={nodeId} primary={idx === 0} />)
        )}
      </SettingsSection>
    </>
  );
}

/** Builds the replacement NodeSettings with auto-title fields updated. */
export function buildTitleSettings(
  settings: NodeSettings,
  patch: Partial<Pick<NodeSettings, "disableAutoTitle" | "titleInstructions">>,
): NodeSettings {
  return patchNodeSettings(settings, {
    disableAutoTitle: patch.disableAutoTitle ?? settings.disableAutoTitle,
    titleInstructions: patch.titleInstructions ?? settings.titleInstructions,
  });
}

function saveTitleSettings(nodeId: string, settings: NodeSettings, patch: Partial<Pick<NodeSettings, "disableAutoTitle" | "titleInstructions">>) {
  return attempt("无法保存标题设置", () =>
    nodeApi(nodeId).system.updateSettings({ settings: buildTitleSettings(settings, patch) }),
  );
}

function NodeAutoTitleSettings({ nodeId, primary }: { nodeId: string; primary: boolean }) {
  const data = useAppStore((s) => s.nodes[nodeId]!);
  const settings = data.settings;
  const [draft, setDraft] = useState(settings?.titleInstructions ?? "");
  const [saving, setSaving] = useState(false);

  useEffect(() => {
    setDraft(settings?.titleInstructions ?? "");
  }, [settings?.titleInstructions]);

  if (!settings) return null;
  const dirty = draft.trim() !== (settings.titleInstructions ?? "").trim();

  const saveInstructions = async (next: string) => {
    setSaving(true);
    const res = await saveTitleSettings(nodeId, settings, { titleInstructions: next.trim() });
    setSaving(false);
    if (res) {
      toast("自动命名指令已保存", data.node.title, { tone: "success", duration: 2000 });
    }
  };

  return (
    <SettingsRow
      id={primary ? "auto-title-instructions" : `auto-title-${nodeId}`}
      title={`${data.node.title} · 新会话自动重命名`}
      description="仿照 T3code：新建会话发首条消息后在后台自动提炼简洁标题；若首句较模糊，首轮完成后还会自动二次精炼，且绝不覆盖手动重命名。"
      control={
        <Switch
          checked={!settings.disableAutoTitle}
          onCheckedChange={(enabled) => void saveTitleSettings(nodeId, settings, { disableAutoTitle: !enabled })}
          aria-label={`启用 ${data.node.title} 新会话自动命名`}
        />
      }
    >
      <div className="mt-2.5 flex flex-col gap-2">
        <label className="flex flex-col gap-1.5">
          <span className="text-muted-foreground text-xs">标题生成补充指令（可选）</span>
          <Textarea
            rows={2}
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder="例如：优先用简洁中文（8-14字），以动词开头，例如「修复登录态过期」"
            className="min-h-16 text-xs"
          />
        </label>
        <div className="flex items-center justify-end gap-2">
          {settings.titleInstructions !== "" && (
            <Button
              size="xs"
              variant="ghost"
              disabled={saving}
              onClick={() => {
                setDraft("");
                void saveInstructions("");
              }}
            >
              清空
            </Button>
          )}
          <Button size="xs" variant="outline" disabled={!dirty || saving} onClick={() => void saveInstructions(draft)}>
            {saving ? "保存中…" : "保存指令"}
          </Button>
        </div>
      </div>
    </SettingsRow>
  );
}
