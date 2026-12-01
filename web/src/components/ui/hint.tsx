// One tooltip for every hint, moved from trigger to trigger (after t3code's
// shared tooltip): the hundreds of hints on a page register no popup of their
// own, and moving between neighbors switches the text at once instead of
// closing one and waiting to open the next.

import type { ReactElement, ReactNode } from "react";

import { Tooltip, TooltipCreateHandle, TooltipPopup, TooltipProvider, TooltipTrigger } from "~/components/ui/tooltip";

type Side = "top" | "bottom" | "left" | "right";

const hints = TooltipCreateHandle<{ label: ReactNode; side: Side }>();

/** A tooltip on one element; none when there is nothing to say. */
export function Hint({
  label,
  side = "top",
  children,
}: {
  label: ReactNode;
  side?: Side;
  children: ReactElement<Record<string, unknown>>;
}) {
  if (!label) return children;
  return <TooltipTrigger handle={hints} payload={{ label, side }} render={children} />;
}

/** Around the app, once: the popup every hint shows in, and the delay all tooltips share. */
export function HintHost({ children }: { children: ReactNode }) {
  return (
    <TooltipProvider delay={500}>
      {children}
      <Tooltip handle={hints}>
        {({ payload }) =>
          payload && (
            <TooltipPopup side={payload.side} className="max-w-64">
              {payload.label}
            </TooltipPopup>
          )
        }
      </Tooltip>
    </TooltipProvider>
  );
}
