import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import { RotateCcwIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { Button } from "~/components/ui/button";
import { Segmented, SegmentedItem } from "~/components/ui/segmented";
import { useTheme, type Theme, type ThemeVariant } from "~/hooks/useTheme";
import { committedHex, isDarkColor } from "~/lib/colorTheme";
import { cn, isComposing } from "~/lib/utils";

import { SettingInput, SettingNumber, SettingSelect, SettingSwitch } from "./controls";
import { SettingsRow, SettingsSection } from "./SettingsSection";

interface Palette {
  background: string;
  sidebar: string;
  bubble: string;
  accent: string;
}

/** Curated theme presets spanning Codex, Pure OLED Black, Claude, Neutral, and T3code families. */
const VARIANTS: { id: ThemeVariant; title: string; light: Palette; dark: Palette }[] = [
  {
    id: "codex",
    title: "星曜（Codex）",
    light: { background: "#ffffff", sidebar: "#f6f7f9", bubble: "#e9f1ff", accent: "#2563eb" },
    dark: { background: "#141518", sidebar: "#0e0f12", bubble: "#22304a", accent: "#5b8ef4" },
  },
  {
    id: "oled",
    title: "极夜（纯黑）",
    light: { background: "#ffffff", sidebar: "#f5f5f7", bubble: "#eceef3", accent: "#1d4ed8" },
    dark: { background: "#000000", sidebar: "#070709", bubble: "#182338", accent: "#60a5fa" },
  },
  {
    id: "claude",
    title: "暖纸（Claude）",
    light: { background: "#faf9f5", sidebar: "#f0eee6", bubble: "#e8e6dc", accent: "#d97757" },
    dark: { background: "#262624", sidebar: "#1f1e1d", bubble: "#141413", accent: "#d97757" },
  },
  {
    id: "claude-code",
    title: "清灰（Code）",
    light: { background: "#ffffff", sidebar: "#f5f5f5", bubble: "#ececec", accent: "#191919" },
    dark: { background: "#191919", sidebar: "#1f1f1f", bubble: "#2b2b2b", accent: "#efefef" },
  },
  {
    id: "ocean",
    title: "深海（Ocean）",
    light: { background: "#f5f9ff", sidebar: "#eaf2fd", bubble: "#dcebff", accent: "#0284c7" },
    dark: { background: "#0b1220", sidebar: "#070d18", bubble: "#143252", accent: "#38bdf8" },
  },
  {
    id: "grove",
    title: "森影（Grove）",
    light: { background: "#f4f9f6", sidebar: "#e9f3ed", bubble: "#d9f2e4", accent: "#059669" },
    dark: { background: "#0d1612", sidebar: "#08100d", bubble: "#143628", accent: "#34d399" },
  },
  {
    id: "iris",
    title: "鸢尾（Iris）",
    light: { background: "#f7f5fc", sidebar: "#efeaf9", bubble: "#e8dfff", accent: "#7c3aed" },
    dark: { background: "#13101d", sidebar: "#0d0a15", bubble: "#2d214f", accent: "#a78bfa" },
  },
  {
    id: "ember",
    title: "余烬（Ember）",
    light: { background: "#fdf7f3", sidebar: "#f6ebe3", bubble: "#fde4d4", accent: "#ea580c" },
    dark: { background: "#18110e", sidebar: "#110c09", bubble: "#3f2214", accent: "#fb923c" },
  },
];

const ACCENT_SWATCHES = [
  { label: "钴蓝", hex: "#2563eb" },
  { label: "陶土", hex: "#d97757" },
  { label: "翠绿", hex: "#10b981" },
  { label: "紫罗兰", hex: "#8b5cf6" },
  { label: "天青", hex: "#0ea5e9" },
  { label: "玫瑰", hex: "#e11d48" },
  { label: "琥珀", hex: "#d97706" },
  { label: "纯黑", hex: "#18181b" },
];

const BACKGROUND_SWATCHES = [
  { label: "纯黑 OLED", hex: "#000000" },
  { label: "星曜黑", hex: "#141518" },
  { label: "深海蓝", hex: "#0b1220" },
  { label: "暗森林", hex: "#0d1612" },
  { label: "暗陶炭", hex: "#1f1e1d" },
  { label: "纯白", hex: "#ffffff" },
  { label: "暖纸白", hex: "#faf9f5" },
  { label: "冰蓝白", hex: "#f4f8ff" },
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

function ColorControl({
  label,
  value,
  fallback,
  swatches,
  onChange,
  onClear,
}: {
  label: string;
  value: string | undefined;
  fallback: string;
  swatches: { label: string; hex: string }[];
  onChange: (hex: string) => void;
  onClear: () => void;
}) {
  const activeHex = value ?? fallback;
  const [draft, setDraft] = useState(value ?? "");

  useEffect(() => {
    setDraft(value ?? "");
  }, [value]);

  const commit = (text: string, done: boolean) => {
    const hex = committedHex(text, done);
    if (hex && hex !== value) onChange(hex);
    else if (done) setDraft(value ?? "");
  };

  return (
    <div className="mt-2.5 flex flex-col gap-2.5">
      <div className="flex flex-wrap items-center gap-2">
        {swatches.map((s) => {
          const picked = value?.toLowerCase() === s.hex.toLowerCase();
          return (
            <button
              key={s.hex}
              type="button"
              title={`${s.label} (${s.hex})`}
              aria-label={`${label}：${s.label}`}
              aria-pressed={picked}
              onClick={() => onChange(s.hex)}
              className={cn(
                "relative flex size-7 cursor-pointer items-center justify-center rounded-full border border-border/80 transition-transform hover:scale-110",
                picked && "ring-2 ring-ring ring-offset-2 ring-offset-background",
              )}
              style={{ background: s.hex }}
            />
          );
        })}

        <label
          className="inline-flex h-8 cursor-pointer items-center gap-2 rounded-lg border border-border bg-card px-2.5 text-xs text-foreground hover:bg-accent/50"
          title={`自由拾取${label}`}
        >
          <input
            type="color"
            aria-label={`自由拾取${label}`}
            value={activeHex}
            onChange={(e) => onChange(e.currentTarget.value)}
            className="size-4 cursor-pointer border-0 bg-transparent p-0"
          />
          <span>自由拾色</span>
        </label>

        <input
          type="text"
          aria-label={`${label}十六进制色值`}
          value={draft}
          placeholder={fallback}
          onChange={(e) => {
            setDraft(e.currentTarget.value);
            commit(e.currentTarget.value, false);
          }}
          onBlur={() => commit(draft, true)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !isComposing(e.nativeEvent)) commit(draft, true);
          }}
          className="h-8 w-24 rounded-lg border border-input bg-card px-2 font-mono text-xs text-foreground outline-none focus:border-ring"
        />

        {value ? (
          <Button type="button" variant="ghost" size="xs" onClick={onClear} className="gap-1 text-muted-foreground">
            <RotateCcwIcon className="size-3" />
            恢复默认
          </Button>
        ) : null}
      </div>
    </div>
  );
}

export function AppearanceSettings() {
  const { theme, setTheme, resolvedTheme, variant, setVariant, custom, setCustomColors } = useTheme();
  const activePreset = VARIANTS.find((v) => v.id === variant) ?? VARIANTS[0]!;
  const fallbackBg = resolvedTheme === "dark" ? activePreset.dark.background : activePreset.light.background;
  const fallbackAccent = resolvedTheme === "dark" ? activePreset.dark.accent : activePreset.light.accent;
  const effectiveDark = custom.background ? isDarkColor(custom.background) : resolvedTheme === "dark";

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

      <SettingsRow
        id="theme"
        title="主题预设"
        description="内置星曜、纯黑极夜、Claude 暖纸、深海、森影、鸢尾等主题，切换后自动适配明暗高对比文字。"
      >
        <RadioGroup
          value={variant}
          onValueChange={(v) => {
            setVariant(v as ThemeVariant);
            if (custom.background || custom.accent) {
              setCustomColors({ background: null, accent: null });
            }
          }}
          aria-label="主题预设"
          className="mt-3 grid grid-cols-2 gap-2.5 sm:grid-cols-4"
        >
          {VARIANTS.map((v) => (
            <Radio.Root
              key={v.id}
              value={v.id}
              className="flex min-w-0 cursor-pointer flex-col gap-2 rounded-xl border border-border p-1.5 pb-2 text-left outline-none hover:bg-accent/50 focus-visible:ring-2 focus-visible:ring-ring data-[checked]:border-ring data-[checked]:ring-1 data-[checked]:ring-ring"
            >
              <span className="flex h-12 overflow-hidden rounded-lg border border-border/60">
                <Swatch palette={v.light} />
                <Swatch palette={v.dark} />
              </span>
              <span className={cn("truncate px-1 text-xs", variant === v.id && "font-medium")}>{v.title}</span>
            </Radio.Root>
          ))}
        </RadioGroup>
      </SettingsRow>

      <SettingsRow
        id="system-accent-color"
        title="系统强调色"
        description="像 T3code 一样自由指定按钮、焦点环与消息气泡主题色，按钮文字自动保持高对比度。"
      >
        <ColorControl
          label="系统强调色"
          value={custom.accent}
          fallback={fallbackAccent}
          swatches={ACCENT_SWATCHES}
          onChange={(hex) => setCustomColors({ accent: hex })}
          onClear={() => setCustomColors({ accent: null })}
        />
      </SettingsRow>

      <SettingsRow
        id="system-background-color"
        title="背景底色"
        description={
          effectiveDark
            ? "当前为深色底色：所有正文、卡片与侧栏文字自动切换为纯白高对比显示。"
            : "当前为浅色底色：所有正文与卡片文字自动切换为深墨色显示；选纯黑或深色将自动翻白。"
        }
      >
        <ColorControl
          label="背景底色"
          value={custom.background}
          fallback={fallbackBg}
          swatches={BACKGROUND_SWATCHES}
          onChange={(hex) => setCustomColors({ background: hex })}
          onClear={() => setCustomColors({ background: null })}
        />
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
        control={<SettingInput setting="codeFontFamily" placeholder="默认（Maple Mono）" />}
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
