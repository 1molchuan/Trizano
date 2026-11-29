import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

import { Button } from "~/components/ui/button";

/** A pane's centered message, with an optional icon above and a button below. */
export function PaneEmpty(props: { icon?: LucideIcon; action?: { label: string; run: () => void }; children: ReactNode }) {
  return (
    <div className="flex h-full flex-col items-center justify-center gap-3 p-6 text-center text-muted-foreground text-sm">
      {props.icon && <props.icon className="size-6 opacity-60" />}
      <div>{props.children}</div>
      {props.action && (
        <Button size="xs" variant="outline" onClick={props.action.run}>
          {props.action.label}
        </Button>
      )}
    </div>
  );
}
