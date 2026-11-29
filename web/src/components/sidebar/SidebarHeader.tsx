import { Link } from "@tanstack/react-router";
import { SquarePenIcon } from "lucide-react";

import { Hint } from "~/components/ui/hint";
import { Button } from "~/components/ui/button";
import { SidebarHeader as SidebarHeaderSlot } from "~/components/ui/sidebar";

export function SidebarHeader() {
  return (
    <SidebarHeaderSlot className="h-(--workspace-topbar-height) shrink-0 flex-row items-center justify-between gap-2 px-3 py-0">
      <Link to="/" className="flex items-center gap-2 rounded-md outline-none focus-visible:ring-2 focus-visible:ring-ring">
        <img src="/favicon.svg" alt="" className="size-5" />
        <span className="font-semibold text-sm tracking-tight">
          1molchuan <span className="font-normal text-muted-foreground">code</span>
        </span>
      </Link>
      <Hint label="新会话" side="bottom">
        <Button variant="ghost" size="icon-sm" render={<Link to="/" />} aria-label="新会话">
          <SquarePenIcon />
        </Button>
      </Hint>
    </SidebarHeaderSlot>
  );
}
