import { cn } from "~/lib/utils";

/** Claude's three-dot working mark (styled by .working-mark in index.css); `still` shows the 7px resting dot. */
export function WorkingMark({ still, className }: { still?: boolean; className?: string }) {
  return (
    <svg
      aria-hidden="true"
      className={cn("working-mark", className)}
      data-static={still || undefined}
      viewBox="0 0 20 20"
    >
      <circle cx="2.9" cy="9.8" data-dot="start" r="1.75" />
      <circle cx="9.7" cy="9.8" data-dot="middle" r="1.2" />
      <circle cx="16.5" cy="9.8" data-dot="end" r="1.75" />
    </svg>
  );
}
