// The desktop client's way off its own local endpoint: the person picks a
// hub saved before or types the URL of one, and the settings switch to it.

import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import { useState } from "react";

import { Button } from "~/components/ui/button";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogPopup, DialogTitle } from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { isHubUrl, type DesktopHub } from "~/lib/desktop";

/** A saved hub by id, or a new one to save. */
export type HubTarget = { id: string } | { title: string; url: string };

export const NEW_HUB = "new";

/**
 * The choice the dialog shows: what the person picked while it still exists,
 * else the first saved hub, so the default follows the hubs as they load or go.
 */
export function hubChoice(picked: string | null, hubs: DesktopHub[]): string {
  if (picked === NEW_HUB || hubs.some((h) => h.id === picked)) return picked!;
  return hubs[0]?.id ?? NEW_HUB;
}

export function SwitchToHubDialog(props: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  hubs: DesktopHub[];
  busy: boolean;
  onSwitch: (target: HubTarget) => void;
}) {
  const [picked, setPicked] = useState<string | null>(null);
  const [title, setTitle] = useState("");
  const [url, setUrl] = useState("https://");
  const choice = hubChoice(picked, props.hubs);

  const target = (): HubTarget =>
    choice === NEW_HUB ? { title: title.trim() || url.trim().replace(/^https?:\/\//, ""), url: url.trim() } : { id: choice };

  return (
    <Dialog open={props.open} onOpenChange={props.onOpenChange}>
      <DialogPopup className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>切换到网址</DialogTitle>
          <DialogDescription>
            改为连接已经发布的 Hub，比如 Mac mini 的 Tailscale 地址。会先确认能连上它，再停止本机独立端点和它的节点，上面正在运行的会话会中断；以后可以在这里切回本机。
          </DialogDescription>
        </DialogHeader>
        <DialogPanel>
          <RadioGroup value={choice} onValueChange={(v) => setPicked(v as string)} aria-label="要切换到的 Hub" className="flex flex-col gap-2">
            {props.hubs.map((h) => (
              <Radio.Root
                key={h.id}
                value={h.id}
                className="flex min-w-0 cursor-pointer flex-col gap-0.5 rounded-lg border border-border px-3 py-2 text-left outline-none hover:bg-accent/50 focus-visible:ring-2 focus-visible:ring-ring data-[checked]:border-ring data-[checked]:ring-1 data-[checked]:ring-ring"
              >
                <span className="truncate text-sm">{h.title}</span>
                <span className="truncate font-mono text-muted-foreground text-xs">{h.url}</span>
              </Radio.Root>
            ))}
            <Radio.Root
              value={NEW_HUB}
              className="flex min-w-0 cursor-pointer rounded-lg border border-border px-3 py-2 text-left text-sm outline-none hover:bg-accent/50 focus-visible:ring-2 focus-visible:ring-ring data-[checked]:border-ring data-[checked]:ring-1 data-[checked]:ring-ring"
            >
              新网址
            </Radio.Root>
          </RadioGroup>
          {choice === NEW_HUB && (
            <div className="mt-2 flex flex-col gap-2">
              <Input
                value={url}
                onChange={(e) => setUrl(e.target.value)}
                placeholder="https://code.example.com"
                aria-label="Hub 网址"
                className="h-8 font-mono text-xs"
              />
              <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder="名称（可不填，如 Mac mini）" aria-label="Hub 名称" className="h-8 text-xs" />
            </div>
          )}
        </DialogPanel>
        <DialogFooter>
          <Button variant="ghost" onClick={() => props.onOpenChange(false)}>
            取消
          </Button>
          <Button disabled={props.busy || (choice === NEW_HUB && !isHubUrl(url))} onClick={() => props.onSwitch(target())}>
            切换并停止本机端点
          </Button>
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  );
}
