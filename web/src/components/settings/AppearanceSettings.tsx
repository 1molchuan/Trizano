import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";

import { Segmented, SegmentedItem } from "~/components/ui/segmented";
import { useTheme, type Theme, type ThemeVariant } from "~/hooks/useTheme";
import { cn } from "~/lib/utils";

import { SettingInput, SettingNumber, SettingSelect, SettingSwitch } from "./controls";
import { SettingsRow, SettingsSection } from "./SettingsSection";

interface Palette {
  background: string;
  sidebar: string;
  bubble: string;
  accent: string;
}

/** Each palette as a little window, light then dark: sidebar, page, a message bubble and the send button. */
const VARIANTS: { id: ThemeVariant; title: string; light: Palette; dark: Palette }[] = [
  {
    id: "codex",
    title: "星曜（Codex）",
    light: { background: "#ffffff", sidebar: "#f6f7f9", bubble: "#e9f1ff", accent: "#2563eb" },
    dark: { background: "#141518", sidebar: "#0e0f12", bubble: "#22304a", accent: "#5b8ef4" },
  },
  {
    id: "claude",
    title: "暖色（Claude）",
    light: { background: "#faf9f5", sidebar: "#f0eee6", bubble: "#e8e6dc", accent: "#d97757" },
    dark: { background: "#262624", sidebar: "#1f1e1d", bubble: "#141413", accent: "#d97757" },
  },
  {
    id: "claude-code",
    title: "中性（Code）",
    light: { background: "#ffffff", sidebar: "#f5f5f5", bubble: "#ececec", accent: "#191919" },
    dark: { background: "#191919", sidebar: "#1f1f1f", bubble: "#2b2b2b", accent: "#efefef" },
  },
];

function Swatch({ palette }: { palette: Palette }) {
  return (
    <span className="flex flex-1" style={{ background: palette.background }}>
      <span className="w-1/3" style={{ background: palette.sidebar }} />
      <span className="flex flex-1 flex-col items-end justify-between p-1.5">
        <span className="h-2 w-3/5 rounded-full" style={{ background: palette.bubble }} />
        <span className="size-2.5 rounded-full" style={{ background: palette.accent }} />
      </span>
    </span>
  );
}

export function AppearanceSettings() {
  const { theme, setTheme, variant, setVariant } = useTheme();
  return (
    <SettingsSection title="外观">
      <SettingsRow
        id="color-scheme"
        title="配色方案"
        description="浅色、深色，或跟随系统。"
        control={
          <Segmented<Theme> value={theme} onValueChange={setTheme} aria-label="配色方案">
            <SegmentedItem value="light">浅色</SegmentedItem>
            <SegmentedItem value="dark">深色</SegmentedItem>
            <SegmentedItem value="system">跟随系统</SegmentedItem>
          </Segmented>
        }
      />
      <SettingsRow id="theme" title="主题" description="星曜对标 Codex Desktop / CodexHost，另有 Claude 暖色与中性主题。">
        <RadioGroup
          value={variant}
          onValueChange={(v) => setVariant(v as ThemeVariant)}
          aria-label="主题"
          className="mt-3 flex flex-wrap gap-3"
        >
          {VARIANTS.map((v) => (
            <Radio.Root
              key={v.id}
              value={v.id}
              className="flex w-44 min-w-0 cursor-pointer flex-col gap-2.5 rounded-xl border border-border p-2 pb-2.5 text-left outline-none hover:bg-accent/50 focus-visible:ring-2 focus-visible:ring-ring data-[checked]:border-ring data-[checked]:ring-1 data-[checked]:ring-ring max-sm:flex-1"
            >
              <span className="flex h-16 overflow-hidden rounded-lg border border-border/60">
                <Swatch palette={v.light} />
                <Swatch palette={v.dark} />
              </span>
              <span className={cn("truncate px-1 text-sm", variant === v.id && "font-medium")}>{v.title}</span>
            </Radio.Root>
          ))}
        </RadioGroup>
      </SettingsRow>
      <SettingsRow
        id="chat-width"
        title="对话宽度"
        description="时间线和输入框的最大宽度。"
        setting="chatWidth"
        control={
          <SettingSelect
            setting="chatWidth"
            options={[
              { value: "comfortable", label: "舒适" },
              { value: "wide", label: "宽" },
              { value: "full", label: "全宽" },
            ]}
          />
        }
      />
      <SettingsRow
        id="ui-font-size"
        title="界面字号"
        description="整个界面等比缩放。"
        setting="uiFontSize"
        control={<SettingNumber setting="uiFontSize" min={12} max={18} />}
      />
      <SettingsRow
        id="code-font-size"
        title="代码字号"
        description="代码块、文件预览和差异。"
        setting="codeFontSize"
        control={<SettingNumber setting="codeFontSize" min={11} max={16} />}
      />
      <SettingsRow
        id="code-font-family"
        title="代码字体"
        description="这台设备上装了的等宽字体名，留空用默认。"
        setting="codeFontFamily"
        control={<SettingInput setting="codeFontFamily" placeholder="默认（SF Mono、Menlo 等）" />}
      />
      <SettingsRow
        id="code-wrap"
        title="代码自动换行"
        description="代码块、文件预览和差异里的长行折到下一行，而不是横向滚动。"
        setting="codeWrap"
        control={<SettingSwitch setting="codeWrap" aria-label="代码自动换行" />}
      />
    </SettingsSection>
  );
}
