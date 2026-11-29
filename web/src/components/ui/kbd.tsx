import type * as React from "react";

import { keyCaps, keysLabel } from "~/lib/keybindings";
import { cn } from "~/lib/utils";

const cap =
  "pointer-events-none inline-flex h-5 min-w-5 select-none items-center justify-center gap-1 rounded-md border border-border bg-muted px-1.5 font-medium font-sans text-foreground/75 text-xs [&_svg:not([class*='size-'])]:size-3";

/** A key cap; with keys ("mod+k") the shortcut as one cap per key, in this platform's names. */
function Kbd({ keys, className, children, ...props }: React.ComponentProps<"kbd"> & { keys?: string }) {
  if (keys === undefined) {
    return (
      <kbd className={cn(cap, className)} data-slot="kbd" {...props}>
        {children}
      </kbd>
    );
  }
  return (
    <KbdGroup aria-label={keysLabel(keys)} {...props}>
      {keyCaps(keys).map((k, i) => (
        <kbd key={i} className={cn(cap, className)} data-slot="kbd">
          {k}
        </kbd>
      ))}
    </KbdGroup>
  );
}

function KbdGroup({ className, ...props }: React.ComponentProps<"kbd">) {
  return <kbd className={cn("inline-flex items-center gap-1", className)} data-slot="kbd-group" {...props} />;
}

export { Kbd, KbdGroup };
