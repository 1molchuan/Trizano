import { CheckIcon, CopyIcon } from "lucide-react";
import { useState } from "react";

import type { Entry } from "@molchuan/proto/hub/v1/auth";

import { Button } from "~/components/ui/button";
import { DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogTitle } from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { toast } from "~/state/toast";

function initialExistingOrigin(entries: Entry[], currentOrigin: string): string {
  const matched = entries.find((e) => e.origin === currentOrigin);
  if (matched) return matched.origin;
  if (entries.length === 1) return entries[0]!.origin;
  const host = new URL(currentOrigin).hostname;
  return host === "localhost" || host === "127.0.0.1" || host === "[::1]" ? "" : currentOrigin;
}

/** Guided instructions to deploy and join another entry into the roster. */
export function AddEntryForm({
  entries,
  currentOrigin,
  onDone,
}: {
  entries: Entry[];
  currentOrigin: string;
  onDone: () => void;
}) {
  const [existingOrigin, setExistingOrigin] = useState(() => initialExistingOrigin(entries, currentOrigin));
  const [newOrigin, setNewOrigin] = useState("");
  const [copied, setCopied] = useState(false);

  const existing = existingOrigin.trim().replace(/\/+$/, "") || "<已有入口地址>";
  const next = newOrigin.trim().replace(/\/+$/, "") || "<新入口地址>";
  const joinCommand = `trizano-carbon entry join ${existing} --origin ${next}`;

  const copyJoin = async () => {
    try {
      await navigator.clipboard.writeText(joinCommand);
      setCopied(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      toast("复制失败", "请手动复制下方命令", { tone: "error" });
    }
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>添加入口</DialogTitle>
        <DialogDescription>在另一台机器（比如 VPS）上再部署一个入口，作为备用。</DialogDescription>
      </DialogHeader>
      <DialogPanel className="flex flex-col gap-3 text-sm">
        <label className="flex flex-col gap-1.5">
          <span className="text-muted-foreground text-xs">已有入口地址</span>
          <Input
            value={existingOrigin}
            onChange={(e) => setExistingOrigin(e.target.value)}
            placeholder="https://hub.example.com"
            className="font-mono"
          />
        </label>
        <label className="flex flex-col gap-1.5">
          <span className="text-muted-foreground text-xs">新入口的对外地址（可选）</span>
          <Input
            value={newOrigin}
            onChange={(e) => setNewOrigin(e.target.value)}
            placeholder="https://hub2.example.com"
            className="font-mono"
          />
        </label>
        <div className="flex flex-col gap-1.5">
          <span className="text-muted-foreground text-xs">
            1. 先给新机器配好 HTTPS 地址（Tailscale Serve、Cloudflare Tunnel 或 Caddy，见 deploy/README.md），再在新机器上运行：
          </span>
          <div className="flex items-center gap-2 rounded-lg border border-border bg-muted/50 px-3 py-2">
            <code className="min-w-0 flex-1 overflow-x-auto font-mono text-xs">{joinCommand}</code>
            <Button size="icon-xs" variant="ghost" onClick={() => void copyJoin()} aria-label="复制加入命令">
              {copied ? <CheckIcon className="size-3.5 text-success" /> : <CopyIcon className="size-3.5" />}
            </Button>
          </div>
        </div>
        <div className="flex flex-col gap-1 text-muted-foreground text-xs">
          <span>
            2. 新机器会显示 6 位验证码，在已登录的设备上批准，或在已有入口的机器上运行{" "}
            <code className="font-mono text-foreground">trizano-carbon approve &lt;验证码&gt;</code>。
          </span>
          <span>
            3. 批准后在新机器上启动入口：
            <code className="font-mono text-foreground">trizano-carbon --origin {next} --no-local-node</code>
            （这台机器也要跑智能体的话，去掉 <code className="font-mono text-foreground">--no-local-node</code>）。
          </span>
          <span className="mt-1 text-[11px] text-muted-foreground/80">
            手机和桌面端会自动发现新入口，不用重新配对。第一个入口的密钥是名册的最终依据，记得用{" "}
            <code className="font-mono">trizano-carbon backup</code> 备份它。
          </span>
        </div>
      </DialogPanel>
      <DialogFooter>
        <Button onClick={onDone}>关闭</Button>
      </DialogFooter>
    </>
  );
}
