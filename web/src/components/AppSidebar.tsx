import { useState } from "react";

import { NodeFolder } from "~/components/sidebar/NodeFolder";
import { SidebarFooter } from "~/components/sidebar/SidebarFooter";
import { SidebarHeader } from "~/components/sidebar/SidebarHeader";
import { SidebarSearch } from "~/components/sidebar/SidebarSearch";
import { SidebarContent } from "~/components/ui/sidebar";
import { useAppStore } from "~/state/store";

export function AppSidebar() {
  const nodeOrder = useAppStore((s) => s.nodeOrder);
  const [query, setQuery] = useState("");
  return (
    <>
      <SidebarHeader />
      <SidebarSearch value={query} onChange={setQuery} />
      <SidebarContent className="gap-4 px-2 pt-1 pb-2">
        {nodeOrder.map((id) => (
          <NodeFolder key={id} nodeId={id} query={query.trim()} />
        ))}
      </SidebarContent>
      <SidebarFooter />
    </>
  );
}
