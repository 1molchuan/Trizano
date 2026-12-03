import { GlobeIcon, ServerIcon, SquareIcon } from "lucide-react";
import { useMemo, useState } from "react";

import type { ListeningPort } from "@molchuan/proto/node/v1/port";

import { PaneEmpty } from "~/components/panes/PaneEmpty";
import { PaneFrame } from "~/components/panes/PaneFrame";
import type { PaneProps } from "~/components/panes/registry";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { Spinner } from "~/components/ui/spinner";
import { nodeApi } from "~/rpc/client";
import { panes } from "~/state/panes";
import { useNode } from "~/state/store";
import { attempt, toast } from "~/state/toast";

import { portSecondaryLabel, sortListeningPorts, useListeningPorts } from "./usePorts";

const EMPTY_WS: Record<string, { title: string }> = {};

export function ServicesPane({ scope, nodeId, workspace }: PaneProps) {
  const { ports, loading, error } = useListeningPorts(nodeId);
  const workspaces = useNode(nodeId)?.workspaces ?? EMPTY_WS;
  const sorted = useMemo(() => sortListeningPorts(ports, workspace.name), [ports, workspace.name]);
  const [busyKey, setBusyKey] = useState<string | null>(null);

  const openInBrowser = async (p: ListeningPort) => {
    const key = `open:${p.port}:${p.pid}`;
    setBusyKey(key);
    try {
      const res = await attempt("无法打开浏览器标签", () =>
        nodeApi(nodeId).browser.createTab({
          workspace: p.workspace || workspace.name,
          url: `http://127.0.0.1:${p.port}/`,
        }),
      );
      if (res?.tab) {
        panes.openBrowserTab(scope, nodeId, res.tab.name);
      }
    } finally {
      setBusyKey(null);
    }
  };

  const stopPort = async (p: ListeningPort) => {
    const label = p.name && p.name !== `:${p.port}` ? `${p.name} (:${p.port})` : `:${p.port}`;
    const ok = await confirm({
      title: `停止 ${label}？`,
      description: `将向进程 ${p.process || p.pid}（PID ${p.pid}）发送停止信号。`,
      action: "停止",
      destructive: true,
    });
    if (!ok) return;
    const key = `kill:${p.port}:${p.pid}`;
    setBusyKey(key);
    try {
      const res = await attempt("无法停止服务", () => nodeApi(nodeId).ports.killPort({ pid: p.pid }));
      if (res) {
        toast("已发送停止信号", `${label}（PID ${p.pid}）`, { tone: "info", duration: 2200 });
      }
    } finally {
      setBusyKey(null);
    }
  };

  return (
    <PaneFrame scope={scope} kind="services">
      {error ? (
        <PaneEmpty icon={ServerIcon}>{error}</PaneEmpty>
      ) : loading ? (
        <div className="flex flex-1 items-center justify-center">
          <Spinner />
        </div>
      ) : sorted.length === 0 ? (
        <PaneEmpty icon={ServerIcon}>当前节点没有正在监听的开发服务器</PaneEmpty>
      ) : (
        <ul aria-label="开发服务器列表" className="pane-scroll flex min-h-0 flex-1 flex-col divide-y divide-divider overflow-y-auto p-2">
          {sorted.map((p) => {
            const secondary = portSecondaryLabel(p, workspaces);
            const showPortSuffix = p.name !== `:${p.port}`;
            const isMine = p.workspace === workspace.name;
            const opening = busyKey === `open:${p.port}:${p.pid}`;
            const killing = busyKey === `kill:${p.port}:${p.pid}`;
            return (
              <li
                key={`${p.port}-${p.pid}`}
                className="flex items-center gap-2 rounded-lg px-2.5 py-2 hover:bg-accent/50"
              >
                <div className="min-w-0 flex-1">
                  <div className="flex items-baseline gap-1.5">
                    <span className="truncate font-medium text-[13px] text-foreground">{p.name}</span>
                    {showPortSuffix && (
                      <span className="shrink-0 font-mono text-muted-foreground text-xs tabular-nums">:{p.port}</span>
                    )}
                    {isMine && (
                      <span className="shrink-0 rounded bg-primary/12 px-1.5 py-0.5 font-medium text-[10px] text-primary">
                        当前工作区
                      </span>
                    )}
                  </div>
                  <div className="mt-0.5 flex items-center gap-2 text-[11px] text-muted-foreground">
                    <span className="truncate font-mono">{p.process || `PID ${p.pid}`}</span>
                    {secondary && <span className="ms-auto shrink-0 truncate">{secondary}</span>}
                  </div>
                </div>
                <div className="flex shrink-0 items-center gap-1">
                  <Button
                    type="button"
                    variant="outline"
                    size="xs"
                    disabled={opening || killing}
                    onClick={() => void openInBrowser(p)}
                    className="gap-1"
                  >
                    {opening ? <Spinner className="size-3" /> : <GlobeIcon className="size-3" />}
                    打开
                  </Button>
                  <Button
                    type="button"
                    variant="ghost"
                    size="xs"
                    disabled={opening || killing}
                    onClick={() => void stopPort(p)}
                    className="gap-1 text-destructive hover:bg-destructive/10 hover:text-destructive"
                  >
                    {killing ? <Spinner className="size-3" /> : <SquareIcon className="size-3" />}
                    停止
                  </Button>
                </div>
              </li>
            );
          })}
        </ul>
      )}
    </PaneFrame>
  );
}
