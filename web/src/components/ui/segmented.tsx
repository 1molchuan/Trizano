"use client";

import { Toggle as TogglePrimitive } from "@base-ui/react/toggle";
import { ToggleGroup as ToggleGroupPrimitive } from "@base-ui/react/toggle-group";

import { cn } from "~/lib/utils";

type SegmentedProps<Value extends string> = Omit<
  ToggleGroupPrimitive.Props<Value>,
  "value" | "defaultValue" | "onValueChange" | "multiple"
> & {
  value: Value;
  onValueChange: (value: Value) => void;
};

/** Single-choice segmented control; pressing the active segment keeps it selected. */
function Segmented<Value extends string>({
  className,
  value,
  onValueChange,
  ...props
}: SegmentedProps<Value>) {
  return (
    <ToggleGroupPrimitive<Value>
      className={cn("inline-flex w-fit items-center gap-0.5 rounded-lg bg-foreground/[0.06] p-0.5", className)}
      data-slot="segmented"
      value={[value]}
      onValueChange={(next) => {
        if (next[0]) onValueChange(next[0]);
      }}
      {...props}
    />
  );
}

function SegmentedItem<Value extends string>({ className, ...props }: TogglePrimitive.Props<Value>) {
  return (
    <TogglePrimitive<Value>
      className={cn(
        "inline-flex h-6 cursor-pointer select-none items-center justify-center gap-1 whitespace-nowrap rounded-md px-2 font-medium text-muted-foreground text-xs outline-none transition-[color,background-color,box-shadow] duration-100 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring disabled:pointer-events-none disabled:opacity-40 data-pressed:bg-card data-pressed:text-foreground data-pressed:shadow-xs [&_svg:not([class*='size-'])]:size-3.5 [&_svg]:shrink-0",
        className,
      )}
      data-slot="segmented-item"
      {...props}
    />
  );
}

export { Segmented, SegmentedItem };
