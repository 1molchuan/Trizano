// Adapted from t3code (MIT License, see web/LICENSE-t3code): apps/web/src/components/chat/ComposerFooterControls.tsx (ComposerPermissionsSection).

import { HandIcon, LockIcon, PenLineIcon, ShieldCheckIcon, ShieldIcon, ShieldOffIcon, type LucideIcon } from "lucide-react";
import { useEffect, useRef, useState } from "react";

import { ModeLevel, type Agent } from "@molchuan/proto/node/v1/agent";

import { Button } from "~/components/ui/button";
import { Popover, PopoverPopup, PopoverTrigger } from "~/components/ui/popover";
import { Segmented, SegmentedItem } from "~/components/ui/segmented";
import { Spinner } from "~/components/ui/spinner";
import { cn } from "~/lib/utils";

const levelIcons: Record<ModeLevel, LucideIcon> = {
  [ModeLevel.UNSPECIFIED]: ShieldIcon,
  [ModeLevel.READ_ONLY]: LockIcon,
  [ModeLevel.ASK]: HandIcon,
  [ModeLevel.ACCEPT_EDITS]: PenLineIcon,
  [ModeLevel.AUTO]: ShieldCheckIcon,
  [ModeLevel.FULL_ACCESS]: ShieldOffIcon,
};

function levelColor(level: ModeLevel): string {
  if (level === ModeLevel.ASK) return "text-warning-foreground";
  if (level === ModeLevel.FULL_ACCESS) return "text-destructive-foreground";
  return "text-foreground/80";
}

/** The permission mode: a chip naming it, opening the modes as icons from most careful to least. */
export function ModeMenu({
  agent,
  value,
  onChange,
  busy,
}: {
  agent: Agent;
  value: string;
  onChange: (mode: string) => void;
  busy?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [preview, setPreview] = useState<string>();
  const currentRef = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const toggle = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.shiftKey && e.key.toLowerCase() === "a") {
        e.preventDefault();
        setOpen((o) => !o);
      }
    };
    window.addEventListener("keydown", toggle);
    return () => window.removeEventListener("keydown", toggle);
  }, []);

  if (agent.modes.length === 0) return null;
  const modes = agent.modes.toSorted((a, b) => a.level - b.level);
  const current = modes.find((m) => m.id === value) ?? modes[0]!;
  const shown = modes.find((m) => m.id === preview) ?? current;
  const Icon = levelIcons[current.level];

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        render={<Button variant="ghost" size="chip" className={cn("min-w-0", levelColor(current.level))} />}
        aria-label={`权限：${current.title}`}
      >
        <Icon className="size-4" />
        <span className="truncate max-sm:hidden">{current.title}</span>
        {busy && <Spinner className="size-3" />}
      </PopoverTrigger>
      {/* Opens on the current mode, so focusing it describes the mode in use. */}
      <PopoverPopup side="top" align="start" sideOffset={8} initialFocus={currentRef} className="w-72 rounded-menu shadow-panel">
        <div className="flex flex-col gap-2">
          <p className="font-medium text-muted-foreground text-xs">权限</p>
          <Segmented
            aria-label="权限"
            value={current.id}
            onValueChange={(id) => {
              onChange(id);
              setOpen(false);
            }}
            className="w-full"
          >
            {modes.map((m) => {
              const ModeIcon = levelIcons[m.level];
              return (
                <SegmentedItem
                  key={m.id}
                  ref={m === current ? currentRef : undefined}
                  value={m.id}
                  aria-label={m.title}
                  className="flex-1"
                  onPointerEnter={() => setPreview(m.id)}
                  onPointerLeave={() => setPreview(undefined)}
                  onFocus={() => setPreview(m.id)}
                  onBlur={() => setPreview(undefined)}
                >
                  <ModeIcon />
                </SegmentedItem>
              );
            })}
          </Segmented>
          <div className="grid gap-0.5" aria-hidden>
            <span className={cn("text-sm", shown === current ? "text-foreground" : "text-muted-foreground")}>{shown.title}</span>
            {/* Two lines kept free so previewing another mode does not move the menu. */}
            <span className="line-clamp-2 min-h-8 text-muted-foreground text-xs leading-4">{shown.description}</span>
          </div>
        </div>
      </PopoverPopup>
    </Popover>
  );
}
