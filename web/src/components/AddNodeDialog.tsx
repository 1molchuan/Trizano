import { ServerIcon } from "lucide-react";
import { useEffect, useState } from "react";

import type { SshHost } from "@molchuan/proto/hub/v1/node";

import { Button } from "~/components/ui/button";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPanel,
  DialogPopup,
  DialogTitle,
} from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { ScrollArea } from "~/components/ui/scroll-area";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { attempt } from "~/state/toast";

/**
 * Adds a machine the hub reaches over ssh. The hub installs the node program
 * there on first connect, so the machine only needs ssh access.
 */
export function AddNodeDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const [hosts, setHosts] = useState<SshHost[]>([]);
  const [destination, setDestination] = useState("");
  const [title, setTitle] = useState("");

  useEffect(() => {
    if (!open) return;
    setDestination("");
    setTitle("");
    void attempt("无法读取 ssh 配置", async () => setHosts((await hub.nodes.listSshHosts({})).hosts));
  }, [open]);

  const add = async () => {
    const res = await attempt("无法添加机器", () => hub.nodes.addNode({ sshHost: destination.trim(), title: title.trim() }));
    if (res) onOpenChange(false);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogPopup className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>添加机器</DialogTitle>
          <DialogDescription>
            hub 用自己机器上的 ssh 连过去，第一次连接时自动安装节点程序。需要能免密登录（密钥或 ssh-agent）。
          </DialogDescription>
        </DialogHeader>
        <DialogPanel className="flex flex-col gap-3">
          {hosts.length > 0 && (
            <ScrollArea className="max-h-56 rounded-lg border border-border">
              <ul className="p-1">
                {hosts.map((h) => (
                  <li key={h.alias}>
                    <button
                      type="button"
                      className={cn(
                        "flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm hover:bg-accent",
                        destination === h.alias && "bg-accent",
                      )}
                      onClick={() => setDestination(h.alias)}
                    >
                      <ServerIcon className="size-4 shrink-0 text-muted-foreground" />
                      <span className="font-medium">{h.alias}</span>
                      <span className="truncate text-muted-foreground text-xs">
                        {[h.user && `${h.user}@`, h.hostname, h.port && `:${h.port}`].filter(Boolean).join("")}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </ScrollArea>
          )}
          <label className="flex flex-col gap-1.5 text-sm">
            <span className="text-muted-foreground text-xs">ssh 目标（配置里的别名，或 user@host）</span>
            <Input value={destination} onChange={(e) => setDestination(e.target.value)} placeholder="vps-hk" className="font-mono" />
          </label>
          <label className="flex flex-col gap-1.5 text-sm">
            <span className="text-muted-foreground text-xs">显示名称（可选）</span>
            <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder={destination || "香港 VPS"} />
          </label>
        </DialogPanel>
        <DialogFooter>
          <Button variant="ghost" onClick={() => onOpenChange(false)}>
            取消
          </Button>
          <Button onClick={() => void add()} disabled={destination.trim() === ""}>
            添加
          </Button>
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  );
}
