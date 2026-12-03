import { CheckIcon, CopyIcon, ServerIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { ConnectError } from "@connectrpc/connect";
import type { SshHost } from "@molchuan/proto/hub/v1/node";

import { Button } from "~/components/ui/button";
import { DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogTitle } from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { ScrollArea } from "~/components/ui/scroll-area";
import { Spinner } from "~/components/ui/spinner";
import { useAction } from "~/hooks/useAction";
import { getDesktopState, isDesktop } from "~/lib/desktop";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { toast } from "~/state/toast";

/** The title the hub gives a node when none is set. */
function defaultTitle(destination: string, distro: string): string {
  if (!distro) return destination;
  return destination ? `${destination} · WSL ${distro}` : `WSL ${distro}`;
}

type AddMode = "reverse" | "ssh";

/**
 * Adds a machine either by reverse enrollment (`molchuan-node join <url>`) or
 * over ssh / WSL, inside a dialog.
 */
export function AddNodeForm({ onDone }: { onDone: () => void }) {
  const [mode, setMode] = useState<AddMode>("reverse");
  const [hosts, setHosts] = useState<SshHost[]>([]);
  const [destination, setDestination] = useState("");
  const [distro, setDistro] = useState("");
  const [title, setTitle] = useState("");
  const [hubUrl, setHubUrl] = useState(() => window.location.origin);
  const [copied, setCopied] = useState(false);
  const [adding, run] = useAction();
  // Only a hub on Windows has WSL distributions of its own.
  const hubOnWindows = useAppStore((s) => Object.values(s.nodes).some((n) => n.node.entryHost && n.node.info?.os === "windows"));
  const target = destination.trim();
  const wsl = distro.trim();

  useEffect(() => {
    if (!isDesktop()) return;
    getDesktopState().then(
      (state) => {
        if (state.mode === "remote") {
          const active = state.hubs.find((h) => h.id === state.activeId);
          if (active?.currentOrigin) setHubUrl(active.currentOrigin.replace(/\/+$/, ""));
        }
      },
      () => {},
    );
  }, []);

  useEffect(() => {
    if (mode !== "ssh") return;
    const abort = new AbortController();
    hub.nodes.listSshHosts({}, { signal: abort.signal }).then(
      (res) => setHosts(res.hosts),
      (err) => {
        if (!abort.signal.aborted) toast("无法读取 ssh 配置", ConnectError.from(err).rawMessage, { tone: "error" });
      },
    );
    return () => abort.abort();
  }, [mode]);

  const add = async () => {
    const res = await run("无法添加机器", (signal) =>
      hub.nodes.addNode({ sshHost: target, wslDistro: wsl, title: title.trim() }, { signal }),
    );
    if (res) onDone();
  };

  const joinCommand = `molchuan-node join ${hubUrl}`;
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
        <DialogTitle>添加机器</DialogTitle>
        <DialogDescription>
          {mode === "reverse"
            ? "在目标机器上运行节点命令主动连接 Hub，无需在目标机器开启 SSH 或公网端口。"
            : "hub 用自己机器上的 ssh 连过去，第一次连接时自动安装节点程序。需要能免密登录（密钥或 ssh-agent）。Windows 机器上，节点直接运行在 Windows 上，或运行在它的某个 WSL 分发里；直接运行时上传要用 sshd 的 SFTP。"}
        </DialogDescription>
      </DialogHeader>
      <DialogPanel className="flex flex-col gap-3">
        <div className="grid grid-cols-2 gap-1 rounded-lg border border-border bg-muted/40 p-1 text-xs">
          <button
            type="button"
            className={cn(
              "cursor-pointer rounded-md px-2.5 py-1.5 font-medium transition-colors",
              mode === "reverse" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
            )}
            onClick={() => setMode("reverse")}
          >
            节点主动接入
          </button>
          <button
            type="button"
            className={cn(
              "cursor-pointer rounded-md px-2.5 py-1.5 font-medium transition-colors",
              mode === "ssh" ? "bg-background text-foreground shadow-xs" : "text-muted-foreground hover:text-foreground",
            )}
            onClick={() => setMode("ssh")}
          >
            通过 SSH 连接
          </button>
        </div>

        {mode === "reverse" ? (
          <div className="flex flex-col gap-3 text-sm">
            <label className="flex flex-col gap-1.5">
              <span className="text-muted-foreground text-xs">任一入口的对外地址（目标机器可访问的 HTTPS 地址）</span>
              <Input
                value={hubUrl}
                onChange={(e) => setHubUrl(e.target.value)}
                placeholder="https://hub.example.com"
                className="font-mono"
              />
            </label>
            <div className="flex flex-col gap-1.5">
              <span className="text-muted-foreground text-xs">1. 在目标机器上运行注册命令：</span>
              <div className="flex items-center gap-2 rounded-lg border border-border bg-muted/50 px-3 py-2">
                <code className="min-w-0 flex-1 overflow-x-auto font-mono text-xs">{joinCommand}</code>
                <Button size="icon-xs" variant="ghost" onClick={() => void copyJoin()} aria-label="复制注册命令">
                  {copied ? <CheckIcon className="size-3.5 text-success" /> : <CopyIcon className="size-3.5" />}
                </Button>
              </div>
              <span className="text-muted-foreground text-xs">
                默认只允许 https（loopback 地址例外）；局域网内使用明文 http 请加上{" "}
                <code className="font-mono">--allow-insecure-http</code>。
              </span>
            </div>
            <div className="flex flex-col gap-1 text-muted-foreground text-xs">
              <span>2. 将目标机器终端显示的 6 位验证码输入右上角审批卡片（或在安卓端输入 / Hub 命令行执行 <code className="font-mono text-foreground">molchuan approve &lt;6位码&gt;</code>）完成批准。</span>
              <span>
                3. 注册完成后，在目标机器运行 <code className="font-mono text-foreground">molchuan-node serve</code>{" "}
                保持在线，它会自动连上所有入口。
              </span>
              <span className="mt-1 text-[11px] text-muted-foreground/80">
                安全提示：批准一个节点，就等于信任它能通过跨节点委派编排其他节点。
              </span>
            </div>
          </div>
        ) : (
          <>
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
          </>
        )}
      </DialogPanel>
      <DialogFooter>
        {mode === "reverse" ? (
          <Button onClick={onDone}>关闭</Button>
        ) : (
          <>
            <Button variant="ghost" onClick={onDone}>
              取消
            </Button>
            <Button onClick={() => void add()} disabled={adding || (target === "" && !(hubOnWindows && wsl !== ""))}>
              {adding && <Spinner />}
              添加
            </Button>
          </>
        )}
      </DialogFooter>
    </>
  );
}
