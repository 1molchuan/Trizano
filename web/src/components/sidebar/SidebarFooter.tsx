import { Link } from "@tanstack/react-router";
import { BarChart3Icon, Settings2Icon } from "lucide-react";

import { useOpenSettings } from "~/components/settings/navigation";
import { Button } from "~/components/ui/button";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import { SidebarFooter as SidebarFooterSlot } from "~/components/ui/sidebar";
import { cn } from "~/lib/utils";
import { useAppStore } from "~/state/store";

const STREAM = {
  live: { label: "已连接", dot: "bg-success" },
  connecting: { label: "正在连接…", dot: "bg-muted-foreground" },
  reconnecting: { label: "重新连接中…", dot: "bg-warning" },
} as const;

export function SidebarFooter() {
  const stream = STREAM[useAppStore((s) => s.stream)];
  const openSettings = useOpenSettings();
  return (
    <SidebarFooterSlot className="hairline-t flex-row items-center gap-1 border-sidebar-border/80 border-t px-2 py-2">
      <Hint
        label={
          <span className="flex items-center gap-2">
            打开设置 <Kbd keys="mod+," />
          </span>
        }
      >
        <Button variant="ghost" size="sm" className="text-sidebar-foreground/80" onClick={() => openSettings("general")}>
          <Settings2Icon />
          设置
        </Button>
      </Hint>
      <Hint label="多智能体用量与费用统计">
        <Button variant="ghost" size="sm" className="text-sidebar-foreground/80" render={<Link to="/usage" />}>
          <BarChart3Icon />
          用量
        </Button>
      </Hint>
      <Hint label={stream.label}>
        <span className="ms-auto flex size-7 items-center justify-center" role="status" aria-label={stream.label}>
          <span className={cn("size-1.5 rounded-full", stream.dot)} />
        </span>
      </Hint>
    </SidebarFooterSlot>
  );
}
