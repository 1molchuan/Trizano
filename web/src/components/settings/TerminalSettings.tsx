import { SettingInput, SettingNumber, SettingSegmented, SettingSelect, SettingSwitch } from "./controls";
import { SettingsRow, SettingsSection } from "./SettingsSection";

export function TerminalSettings() {
  return (
    <SettingsSection title="终端">
      <SettingsRow
        id="terminal-font-size"
        title="字号"
        description="改动立即作用到所有打开的终端。"
        setting="terminalFontSize"
        control={<SettingNumber setting="terminalFontSize" min={10} max={20} />}
      />
      <SettingsRow
        id="terminal-font-family"
        title="字体"
        description="这台设备上装了的等宽字体名，留空同代码字体。"
        setting="terminalFontFamily"
        control={<SettingInput setting="terminalFontFamily" placeholder="默认（同代码字体）" />}
      />
      <SettingsRow
        id="terminal-cursor-style"
        title="光标样式"
        setting="terminalCursorStyle"
        control={
          <SettingSegmented
            setting="terminalCursorStyle"
            options={[
              { value: "block", label: "块" },
              { value: "bar", label: "竖线" },
              { value: "underline", label: "下划线" },
            ]}
          />
        }
      />
      <SettingsRow
        id="terminal-cursor-blink"
        title="光标闪烁"
        setting="terminalCursorBlink"
        control={<SettingSwitch setting="terminalCursorBlink" aria-label="光标闪烁" />}
      />
      <SettingsRow
        id="terminal-scrollback"
        title="回滚行数"
        description="每个终端保留的历史行数。"
        setting="terminalScrollback"
        control={
          <SettingSelect
            setting="terminalScrollback"
            options={([1000, 5000, 10000, 50000] as const).map((n) => ({ value: n, label: n.toLocaleString("en-US") }))}
          />
        }
      />
    </SettingsSection>
  );
}
