// The settings pages and every row on them, for the settings navigation, its
// search and the command palette.

import {
  AppWindowIcon,
  ArchiveIcon,
  BellIcon,
  BotIcon,
  CodeXmlIcon,
  FileDiffIcon,
  FolderTreeIcon,
  InfoIcon,
  KeyboardIcon,
  MessageSquareTextIcon,
  MessagesSquareIcon,
  PaletteIcon,
  ServerIcon,
  Settings2Icon,
  ShieldCheckIcon,
  SquareTerminalIcon,
  type LucideIcon,
} from "lucide-react";

export type SettingsSectionId =
  | "general"
  | "appearance"
  | "chat"
  | "terminal"
  | "diffs"
  | "keybindings"
  | "agents"
  | "new-session"
  | "workspaces"
  | "ide"
  | "editor"
  | "machines"
  | "devices"
  | "notify"
  | "archived"
  | "about";

export interface SettingsSectionInfo {
  id: SettingsSectionId;
  title: string;
  icon: LucideIcon;
}

/** The navigation's groups in order; the first and the last show no name. */
export const SECTION_GROUPS: { title?: string; sections: SettingsSectionInfo[] }[] = [
  {
    sections: [
      { id: "general", title: "通用", icon: Settings2Icon },
      { id: "appearance", title: "外观", icon: PaletteIcon },
      { id: "chat", title: "聊天", icon: MessageSquareTextIcon },
      { id: "terminal", title: "终端", icon: SquareTerminalIcon },
      { id: "diffs", title: "差异", icon: FileDiffIcon },
      { id: "keybindings", title: "快捷键", icon: KeyboardIcon },
    ],
  },
  {
    title: "智能体",
    sections: [
      { id: "agents", title: "智能体", icon: BotIcon },
      { id: "new-session", title: "新会话", icon: MessagesSquareIcon },
    ],
  },
  {
    title: "代码",
    sections: [
      { id: "ide", title: "IDE", icon: AppWindowIcon },
      { id: "workspaces", title: "工作区", icon: FolderTreeIcon },
      { id: "editor", title: "编辑器", icon: CodeXmlIcon },
    ],
  },
  {
    title: "连接",
    sections: [
      { id: "machines", title: "机器", icon: ServerIcon },
      { id: "devices", title: "设备与登录", icon: ShieldCheckIcon },
      { id: "notify", title: "通知渠道", icon: BellIcon },
    ],
  },
  {
    sections: [
      { id: "archived", title: "归档", icon: ArchiveIcon },
      { id: "about", title: "关于", icon: InfoIcon },
    ],
  },
];

export const SECTIONS: SettingsSectionInfo[] = SECTION_GROUPS.flatMap((g) => g.sections);

export function sectionOf(id: string): SettingsSectionInfo | undefined {
  return SECTIONS.find((s) => s.id === id);
}

export interface SettingsEntry {
  /** The row's DOM id; a page's own id, which the page carries, for pages without fixed rows. */
  id: string;
  title: string;
  section: SettingsSectionId;
  keywords: string[];
}

export const SETTINGS_INDEX: SettingsEntry[] = [
  { id: "notifications", title: "会话通知", section: "general", keywords: ["通知", "系统通知", "提示音", "声音"] },
  { id: "in-app-notifications", title: "应用内通知", section: "general", keywords: ["通知", "提示", "toast"] },
  { id: "sidebar-group", title: "侧栏分组", section: "general", keywords: ["侧栏", "分组", "机器", "工作区", "时间", "状态"] },
  { id: "session-sort", title: "会话排序", section: "general", keywords: ["侧栏", "排序", "最近活动", "创建时间"] },
  { id: "hide-child-sessions", title: "隐藏子会话", section: "general", keywords: ["侧栏", "子会话", "委派"] },
  { id: "sidebar-show-children", title: "展开的父会话先显示几个子会话", section: "general", keywords: ["侧栏", "显示", "子会话", "委派"] },
  { id: "sidebar-show-time", title: "显示时间", section: "general", keywords: ["侧栏", "显示", "时间"] },
  { id: "sidebar-show-workspace", title: "显示工作区", section: "general", keywords: ["侧栏", "显示", "工作区"] },
  { id: "sidebar-show-machine", title: "显示机器", section: "general", keywords: ["侧栏", "显示", "机器"] },
  { id: "sidebar-show-branch", title: "显示分支", section: "general", keywords: ["侧栏", "显示", "分支", "git"] },
  { id: "confirm-archive", title: "归档前确认", section: "general", keywords: ["确认", "归档"] },
  { id: "confirm-delete", title: "删除前确认", section: "general", keywords: ["确认", "删除", "移除"] },
  { id: "confirm-terminal-close", title: "关闭终端前确认", section: "general", keywords: ["确认", "终端", "关闭"] },
  { id: "time-format", title: "时间格式", section: "general", keywords: ["时间", "12 小时", "24 小时", "时钟"] },
  { id: "color-scheme", title: "配色方案", section: "appearance", keywords: ["主题", "浅色", "深色", "暗色", "亮色", "跟随系统"] },
  { id: "theme", title: "主题预设", section: "appearance", keywords: ["配色", "星曜", "极夜", "纯黑", "暖色", "中性", "深海", "森影", "鸢尾", "claude", "codex", "t3code"] },
  { id: "system-accent-color", title: "系统强调色", section: "appearance", keywords: ["系统颜色", "强调色", "自定义颜色", "主题色", "accent", "t3code"] },
  { id: "system-background-color", title: "背景底色", section: "appearance", keywords: ["背景颜色", "纯黑", "黑色背景", "白色字体", "background", "oled", "自定义背景"] },
  { id: "chat-width", title: "对话宽度", section: "appearance", keywords: ["宽度", "舒适", "全宽"] },
  { id: "ui-font-size", title: "界面字号", section: "appearance", keywords: ["字号", "字体大小", "缩放"] },
  { id: "code-font-size", title: "代码字号", section: "appearance", keywords: ["字号", "代码", "字体大小"] },
  { id: "code-font-family", title: "代码字体", section: "appearance", keywords: ["字体", "等宽", "代码"] },
  { id: "code-wrap", title: "代码自动换行", section: "appearance", keywords: ["换行", "代码"] },
  { id: "send-shortcut", title: "发送方式", section: "chat", keywords: ["发送", "回车", "Enter", "换行"] },
  { id: "show-reasoning", title: "显示思考过程", section: "chat", keywords: ["思考", "推理", "reasoning"] },
  { id: "expand-work-groups", title: "工作过程默认展开", section: "chat", keywords: ["展开", "工作过程", "工具调用"] },
  { id: "auto-title", title: "会话自动命名", section: "chat", keywords: ["自动重命名", "自动标题", "标题", "命名", "t3code"] },
  { id: "auto-title-instructions", title: "标题生成补充指令", section: "chat", keywords: ["自动标题", "标题提示词", "重命名", "instructions", "t3code"] },
  { id: "terminal-font-size", title: "字号", section: "terminal", keywords: ["终端", "字号", "字体大小"] },
  { id: "terminal-font-family", title: "字体", section: "terminal", keywords: ["终端", "字体"] },
  { id: "terminal-cursor-style", title: "光标样式", section: "terminal", keywords: ["终端", "光标", "块", "竖线", "下划线"] },
  { id: "terminal-cursor-blink", title: "光标闪烁", section: "terminal", keywords: ["终端", "光标", "闪烁"] },
  { id: "terminal-scrollback", title: "回滚行数", section: "terminal", keywords: ["终端", "回滚", "历史", "scrollback"] },
  { id: "diff-layout", title: "布局", section: "diffs", keywords: ["差异", "统一", "并排", "diff"] },
  { id: "diff-word-diff", title: "词级差异", section: "diffs", keywords: ["差异", "词级", "高亮", "word"] },
  { id: "diff-ignore-whitespace", title: "忽略空白改动", section: "diffs", keywords: ["差异", "空白", "空格"] },
  { id: "diff-collapsed", title: "文件默认折叠", section: "diffs", keywords: ["差异", "折叠"] },
  { id: "keybindings", title: "快捷键", section: "keybindings", keywords: ["快捷键", "键盘", "按键"] },
  { id: "agents", title: "智能体", section: "agents", keywords: ["启用", "停用", "可执行文件", "路径", "重新探测", "自定义", "进程合用", "acp", "claude", "codex"] },
  { id: "new-session", title: "默认智能体与模型", section: "new-session", keywords: ["新会话", "模型", "模式", "计划"] },
  { id: "workspaces", title: "工作区", section: "workspaces", keywords: ["工作区", "项目", "脚本", "重命名", "删除"] },
  { id: "ide-activity-bar-location", title: "活动栏位置", section: "ide", keywords: ["ide", "活动栏", "侧栏", "左侧", "顶部", "隐藏", "settings.json"] },
  { id: "ide-side-bar-location", title: "主侧栏位置", section: "ide", keywords: ["ide", "主侧栏", "左侧", "右侧", "布局", "settings.json"] },
  { id: "ide-status-bar-visible", title: "显示状态栏", section: "ide", keywords: ["ide", "状态栏", "底部", "settings.json"] },
  { id: "ide-menu-bar-visibility", title: "菜单栏显示", section: "ide", keywords: ["ide", "菜单栏", "紧凑", "隐藏", "settings.json"] },
  { id: "ide-aux-default-visible", title: "默认显示对话栏", section: "ide", keywords: ["ide", "对话栏", "智能体", "侧栏", "settings.json"] },
  { id: "ide-panel-default-visible", title: "默认显示终端面板", section: "ide", keywords: ["ide", "终端面板", "底部面板", "settings.json"] },
  { id: "editor-tab-size", title: "缩进宽度", section: "ide", keywords: ["内置编辑器", "缩进", "tab", "空格"] },
  { id: "editor-insert-spaces", title: "使用空格缩进", section: "ide", keywords: ["内置编辑器", "缩进", "tab", "空格", "制表符"] },
  { id: "editor-minimap", title: "小地图", section: "ide", keywords: ["内置编辑器", "小地图", "minimap", "缩略图"] },
  { id: "editor-sticky-scroll", title: "粘性滚动", section: "ide", keywords: ["内置编辑器", "粘性滚动", "sticky", "大纲"] },
  { id: "editor", title: "首选编辑器", section: "editor", keywords: ["编辑器", "VS Code", "Cursor", "Windsurf", "Zed", "打开"] },
  { id: "editor-hosts", title: "SSH 主机", section: "editor", keywords: ["编辑器", "ssh", "主机", "Remote-SSH"] },
  { id: "machines", title: "机器", section: "machines", keywords: ["机器", "节点", "添加机器", "移除", "ssh"] },
  { id: "entries", title: "入口", section: "devices", keywords: ["入口", "多入口", "容灾", "备用", "entry"] },
  { id: "devices", title: "设备与登录", section: "devices", keywords: ["设备", "登录", "passkey", "配对", "退出登录"] },
  {
    id: "notify",
    title: "通知渠道",
    section: "notify",
    keywords: ["通知", "渠道", "插件", "Telegram", "飞书", "微信", "Webhook", "机器人", "Server酱", "钉钉", "企业微信", "ntfy"],
  },
  { id: "archived", title: "归档的会话", section: "archived", keywords: ["归档", "取回"] },
  { id: "about", title: "关于", section: "about", keywords: ["版本", "构建", "关于", "t3code", "Hub", "升级", "更新"] },
];

/** The entries whose title, page or keywords hold query, ignoring case. */
export function searchSettings(query: string): SettingsEntry[] {
  const needle = query.trim().toLowerCase();
  return SETTINGS_INDEX.filter((e) =>
    [e.title, sectionOf(e.section)!.title, ...e.keywords].some((s) => s.toLowerCase().includes(needle)),
  );
}
