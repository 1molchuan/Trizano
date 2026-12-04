import { SettingSegmented, SettingSwitch } from "./controls";
import { SettingsRow, SettingsSection } from "./SettingsSection";

export function DiffSettings() {
  return (
    <SettingsSection title="差异">
      <SettingsRow
        id="diff-layout"
        title="布局"
        description="Git 窗格的显示方式；窗格窄于 768px 时总是统一。"
        setting="diffLayout"
        control={
          <SettingSegmented
            setting="diffLayout"
            options={[
              { value: "unified", label: "统一" },
              { value: "split", label: "并排" },
            ]}
          />
        }
      />
      <SettingsRow
        id="diff-word-diff"
        title="词级差异"
        description="在改动行内高亮具体增删的词元。"
        setting="diffWordDiff"
        control={<SettingSwitch setting="diffWordDiff" aria-label="词级差异" />}
      />
      <SettingsRow
        id="diff-ignore-whitespace"
        title="忽略空白改动"
        description="只改了空格、缩进或换行的行不算改动。"
        setting="diffIgnoreWhitespace"
        control={<SettingSwitch setting="diffIgnoreWhitespace" aria-label="忽略空白改动" />}
      />
      <SettingsRow
        id="diff-collapsed"
        title="文件默认折叠"
        description="Git 窗格里每个文件一开始折叠，只显示文件名和增删行数。"
        setting="diffCollapsed"
        control={<SettingSwitch setting="diffCollapsed" aria-label="文件默认折叠" />}
      />
    </SettingsSection>
  );
}
