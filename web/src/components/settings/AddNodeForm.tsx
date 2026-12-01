import { ServerIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { ConnectError } from "@connectrpc/connect";
import type { SshHost } from "@molchuan/proto/hub/v1/node";

import { Button } from "~/components/ui/button";
import { DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogTitle } from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { ScrollArea } from "~/components/ui/scroll-area";
import { Spinner } from "~/components/ui/spinner";
import { useAction } from "~/hooks/useAction";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { toast } from "~/state/toast";

/** The title the hub gives a node when none is set. */
function defaultTitle(destination: string, distro: string): string {
  if (!distro) return destination;
  return destination ? `${destination} · WSL ${distro}` : `WSL ${distro}`;
}

/**
 * Adds a machine the hub reaches over ssh, or a WSL distribution of a Windows machine, inside a dialog.
 * The hub installs the node program there on first connect, so the machine only needs ssh access.
 */
export function AddNodeForm({ onDone }: { onDone: () => void }) {
  const [hosts, setHosts] = useState<SshHost[]>([]);
  const [destination, setDestination] = useState("");
  const [distro, setDistro] = useState("");
  const [title, setTitle] = useState("");
  const [adding, run] = useAction();
  // Only a hub on Windows has WSL distributions of its own.
  const hubOnWindows = useAppStore((s) => s.nodes.local?.node.info?.os === "windows");
  const target = destination.trim();
  const wsl = distro.trim();

  useEffect(() => {
    const abort = new AbortController();
    hub.nodes.listSshHosts({}, { signal: abort.signal }).then(
      (res) => setHosts(res.hosts),
      (err) => {
        if (!abort.signal.aborted) toast("无法读取 ssh 配置", ConnectError.from(err).rawMessage, { tone: "error" });
      },
    );
    return () => abort.abort();
  }, []);

  const add = async () => {
    const res = await run("无法添加机器", (signal) =>
      hub.nodes.addNode({ sshHost: target, wslDistro: wsl, title: title.trim() }, { signal }),
    );
    if (res) onDone();
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>添加机器</DialogTitle>
        <DialogDescription>
          hub 用自己机器上的 ssh 连过去，第一次连接时自动安装节点程序。需要能免密登录（密钥或 ssh-agent）。Windows
          机器上，节点直接运行在 Windows 上，或运行在它的某个 WSL 分发里；直接运行时上传要用 sshd 的 SFTP。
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
          <span className="text-muted-foreground text-xs">
            {hubOnWindows ? "ssh 目标（配置里的别名，或 user@host；添加 hub 这台机器的 WSL 分发时留空）" : "ssh 目标（配置里的别名，或 user@host）"}
          </span>
          <Input value={destination} onChange={(e) => setDestination(e.target.value)} placeholder="vps-hk" className="font-mono" />
        </label>
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="text-muted-foreground text-xs">WSL 分发（可选）</span>
          <Input value={distro} onChange={(e) => setDistro(e.target.value)} placeholder="Ubuntu-24.04" className="font-mono" />
          <span className="text-muted-foreground text-xs">
            {hubOnWindows
              ? "只填分发、不填 ssh 目标：添加 hub 这台 Windows 上的分发。两者都填：添加那台 Windows 机器上的分发。"
              : "ssh 目标是 Windows 机器时：留空则节点直接运行在 Windows 上；填写则运行在它的这个 WSL 分发里，可用的分发名用 wsl -l 查看。"}
          </span>
        </label>
        <label className="flex flex-col gap-1.5 text-sm">
          <span className="text-muted-foreground text-xs">显示名称（可选）</span>
          <Input value={title} onChange={(e) => setTitle(e.target.value)} placeholder={defaultTitle(target, wsl) || "香港 VPS"} />
        </label>
      </DialogPanel>
      <DialogFooter>
        <Button variant="ghost" onClick={onDone}>
          取消
        </Button>
        <Button onClick={() => void add()} disabled={adding || (target === "" && !(hubOnWindows && wsl !== ""))}>
          {adding && <Spinner />}
          添加
        </Button>
      </DialogFooter>
    </>
  );
}
