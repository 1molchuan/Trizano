// Bidirectional mapping between DeviceSettings and VS Code-style settings.json,
// plus the JSON Schema used by Monaco's lazy JSON validator.

import { isRecord, readJSON, removeItem, writeJSON } from "./safeStorage";
import { DEFAULT_SETTINGS, getSettings, updateSettings, type DeviceSettings } from "./settings";

export const IDE_SETTINGS_URI = "molchuan-settings://settings.json";
const EXTRA_STORAGE_KEY = "molchuan:ide-settings-extra:v1";

export function isIdeSettingsPath(path: string): boolean {
  return path === IDE_SETTINGS_URI;
}

type IdeSettingKey =
  | "ideActivityBarLocation"
  | "ideSideBarLocation"
  | "ideStatusBarVisible"
  | "ideMenuBarVisibility"
  | "ideAuxDefaultVisible"
  | "idePanelDefaultVisible"
  | "editorTabSize"
  | "editorInsertSpaces"
  | "editorMinimap"
  | "editorStickyScroll"
  | "codeFontSize"
  | "codeFontFamily"
  | "codeWrap";

export type IdeSettingsPatch = Pick<DeviceSettings, IdeSettingKey>;

interface EntrySpec {
  jsonKey: string;
  settingKey: IdeSettingKey;
  schema: Record<string, unknown>;
  toJson: (s: DeviceSettings) => unknown;
  fromJson: (raw: unknown) => { ok: true; value: DeviceSettings[IdeSettingKey] } | { ok: false; error: string };
}

function enumEntry<K extends IdeSettingKey>(
  jsonKey: string,
  settingKey: K,
  values: readonly DeviceSettings[K][],
  description: string,
): EntrySpec {
  return {
    jsonKey,
    settingKey,
    schema: { enum: [...values], default: DEFAULT_SETTINGS[settingKey], description },
    toJson: (s) => s[settingKey],
    fromJson: (raw) =>
      values.includes(raw as DeviceSettings[K])
        ? { ok: true, value: raw as DeviceSettings[K] }
        : { ok: false, error: `${jsonKey} 必须为 ${values.map((v) => JSON.stringify(v)).join(" / ")}` },
  };
}

function boolEntry<K extends IdeSettingKey>(jsonKey: string, settingKey: K, description: string): EntrySpec {
  return {
    jsonKey,
    settingKey,
    schema: { type: "boolean", default: DEFAULT_SETTINGS[settingKey], description },
    toJson: (s) => s[settingKey],
    fromJson: (raw) => (typeof raw === "boolean" ? { ok: true, value: raw } : { ok: false, error: `${jsonKey} 必须为布尔值` }),
  };
}

const ENTRIES: readonly EntrySpec[] = [
  enumEntry("workbench.activityBar.location", "ideActivityBarLocation", ["top", "default", "hidden"], "活动栏位置：顶部横排（top）、左侧竖栏（default）或隐藏（hidden）。"),
  enumEntry("workbench.sideBar.location", "ideSideBarLocation", ["left", "right"], "主侧栏位置：左侧（left）或右侧（right）。"),
  boolEntry("workbench.statusBar.visible", "ideStatusBarVisible", "是否显示窗口底部的状态栏。"),
  enumEntry("window.menuBarVisibility", "ideMenuBarVisibility", ["classic", "compact", "hidden"], "菜单栏显示方式：常规（classic）、紧凑（compact）或隐藏（hidden）。"),
  boolEntry("ide.auxDefaultVisible", "ideAuxDefaultVisible", "打开 IDE 窗口时是否默认显示智能体对话栏。"),
  boolEntry("ide.panelDefaultVisible", "idePanelDefaultVisible", "打开 IDE 窗口时是否默认显示底部终端面板。"),
  enumEntry("editor.tabSize", "editorTabSize", [2, 4, 8], "每个制表位对应的空格数（2、4 或 8）。"),
  boolEntry("editor.insertSpaces", "editorInsertSpaces", "按 Tab 键时是否插入空格。"),
  boolEntry("editor.minimap.enabled", "editorMinimap", "是否显示编辑器右侧小地图。"),
  boolEntry("editor.stickyScroll.enabled", "editorStickyScroll", "滚动时是否在顶部固定当前作用域标题。"),
  {
    jsonKey: "editor.fontSize",
    settingKey: "codeFontSize",
    schema: { type: "integer", minimum: 11, maximum: 16, default: DEFAULT_SETTINGS.codeFontSize, description: "编辑器代码字号（11–16）。" },
    toJson: (s) => s.codeFontSize,
    fromJson: (raw) =>
      typeof raw === "number" && Number.isInteger(raw) && raw >= 11 && raw <= 16
        ? { ok: true, value: raw }
        : { ok: false, error: "editor.fontSize 必须为 11 到 16 之间的整数" },
  },
  {
    jsonKey: "editor.fontFamily",
    settingKey: "codeFontFamily",
    schema: { type: "string", default: DEFAULT_SETTINGS.codeFontFamily, description: "编辑器等宽字体族，留空使用默认字体。" },
    toJson: (s) => s.codeFontFamily,
    fromJson: (raw) => (typeof raw === "string" ? { ok: true, value: raw } : { ok: false, error: "editor.fontFamily 必须为字符串" }),
  },
  {
    jsonKey: "editor.wordWrap",
    settingKey: "codeWrap",
    schema: { enum: ["off", "on"], default: DEFAULT_SETTINGS.codeWrap ? "on" : "off", description: "编辑器长行自动换行：关闭（off）或开启（on）。" },
    toJson: (s) => (s.codeWrap ? "on" : "off"),
    fromJson: (raw) =>
      raw === "on" || raw === "off" ? { ok: true, value: raw === "on" } : { ok: false, error: 'editor.wordWrap 必须为 "off" / "on"' },
  },
];

const ENTRY_BY_JSON_KEY = new Map<string, EntrySpec>(ENTRIES.map((e) => [e.jsonKey, e]));

/** JSON Schema for Monaco's lazy JSON validator on molchuan-settings://settings.json. */
export function ideSettingsSchema(): Record<string, unknown> {
  return {
    type: "object",
    additionalProperties: true,
    properties: Object.fromEntries(ENTRIES.map((e) => [e.jsonKey, e.schema])),
  };
}

export function readExtraIdeSettings(): Record<string, unknown> {
  return readJSON(EXTRA_STORAGE_KEY, (raw) => (isRecord(raw) ? raw : undefined)) ?? {};
}

export function writeExtraIdeSettings(extra: Record<string, unknown>) {
  if (Object.keys(extra).length === 0) removeItem(EXTRA_STORAGE_KEY);
  else writeJSON(EXTRA_STORAGE_KEY, extra);
}

export function clearExtraIdeSettings() {
  removeItem(EXTRA_STORAGE_KEY);
}

/** Converts DeviceSettings and preserved unknown keys into a settings.json object. */
export function toIdeSettingsObject(
  settings: DeviceSettings = getSettings(),
  extra: Record<string, unknown> = readExtraIdeSettings(),
): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  for (const e of ENTRIES) {
    out[e.jsonKey] = e.toJson(settings);
  }
  for (const [k, v] of Object.entries(extra)) {
    if (!ENTRY_BY_JSON_KEY.has(k)) out[k] = v;
  }
  return out;
}

export function serializeIdeSettings(
  settings: DeviceSettings = getSettings(),
  extra: Record<string, unknown> = readExtraIdeSettings(),
): string {
  return `${JSON.stringify(toIdeSettingsObject(settings, extra), null, 2)}\n`;
}

export type ParseIdeSettingsResult =
  | { ok: true; settings: IdeSettingsPatch; extra: Record<string, unknown> }
  | { ok: false; error: string };

/** Parses and validates settings.json text; omitted known keys reset to defaults, unknown keys are kept verbatim. */
export function parseIdeSettingsJson(text: string): ParseIdeSettingsResult {
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch (err) {
    return { ok: false, error: `JSON 语法错误：${err instanceof Error ? err.message : String(err)}` };
  }
  if (!isRecord(raw)) {
    return { ok: false, error: "settings.json 根节点必须是一个 JSON 对象" };
  }
  const next = Object.fromEntries(ENTRIES.map((e) => [e.settingKey, DEFAULT_SETTINGS[e.settingKey]])) as Record<string, unknown>;
  const extra: Record<string, unknown> = {};
  for (const [k, v] of Object.entries(raw)) {
    const entry = ENTRY_BY_JSON_KEY.get(k);
    if (!entry) {
      extra[k] = v;
      continue;
    }
    const parsed = entry.fromJson(v);
    if (!parsed.ok) return parsed;
    next[entry.settingKey] = parsed.value;
  }
  return { ok: true, settings: next as unknown as IdeSettingsPatch, extra };
}

/** Validates and commits settings.json to DeviceSettings and localStorage; throws with a Chinese message when invalid. */
export function saveIdeSettingsJson(text: string): void {
  const parsed = parseIdeSettingsJson(text);
  if (!parsed.ok) throw new Error(parsed.error);
  writeExtraIdeSettings(parsed.extra);
  updateSettings(parsed.settings);
}
