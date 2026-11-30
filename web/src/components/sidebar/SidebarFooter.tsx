import { Settings2Icon } from "lucide-react";

import { useOpenSettings } from "~/components/settings/navigation";
import { Hint } from "~/components/ui/hint";
import { Kbd } from "~/components/ui/kbd";
import { SidebarFooter as SidebarFooterSlot } from "~/components/ui/sidebar";
import { cn } from "~/lib/utils";
import { useAppStore } from "~/state/store";

const STREAM = {
  live: { label: "已连接", dot: "bg-success" },
  connecting: { label: "连接中…", dot: "bg-muted-foreground" },
  reconnecting: { label: "重连中…", dot: "bg-warning" },
} as const;

export function SidebarFooter() {
  const stream = STREAM[useAppStore((s) => s.stream)];
  const openSettings = useOpenSettings();
  return (
    <SidebarFooterSlot className="hairline-t flex-row items-center gap-1 border-sidebar-border/80 border-t px-2 py-1.5">
      <Hint
        label={
          <span className="flex items-center gap-2">
            打开设置 <Kbd keys="mod+," />
          </span>
        }
      >
        <button
          type="button"
          onClick={() => openSettings("general")}
          className="flex h-8 flex-1 cursor-pointer items-center gap-2 rounded-lg px-(--sidebar-row-content-inset) text-[13px] text-sidebar-foreground/85 outline-none transition-colors hover:bg-sidebar-accent hover:text-sidebar-foreground focus-visible:ring-2 focus-visible:ring-ring"
        >
          <Settings2Icon className="size-4 shrink-0 text-sidebar-muted-foreground" />
          <span>设置</span>
        </button>
      </Hint>
      <Hint label={stream.label}>
        <span className="flex h-8 shrink-0 items-center gap-1.5 px-2 text-[11px] text-sidebar-muted-foreground" role="status" aria-label={stream.label}>
          <span className={cn("size-1.5 rounded-full", stream.dot)} />
          <span className="hidden sm:inline">{stream.label}</span>
        </span>
      </Hint>
    </SidebarFooterSlot>
  );
}
