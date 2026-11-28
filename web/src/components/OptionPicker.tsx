import { CpuIcon, ShieldIcon } from "lucide-react";

import type { AgentMode, AgentModel } from "@molchuan/proto/node/v1/agent";

import { Select, SelectItem, SelectPopup, SelectTrigger, SelectValue } from "~/components/ui/select";

type Option = AgentModel | AgentMode;

/** A compact picker for an agent's models or modes, as in the composer footer. */
export function OptionPicker({
  kind,
  value,
  options,
  onChange,
  disabled,
}: {
  kind: "model" | "mode";
  value: string;
  options: Option[];
  onChange: (id: string) => void;
  disabled?: boolean;
}) {
  return (
    <Select
      value={value}
      onValueChange={(v) => onChange(v as string)}
      items={options.map((o) => ({ value: o.id, label: o.title }))}
      disabled={disabled ?? false}
    >
      <SelectTrigger variant="ghost" size="xs" aria-label={kind === "model" ? "模型" : "模式"} className="w-auto min-w-0">
        {kind === "model" ? <CpuIcon className="size-3.5" /> : <ShieldIcon className="size-3.5" />}
        <SelectValue />
      </SelectTrigger>
      <SelectPopup>
        {options.map((o) => (
          <SelectItem key={o.id} value={o.id}>
            <span className="flex flex-col">
              <span>{o.title}</span>
              {o.description && <span className="text-muted-foreground text-xs">{o.description}</span>}
            </span>
          </SelectItem>
        ))}
      </SelectPopup>
    </Select>
  );
}
