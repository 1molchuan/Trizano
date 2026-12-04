import { timestampMs } from "@bufbuild/protobuf/wkt";
import { useNavigate } from "@tanstack/react-router";
import { DownloadIcon, ExternalLinkIcon, RefreshCwIcon, TerminalSquareIcon } from "lucide-react";
import { useCallback, useEffect, useState } from "react";

import type { NativeSession } from "@molchuan/proto/node/v1/session";

import { AgentIcon } from "~/components/AgentIcon";
import { Button } from "~/components/ui/button";
import { Dialog, DialogDescription, DialogFooter, DialogHeader, DialogPanel, DialogPopup, DialogTitle } from "~/components/ui/dialog";
import { Spinner } from "~/components/ui/spinner";
import { formatBytes } from "~/lib/format";
import { cn } from "~/lib/utils";
import { nodeApi } from "~/rpc/client";
import { sessionIdOf, useNode } from "~/state/store";
import { loadTimeline, putSession } from "~/state/sync";
import { attempt, toast } from "~/state/toast";

function relativeTime(ms: number): string {
  const mins = Math.floor((Date.now() - ms) / 60_000);
  if (mins < 1) return "刚刚";
  if (mins < 60) return `${mins} 分钟前`;
  const hrs = Math.floor(mins / 60);
  if (hrs < 24) return `${hrs} 小时前`;
  return `${Math.floor(hrs / 24)} 天前`;
}

export function ImportNativeDialog({
  open,
  onOpenChange,
  nodeId,
  workspaceName,
  workspaceTitle,
  onOpened,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  nodeId: string;
  workspaceName: string;
  workspaceTitle: string;
  onOpened?: (nodeId: string, sessionName: string) => void;
}) {
  const navigate = useNavigate();
  const openSession = (sessionName: string) => {
    if (onOpened) onOpened(nodeId, sessionName);
    else void navigate({ to: "/s/$node/$session", params: { node: nodeId, session: sessionIdOf(sessionName) } });
  };
  const agents = useNode(nodeId)?.agents;
  const [list, setList] = useState<NativeSession[]>([]);
  const [loading, setLoading] = useState(false);
  const [busyId, setBusyId] = useState<string>();

  const scan = useCallback(async () => {
    setLoading(true);
    const res = await attempt("扫描原生会话失败", () =>
      nodeApi(nodeId).sessions.discoverNativeSessions({ workspace: workspaceName }),
    );
    setLoading(false);
    if (res) setList(res.sessions);
  }, [nodeId, workspaceName]);

  useEffect(() => {
    if (open) void scan();
  }, [open, scan]);

  const doImport = async (ns: NativeSession, refresh = false) => {
    const key = `${ns.agent}:${ns.nativeId}`;
    setBusyId(key);
    const res = await attempt(refresh ? "刷新同步失败" : "导入会话失败", () =>
      nodeApi(nodeId).sessions.importNativeSession({
        workspace: workspaceName,
        agent: ns.agent,
        nativeId: ns.nativeId,
        refresh,
      }),
    );
    setBusyId(undefined);
    if (!res?.session) return;
    putSession(nodeId, res.session);
    if (refresh) {
      void loadTimeline(nodeId, res.session.name);
      toast("已同步原生会话", `新增 ${res.importedItems} 条记录`, { tone: "success", duration: 2500 });
    } else {
      toast("已导入原生会话", `共载入 ${res.importedItems} 条记录，可直接继续对话`, { tone: "success", duration: 3000 });
    }
    onOpenChange(false);
    openSession(res.session.name);
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogPopup className="max-w-xl">
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <TerminalSquareIcon className="size-4 text-clay" />
            发现并导入本机 CLI 会话
          </DialogTitle>
          <DialogDescription>
            扫描工作区「{workspaceTitle}」的原生会话：Claude Code 与 Codex 只读本地记录，OpenCode、Antigravity 等 ACP 智能体由它们自己列出。导入后可直接续聊。
          </DialogDescription>
        </DialogHeader>
        <DialogPanel className="flex flex-col gap-3">
          <div className="flex items-center justify-between text-xs text-muted-foreground">
            <span>共发现 {list.length} 个本机原生会话</span>
            <Button variant="ghost" size="xs" disabled={loading} onClick={() => void scan()}>
              <RefreshCwIcon className={cn("size-3.5", loading && "animate-spin")} />
              重新扫描
            </Button>
          </div>
          {loading && list.length === 0 ? (
            <div className="flex h-36 items-center justify-center">
              <Spinner />
            </div>
          ) : list.length === 0 ? (
            <div className="rounded-xl border border-border bg-muted/35 px-4 py-8 text-center text-muted-foreground text-xs">
              未在该工作区找到智能体的原生会话。
            </div>
          ) : (
            <ul className="flex max-h-80 flex-col gap-2 overflow-y-auto pe-0.5">
              {list.map((ns) => {
                const key = `${ns.agent}:${ns.nativeId}`;
                const busy = busyId === key;
                const updatedMs = ns.updateTime ? timestampMs(ns.updateTime) : 0;
                return (
                  <li
                    key={key}
                    className="flex flex-col gap-2 rounded-xl border border-border bg-card p-3 sm:flex-row sm:items-center"
                  >
                    <div className="flex min-w-0 flex-1 items-start gap-2.5">
                      <AgentIcon agent={ns.agent} className="mt-0.5 size-4 shrink-0" />
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          <span className="truncate font-medium text-foreground text-sm">{ns.title || ns.nativeId}</span>
                          {ns.activeWrite && (
                            <span className="rounded-full bg-warning-surface px-1.5 py-0.5 text-[10px] font-medium text-warning-foreground">
                              正在写入
                            </span>
                          )}
                          {ns.alreadyImported && (
                            <span className="rounded-full bg-accent px-1.5 py-0.5 text-[10px] text-muted-foreground">
                              已导入
                            </span>
                          )}
                        </div>
                        <div className="mt-0.5 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-muted-foreground tabular-nums">
                          <span>{agents?.find((a) => a.id === ns.agent)?.title ?? ns.agent}</span>
                          {ns.turnCount > 0 && <span>· {ns.turnCount} 轮</span>}
                          {ns.sizeBytes > 0n && <span>· {formatBytes(Number(ns.sizeBytes))}</span>}
                          {updatedMs > 0 && <span>· {relativeTime(updatedMs)}</span>}
                        </div>
                      </div>
                    </div>
                    <div className="flex shrink-0 items-center justify-end gap-1.5">
                      {ns.alreadyImported && ns.importedSession ? (
                        <>
                          <Button
                            variant="outline"
                            size="xs"
                            disabled={busy}
                            onClick={() => void doImport(ns, true)}
                          >
                            <RefreshCwIcon className={cn("size-3", busy && "animate-spin")} />
                            同步最新
                          </Button>
                          <Button
                            size="xs"
                            onClick={() => {
                              onOpenChange(false);
                              openSession(ns.importedSession);
                            }}
                          >
                            <ExternalLinkIcon className="size-3" />
                            打开
                          </Button>
                        </>
                      ) : (
                        <Button size="xs" disabled={busy} onClick={() => void doImport(ns, false)}>
                          <DownloadIcon className="size-3" />
                          {busy ? "导入中…" : "导入并接管"}
                        </Button>
                      )}
                    </div>
                  </li>
                );
              })}
            </ul>
          )}
        </DialogPanel>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            关闭
          </Button>
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  );
}
