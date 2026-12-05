import { CheckIcon, CopyIcon, ServerIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { ConnectError } from "@connectrpc/connect";
import { EnrollmentRole } from "@trizano/proto/hub/v1/enrollment";
import { NodeState, type NodeEnrollment, type SshHost } from "@trizano/proto/hub/v1/node";

import { suppressNodeEnrollment, unsuppressNodeEnrollment } from "~/components/PairingRequests";
import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogTitle } from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { ScrollArea } from "~/components/ui/scroll-area";
import { Spinner } from "~/components/ui/spinner";
import { useAction } from "~/hooks/useAction";
import { getDesktopState, isDesktop } from "~/lib/desktop";
import { cn } from "~/lib/utils";
import { hub } from "~/rpc/client";
import { nodeIdOf, useAppStore } from "~/state/store";
import { toast } from "~/state/toast";

const SETUP_SH_URL = "https://github.com/1molchuan/Trizano/releases/latest/download/setup.sh";
const SETUP_PS1_URL = "https://github.com/1molchuan/Trizano/releases/latest/download/setup.ps1";
const ONLINE_TIMEOUT_MS = 30_000;

/** The title the hub gives a node when none is set. */
function defaultTitle(destination: string, distro: string): string {
  if (!distro) return destination;
  return destination ? `${destination} · WSL ${distro}` : `WSL ${distro}`;
}

type AddMode = "reverse" | "ssh";
type TargetOS = "unix" | "win";

function buildSetupCommand(os: TargetOS, rawOrigin: string): string {
  const origin = rawOrigin.trim().replace(/\/+$/, "");
  if (os === "win") {
    return `$env:TRIZANO_HUB="${origin}"; irm ${SETUP_PS1_URL} | iex`;
  }
  return `curl -fsSL ${SETUP_SH_URL} | sh -s -- --role node --hub ${origin}`;
}

/**
 * Adds a machine either by reverse enrollment (setup script + inline approval)
 * or over ssh / WSL, inside a dialog.
 */
export function AddNodeForm({ onDone }: { onDone: () => void }) {
  const [mode, setMode] = useState<AddMode>("reverse");
  const [osTab, setOsTab] = useState<TargetOS>("unix");
  const [hosts, setHosts] = useState<SshHost[]>([]);
  const [destination, setDestination] = useState("");
  const [distro, setDistro] = useState("");
  const [title, setTitle] = useState("");
  const [hubUrl, setHubUrl] = useState(() => window.location.origin);
  const [copied, setCopied] = useState(false);
  const [waiting, setWaiting] = useState(false);
  const [code, setCode] = useState("");
  const [approved, setApproved] = useState<{ id: string; title: string } | null>(null);
  const [timedOut, setTimedOut] = useState(false);
  const [busy, run] = useAction();

  // Only a hub on Windows has WSL distributions of its own.
  const hubOnWindows = useAppStore((s) => Object.values(s.nodes).some((n) => n.node.entryHost && n.node.info?.os === "windows"));
  const nodeEnrollments = useAppStore((s) => s.nodeEnrollments);
  const liveNode = useAppStore((s) => (approved ? s.nodes[approved.id]?.node : undefined));
  const target = destination.trim();
  const wsl = distro.trim();

  const activeEnrollment =
    mode === "reverse" && !approved ? nodeEnrollments.findLast((e) => e.role === EnrollmentRole.NODE) : undefined;
  const isOnline = liveNode?.state === NodeState.ONLINE;

  // Hide the matching top-right floating card while this dialog renders it inline.
  useEffect(() => {
    const id = activeEnrollment?.enrollment;
    if (!id) return;
    suppressNodeEnrollment(id);
    return () => unsuppressNodeEnrollment(id);
  }, [activeEnrollment?.enrollment]);

  // Reset the 6-digit input when a different enrollment request arrives.
  useEffect(() => {
    setCode("");
  }, [activeEnrollment?.enrollment]);

  // Show troubleshooting hints if an approved node hasn't connected back within 30s.
  useEffect(() => {
    if (!approved || isOnline) {
      setTimedOut(false);
      return;
    }
    setTimedOut(false);
    const timer = setTimeout(() => setTimedOut(true), ONLINE_TIMEOUT_MS);
    return () => clearTimeout(timer);
  }, [approved, isOnline]);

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

  const setupCommand = buildSetupCommand(osTab, hubUrl);
  const copyCommand = async () => {
    try {
      await navigator.clipboard.writeText(setupCommand);
      setCopied(true);
      setWaiting(true);
      setTimeout(() => setCopied(false), 1800);
    } catch {
      toast("复制失败", "请手动复制下方命令", { tone: "error" });
    }
  };

  const decideEnrollment = async (e: NodeEnrollment, approve: boolean) => {
    const res = await run(approve ? "无法批准节点" : "无法拒绝节点", (signal) =>
      hub.nodes.decideNodeEnrollment({ enrollment: e.enrollment, approve, code: approve ? code : "" }, { signal }),
    );
    if (approve && res?.node) {
      setApproved({ id: nodeIdOf(res.node.name), title: res.node.title || e.title });
      setCode("");
    }
  };

  const resetReverse = () => {
    setApproved(null);
    setTimedOut(false);
    setWaiting(false);
    setCode("");
  };

  return (
    <>
      <DialogHeader>
        <DialogTitle>添加机器</DialogTitle>
        <DialogDescription>
          {mode === "reverse"
            ? approved
              ? isOnline
                ? "目标机器已完成注册与常驻服务启动，可以立即在其上新建会话。"
                : "节点已获得批准，正在等待目标机器建立反向连接。"
              : "在目标机器上运行一键命令主动连接 Hub，无需在目标机器开启 SSH 或公网端口。"
            : "hub 用自己机器上的 ssh 连过去，第一次连接时自动安装节点程序。需要能免密登录（密钥或 ssh-agent）。Windows 机器上，节点直接运行在 Windows 上，或运行在它的某个 WSL 分发里；直接运行时上传要用 sshd 的 SFTP。"}
        </DialogDescription>
      </DialogHeader>
      <DialogPanel className="flex flex-col gap-3">
        {!approved && (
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
        )}

        {mode === "reverse" ? (
          approved ? (
            <div className="flex flex-col gap-3 text-sm">
              <div className="flex items-center gap-1.5 text-muted-foreground text-xs">
                <span className="font-medium text-success-foreground">1. 运行命令 ✓</span>
                <span className="opacity-45">›</span>
                <span className="font-medium text-success-foreground">2. 核对并批准 ✓</span>
                <span className="opacity-45">›</span>
                <span className={cn("font-medium", isOnline ? "text-success-foreground" : "text-warning-foreground")}>
                  {isOnline ? "3. 节点连回 ✓" : timedOut ? "3. 等待连回（30s+）" : "3. 等待连回…"}
                </span>
              </div>

              {isOnline ? (
                <div className="flex flex-col gap-2 rounded-xl border border-success/50 bg-success/10 p-3.5">
                  <div className="font-semibold text-sm text-success-foreground">已上线 ✓</div>
                  <p className="text-muted-foreground text-xs">
                    「{liveNode?.title || approved.title}」已注册常驻服务并连回 Hub，以后开机自动保持在线。
                  </p>
                  <div className="flex items-center gap-2 rounded-lg border border-border bg-card px-2.5 py-2 text-xs">
                    <span className="size-2 shrink-0 rounded-full bg-success" />
                    <span className="font-medium">{liveNode?.title || approved.title}</span>
                    {liveNode?.info && (
                      <span className="font-mono text-muted-foreground">
                        {liveNode.info.os}/{liveNode.info.arch} · {liveNode.info.version}
                      </span>
                    )}
                    <span className="ms-auto text-success-foreground">在线</span>
                  </div>
                </div>
              ) : timedOut ? (
                <>
                  <div className="flex flex-col gap-2 rounded-xl border border-warning/50 bg-warning/10 p-3.5">
                    <div className="font-semibold text-xs text-warning-foreground">
                      已批准「{approved.title}」，但 30 秒内尚未上线
                    </div>
                    <ol className="list-decimal space-y-1.5 pl-4 text-muted-foreground text-xs leading-relaxed">
                      <li>
                        检查目标机器上的节点服务是否运行：Linux 执行{" "}
                        <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px] text-foreground">
                          systemctl --user status trizano-h3
                        </code>
                        ，Windows 查看计划任务{" "}
                        <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px] text-foreground">\Trizano\trizano-h3</code>。
                      </li>
                      <li>
                        确认目标机器能直连{" "}
                        <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px] text-foreground">
                          {hubUrl.trim().replace(/\/+$/, "")}
                        </code>
                        ，没有被代理拦截或 TLS 证书错误。
                      </li>
                      <li>
                        查看目标机器最近日志定位原因：{" "}
                        <code className="rounded bg-muted px-1 py-0.5 font-mono text-[11px] text-foreground">trizano-h3 logs</code>。
                      </li>
                    </ol>
                  </div>
                  <div className="flex items-center gap-2 text-muted-foreground text-xs">
                    <Spinner className="size-3" />
                    <span>仍在后台等待「{approved.title}」上线，连回后会自动出现在侧栏机器列表</span>
                  </div>
                </>
              ) : (
                <div className="flex items-center gap-2 rounded-lg bg-info/10 px-3 py-2.5 text-info-foreground text-xs">
                  <Spinner className="size-3.5" />
                  <span>已批准「{approved.title}」，正在等待目标机器连回 Hub…</span>
                </div>
              )}
            </div>
          ) : (
            <div className="flex flex-col gap-3 text-sm">
              {!activeEnrollment && (
                <label className="flex flex-col gap-1.5">
                  <span className="text-muted-foreground text-xs">入口对外地址（目标机器可访问的 HTTPS 地址）</span>
                  <Input
                    value={hubUrl}
                    onChange={(e) => setHubUrl(e.target.value)}
                    placeholder="https://hub.example.com"
                    className="font-mono"
                  />
                </label>
              )}

              <div className="flex flex-col gap-1.5">
                {!activeEnrollment && <span className="text-muted-foreground text-xs">1. 在目标机器终端运行以下命令：</span>}
                <div className="overflow-hidden rounded-lg border border-border bg-muted/40">
                  <div className="flex items-center justify-between gap-2 border-border border-b bg-muted/60 px-2 py-1.5">
                    <div className="inline-flex gap-1">
                      <button
                        type="button"
                        onClick={() => setOsTab("unix")}
                        className={cn(
                          "cursor-pointer rounded px-2 py-0.5 text-[11px] transition-colors",
                          osTab === "unix"
                            ? "bg-background font-medium text-foreground shadow-2xs"
                            : "text-muted-foreground hover:text-foreground",
                        )}
                      >
                        Linux / macOS
                      </button>
                      <button
                        type="button"
                        onClick={() => setOsTab("win")}
                        className={cn(
                          "cursor-pointer rounded px-2 py-0.5 text-[11px] transition-colors",
                          osTab === "win"
                            ? "bg-background font-medium text-foreground shadow-2xs"
                            : "text-muted-foreground hover:text-foreground",
                        )}
                      >
                        Windows
                      </button>
                    </div>
                    <Button size="xs" variant="ghost" onClick={() => void copyCommand()}>
                      {copied ? <CheckIcon className="size-3 text-success" /> : <CopyIcon className="size-3" />}
                      {copied ? "已复制" : "复制命令"}
                    </Button>
                  </div>
                  <code className="block break-all px-3 py-2 font-mono text-xs leading-relaxed">{setupCommand}</code>
                </div>
              </div>

              {activeEnrollment ? (
                <InlineEnrollmentCard
                  enrollment={activeEnrollment}
                  code={code}
                  onCodeChange={setCode}
                  busy={busy}
                  onDecide={(approve) => void decideEnrollment(activeEnrollment, approve)}
                />
              ) : waiting ? (
                <div className="flex items-center gap-2 rounded-lg bg-info/10 px-3 py-2 text-info-foreground text-xs">
                  <Spinner className="size-3" />
                  <span>等待目标机器连接…</span>
                  <span className="ms-auto text-[11px] opacity-80">收到请求将在此处直接展开审批</span>
                </div>
              ) : null}

              {!activeEnrollment && (
                <span className="text-[11px] text-muted-foreground/80">
                  安全提示：批准一个节点，就等于信任它能通过跨节点委派编排其他节点。
                </span>
              )}
            </div>
          )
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
                {hubOnWindows
                  ? "ssh 目标（配置里的别名，或 user@host；添加 hub 这台机器的 WSL 分发时留空）"
                  : "ssh 目标（配置里的别名，或 user@host）"}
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
          approved && isOnline ? (
            <>
              <Button variant="ghost" onClick={resetReverse}>
                继续添加
              </Button>
              <Button onClick={onDone}>完成</Button>
            </>
          ) : (
            <Button onClick={onDone}>关闭</Button>
          )
        ) : (
          <>
            <Button variant="ghost" onClick={onDone}>
              取消
            </Button>
            <Button onClick={() => void add()} disabled={busy || (target === "" && !(hubOnWindows && wsl !== ""))}>
              {busy && <Spinner />}
              添加
            </Button>
          </>
        )}
      </DialogFooter>
    </>
  );
}

function InlineEnrollmentCard({
  enrollment: e,
  code,
  onCodeChange,
  busy,
  onDecide,
}: {
  enrollment: NodeEnrollment;
  code: string;
  onCodeChange: (v: string) => void;
  busy: boolean;
  onDecide: (approve: boolean) => void;
}) {
  const canApprove = e.proven && code.length === 6;
  const meta = e.metadata;
  const hostLine = [
    meta?.user && meta?.hostname ? `${meta.user}@${meta.hostname}` : meta?.hostname || meta?.user,
    meta?.os && meta?.arch ? `${meta.os}/${meta.arch}` : meta?.os || meta?.arch,
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <div className="flex flex-col gap-2 rounded-xl border border-primary/40 bg-card p-3">
      <div className="flex items-center gap-1.5">
        <Badge variant="secondary">节点</Badge>
        <span className="truncate font-medium text-sm">「{e.title}」请求接入</span>
        <span className="ms-auto text-warning-foreground text-xs">{e.proven ? "待批准" : "等待验证…"}</span>
      </div>
      {hostLine && <p className="font-mono text-muted-foreground text-xs">{hostLine}</p>}
      <p className="break-words text-muted-foreground text-xs">
        来自 {e.remoteAddr || "未知地址"}
        {e.keyFingerprint ? ` · ${e.keyFingerprint}` : ""}
      </p>
      <Input
        value={code}
        onChange={(ev) => onCodeChange(ev.target.value.replace(/\D/g, "").slice(0, 6))}
        onKeyDown={(ev) => {
          if (ev.key === "Enter" && canApprove && !busy) onDecide(true);
        }}
        inputMode="numeric"
        autoComplete="one-time-code"
        maxLength={6}
        placeholder="输入节点终端 6 位验证码"
        aria-label="节点 6 位验证码"
        className="h-9 font-mono font-semibold tracking-[0.25em] placeholder:font-normal placeholder:tracking-normal"
        disabled={busy || !e.proven}
      />
      <p className="text-[11px] text-muted-foreground/80">批准后，该节点可经跨节点委派编排其他节点。</p>
      <div className="flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={() => onDecide(false)} disabled={busy}>
          拒绝
        </Button>
        <Button size="sm" onClick={() => onDecide(true)} disabled={busy || !canApprove}>
          {e.proven ? "允许接入" : "等待节点验证…"}
        </Button>
      </div>
    </div>
  );
}
