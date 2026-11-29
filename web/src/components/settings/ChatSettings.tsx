import { isMac } from "~/lib/platform";

import { SettingSelect, SettingSwitch } from "./controls";
import { SettingsRow, SettingsSection } from "./SettingsSection";

export function ChatSettings() {
  return (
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
  );
}
