import { useEffect, useState } from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";

import { pendingUpdate } from "~/components/NodeUpdate";
import {
  AlertDialog,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogPopup,
  AlertDialogTitle,
} from "~/components/ui/alert-dialog";
import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { Switch } from "~/components/ui/switch";
import {
  checkDesktopUpdate,
  desktopPlatform,
  desktopVersion,
  getDesktopState,
  getDesktopUpdate,
  isDesktop,
  relaunchDesktopUpdate,
  setDesktopUpdateSettings,
  type DesktopPlatform,
  type DesktopRelaunchAction,
  type DesktopUpdateState,
} from "~/lib/desktop";
import { formatBytes, formatRelativeTime } from "~/lib/format";
import { useAppStore } from "~/state/store";
import { attempt } from "~/state/toast";

import { SettingsRow, SettingsSection } from "./SettingsSection";

const PLATFORM_LABELS: Record<DesktopPlatform, string> = {
  macos: "macOS",
  windows: "Windows",
  linux: "Linux",
};

/** Which node program each machine runs, and the update the hub still owes it. */
export function AboutSettings() {
  const nodes = useAppStore((s) => s.nodes);
  const order = useAppStore((s) => s.nodeOrder);
  const desktop = isDesktop();
  return (
    <>
      {desktop && <DesktopAppSection />}
      <SettingsSection id="about" title="版本">
        {order.map((id) => {
          const { node } = nodes[id]!;
          const info = node.state === NodeState.ONLINE ? node.info! : undefined;
          const update = pendingUpdate(node);
          const baseDesc = info ? `节点 ${info.version} · 构建 ${info.build}` : "离线";
          return (
            <SettingsRow
              key={id}
              id={`about-${id}`}
              title={
                <>
                  {node.title}
                  {update && <Badge variant="warning">待更新</Badge>}
                </>
              }
              description={
                update ? (
                  <span className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
                    <span>{baseDesc}</span>
                    <span className="text-warning-foreground">{update}</span>
                  </span>
                ) : (
                  baseDesc
                )
              }
            />
          );
        })}
      </SettingsSection>
      <p className="px-3 text-muted-foreground text-xs sm:px-4">Web 界面的部分代码来自 t3code（MIT 许可）。</p>
    </>
  );
}

function DesktopAppSection() {
  const nodes = useAppStore((s) => s.nodes);
  const order = useAppStore((s) => s.nodeOrder);
  const desktopState = useAppStore((s) => s.desktopState);
  const [update, setUpdate] = useState<DesktopUpdateState | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [confirmTasks, setConfirmTasks] = useState<number | null>(null);

  useEffect(() => {
    let active = true;
    const refresh = () => {
      void getDesktopUpdate()
        .then((next) => {
          if (!active) return;
          setUpdate(next);
          setLoadError(null);
        })
        .catch((err) => {
          if (!active) return;
          setLoadError(err instanceof Error ? err.message : String(err));
        });
    };
    refresh();
    if (!desktopState) {
      void getDesktopState()
        .then((st) => {
          if (active) useAppStore.setState({ desktopState: st });
        })
        .catch(() => {});
    }
    const timer = window.setInterval(refresh, 3000);
    window.addEventListener("focus", refresh);
    return () => {
      active = false;
      window.clearInterval(timer);
      window.removeEventListener("focus", refresh);
    };
  }, [desktopState]);

  const platform = desktopPlatform();
  const appVer = update?.currentVersion || desktopVersion() || "";
  const entryNode = order
    .map((id) => nodes[id]!.node)
    .find((n) => n.entryHost && n.state === NodeState.ONLINE);
  const isStandalone = desktopState?.mode === "standalone";
  const activeHub = desktopState?.hubs.find((h) => h.id === desktopState.activeId);
  const hubVersion = isStandalone ? (entryNode?.info?.version ?? appVer) : entryNode?.info?.version;

  let versionDesc = `桌面端 ${appVer}`;
  if (isStandalone) {
    const hostSuffix = entryNode ? ` · ${entryNode.title}` : "";
    versionDesc += ` · 已连接 Hub ${hubVersion}（独立模式${hostSuffix}）`;
  } else if (hubVersion) {
    const hubSuffix = activeHub?.title ? `（${activeHub.title}）` : "";
    versionDesc += ` · 已连接 Hub ${hubVersion}${hubSuffix}`;
  } else if (activeHub?.title) {
    versionDesc += ` · 已连接 Hub（${activeHub.title}）`;
  }

  const handleCheck = async () => {
    setBusy(true);
    try {
      await attempt("检查更新失败", async () => {
        setUpdate(await checkDesktopUpdate());
        setLoadError(null);
      });
    } finally {
      setBusy(false);
    }
  };

  const handleSetting = async (patch: { automaticChecks?: boolean; automaticDownloads?: boolean }) => {
    setBusy(true);
    try {
      await attempt("保存更新设置失败", async () => {
        setUpdate(await setDesktopUpdateSettings(patch));
      });
    } finally {
      setBusy(false);
    }
  };

  const handleRelaunch = async (action: DesktopRelaunchAction) => {
    setConfirmTasks(null);
    setBusy(true);
    try {
      await attempt("重启更新失败", async () => {
        setUpdate(await relaunchDesktopUpdate(action));
      });
    } finally {
      setBusy(false);
    }
  };

  const onClickRelaunch = async () => {
    setBusy(true);
    try {
      const fresh = await getDesktopUpdate();
      setUpdate(fresh);
      if (isStandalone && (fresh.runningTasks ?? 0) > 0) {
        setConfirmTasks(fresh.runningTasks!);
        return;
      }
      await attempt("重启更新失败", async () => {
        setUpdate(await relaunchDesktopUpdate("now"));
      });
    } catch (err) {
      setLoadError(err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const unsupported = update?.status === "unsupported";
  const statusRow = renderUpdateStatus(update, loadError, appVer, busy, {
    onCheck: handleCheck,
    onRelaunchClick: onClickRelaunch,
    onRelaunchAction: handleRelaunch,
  });

  return (
    <>
      <SettingsSection id="about-desktop" title="桌面应用">
        <SettingsRow
          id="about-desktop-version"
          title={
            <>
              <span>Trizano 桌面端</span>
              {platform && <Badge variant="secondary">{PLATFORM_LABELS[platform]}</Badge>}
            </>
          }
          description={versionDesc}
        />
        <SettingsRow
          id="about-desktop-update"
          title={statusRow.title}
          description={statusRow.description}
          control={statusRow.control}
        />
        <SettingsRow
          id="about-desktop-auto-check"
          title="自动检查更新"
          description="每 24 小时在后台静默检查新版本，不打断当前会话"
          control={
            <Switch
              checked={update?.automaticChecks ?? false}
              disabled={!update || unsupported || busy}
              onCheckedChange={(checked) => void handleSetting({ automaticChecks: checked })}
            />
          }
        />
        <SettingsRow
          id="about-desktop-auto-download"
          title="自动下载并安装更新"
          description="发现新版本后后台下载并校验，下次启动 Trizano 时自动生效"
          control={
            <Switch
              checked={update?.automaticDownloads ?? false}
              disabled={!update || unsupported || busy}
              onCheckedChange={(checked) => void handleSetting({ automaticDownloads: checked })}
            />
          }
        />
      </SettingsSection>

      <AlertDialog open={confirmTasks !== null} onOpenChange={(open) => !open && setConfirmTasks(null)}>
        <AlertDialogPopup>
          <AlertDialogHeader>
            <AlertDialogTitle>重新启动以完成更新</AlertDialogTitle>
            <AlertDialogDescription>
              本机还有 {confirmTasks} 个任务在运行，它们会在后台继续，界面会短暂重连
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <Button variant="outline" onClick={() => setConfirmTasks(null)}>
              取消
            </Button>
            <Button variant="outline" onClick={() => void handleRelaunch("wait")}>
              等任务结束后重启
            </Button>
            <Button onClick={() => void handleRelaunch("now")}>仍要重启</Button>
          </AlertDialogFooter>
        </AlertDialogPopup>
      </AlertDialog>
    </>
  );
}

function renderUpdateStatus(
  update: DesktopUpdateState | null,
  loadError: string | null,
  appVer: string,
  busy: boolean,
  actions: {
    onCheck: () => void;
    onRelaunchClick: () => void;
    onRelaunchAction: (action: DesktopRelaunchAction) => void;
  },
) {
  if (loadError) {
    return {
      title: (
        <>
          <span>软件更新</span>
          <Badge variant="error">读取失败</Badge>
        </>
      ),
      description: (
        <div className="mt-1 rounded-md bg-destructive/8 px-2 py-1 font-mono text-[11px] text-destructive-foreground break-all dark:bg-destructive/16">
          {loadError}
        </div>
      ),
      control: (
        <Button size="sm" variant="outline" onClick={actions.onCheck} disabled={busy}>
          重试
        </Button>
      ),
    };
  }

  if (!update) {
    return {
      title: <span>软件更新</span>,
      description: "正在读取更新状态…",
      control: (
        <Button size="sm" variant="outline" disabled>
          检查更新
        </Button>
      ),
    };
  }

  const avail = update.availableVersion ?? "";
  switch (update.status) {
    case "unsupported":
      return {
        title: (
          <>
            <span>软件更新</span>
            <Badge variant="secondary">由系统包管理器更新</Badge>
          </>
        ),
        description: "当前安装位置不支持应用内自更新，请通过系统包管理器或安装包更新。",
        control: (
          <Button size="sm" variant="outline" disabled>
            检查更新
          </Button>
        ),
      };

    case "available":
      return {
        title: (
          <>
            <span>软件更新</span>
            <Badge variant="info">{avail} 可用</Badge>
          </>
        ),
        description: `当前 ${appVer} → 新版本 ${avail}，点击打开更新说明并安装`,
        control: (
          <Button size="sm" onClick={actions.onCheck} disabled={busy}>
            安装更新
          </Button>
        ),
      };

    case "downloading": {
      const pct = Math.max(0, Math.min(100, Math.round((update.progress ?? 0) * 100)));
      const sizeText =
        update.total && update.total > 0
          ? `（${formatBytes(update.downloaded ?? 0)} / ${formatBytes(update.total)}）`
          : "";
      return {
        title: (
          <>
            <span>软件更新</span>
            <Badge variant="info">下载中 {pct}%</Badge>
          </>
        ),
        description: (
          <div className="space-y-1.5">
            <div>
              正在下载 {avail}
              {sizeText}
            </div>
            <div className="h-1.5 w-full overflow-hidden rounded-full bg-muted">
              <div className="h-full rounded-full bg-info transition-[width]" style={{ width: `${pct}%` }} />
            </div>
          </div>
        ),
        control: (
          <Button size="sm" variant="outline" onClick={actions.onCheck} disabled={busy}>
            查看进度
          </Button>
        ),
      };
    }

    case "ready":
      if (update.pendingRestart) {
        return {
          title: (
            <>
              <span>软件更新</span>
              <Badge variant="warning">等待任务结束</Badge>
            </>
          ),
          description: `本机还有 ${update.runningTasks ?? 0} 个任务在运行，全部完成后自动重启更新到 ${avail}`,
          control: (
            <>
              <Button size="sm" variant="outline" onClick={() => actions.onRelaunchAction("cancel")} disabled={busy}>
                取消等待
              </Button>
              <Button size="sm" onClick={() => actions.onRelaunchAction("now")} disabled={busy}>
                仍要重启
              </Button>
            </>
          ),
        };
      }
      return {
        title: (
          <>
            <span>软件更新</span>
            <Badge variant="success">待重启</Badge>
          </>
        ),
        description: `Trizano ${avail} 已下载并校验通过，重启后生效`,
        control: (
          <Button size="sm" onClick={actions.onRelaunchClick} disabled={busy}>
            立即重新启动
          </Button>
        ),
      };

    case "error":
      return {
        title: (
          <>
            <span>软件更新</span>
            <Badge variant="error">检查失败</Badge>
          </>
        ),
        description: (
          <div className="mt-1 rounded-md bg-destructive/8 px-2 py-1 font-mono text-[11px] text-destructive-foreground break-all dark:bg-destructive/16">
            {update.error}
          </div>
        ),
        control: (
          <Button size="sm" variant="outline" onClick={actions.onCheck} disabled={busy}>
            重试
          </Button>
        ),
      };

    case "idle":
      return {
        title: (
          <>
            <span>软件更新</span>
            <Badge variant="success">已是最新</Badge>
          </>
        ),
        description: update.lastCheck
          ? `当前 ${appVer} 是最新版本 · 上次检查：${formatRelativeTime(new Date(update.lastCheck))}`
          : `当前 ${appVer} 是最新版本`,
        control: (
          <Button size="sm" variant="outline" onClick={actions.onCheck} disabled={busy}>
            检查更新
          </Button>
        ),
      };
  }
}
