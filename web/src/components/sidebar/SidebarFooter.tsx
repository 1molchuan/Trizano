import { MonitorIcon, MoonIcon, ServerCogIcon, ShieldCheckIcon, SunIcon } from "lucide-react";
import { useState } from "react";

import { AddNodeDialog } from "~/components/AddNodeDialog";
import { DevicesDialog } from "~/components/DevicesDialog";
import { Hint } from "~/components/ui/hint";
import { Button } from "~/components/ui/button";
import { Menu, MenuGroup, MenuGroupLabel, MenuPopup, MenuRadioGroup, MenuRadioItem, MenuSeparator, MenuTrigger } from "~/components/ui/menu";
import { SidebarFooter as SidebarFooterSlot } from "~/components/ui/sidebar";
import { useTheme, type Theme, type ThemeVariant } from "~/hooks/useTheme";
import { cn } from "~/lib/utils";
import { useAppStore } from "~/state/store";

const STREAM = {
  live: { label: "已连接", dot: "bg-success" },
  connecting: { label: "正在连接…", dot: "bg-muted-foreground" },
  reconnecting: { label: "重新连接中…", dot: "bg-warning" },
} as const;

export function SidebarFooter() {
  const stream = STREAM[useAppStore((s) => s.stream)];
  const [addingNode, setAddingNode] = useState(false);
  const [showingDevices, setShowingDevices] = useState(false);
  return (
    <SidebarFooterSlot className="flex-row items-center gap-0.5 px-2 py-2">
      <Hint label="添加机器">
        <Button variant="ghost" size="icon-sm" onClick={() => setAddingNode(true)} aria-label="添加机器">
          <ServerCogIcon />
        </Button>
      </Hint>
      <AddNodeDialog open={addingNode} onOpenChange={setAddingNode} />
      <Hint label="设备与登录">
        <Button variant="ghost" size="icon-sm" onClick={() => setShowingDevices(true)} aria-label="设备与登录">
          <ShieldCheckIcon />
        </Button>
      </Hint>
      <DevicesDialog open={showingDevices} onOpenChange={setShowingDevices} />
      <ThemeMenu />
      <Hint label={stream.label}>
        <span className="ms-auto flex size-7 items-center justify-center" role="status" aria-label={stream.label}>
          <span className={cn("size-1.5 rounded-full", stream.dot)} />
        </span>
      </Hint>
    </SidebarFooterSlot>
  );
}

const THEME_ICON = { light: SunIcon, dark: MoonIcon, system: MonitorIcon } as const;

function ThemeMenu() {
  const { theme, setTheme, variant, setVariant } = useTheme();
  const Icon = THEME_ICON[theme];
  return (
    <Menu>
      <Hint label="主题">
        <MenuTrigger render={<Button variant="ghost" size="icon-sm" aria-label="主题" />}>
          <Icon />
        </MenuTrigger>
      </Hint>
      <MenuPopup side="top" align="start">
        <MenuGroup>
          <MenuGroupLabel>外观</MenuGroupLabel>
          <MenuRadioGroup value={theme} onValueChange={(v) => setTheme(v as Theme)}>
            <MenuRadioItem value="light">亮色</MenuRadioItem>
            <MenuRadioItem value="dark">暗色</MenuRadioItem>
            <MenuRadioItem value="system">跟随系统</MenuRadioItem>
          </MenuRadioGroup>
        </MenuGroup>
        <MenuSeparator />
        <MenuGroup>
          <MenuGroupLabel>配色</MenuGroupLabel>
          <MenuRadioGroup value={variant} onValueChange={(v) => setVariant(v as ThemeVariant)}>
            <MenuRadioItem value="claude">暖色</MenuRadioItem>
            <MenuRadioItem value="claude-code">中性</MenuRadioItem>
          </MenuRadioGroup>
        </MenuGroup>
      </MenuPopup>
    </Menu>
  );
}
