import { CheckIcon, CopyIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { NodeState } from "@trizano/proto/hub/v1/node";

import { Markdown } from "~/components/Markdown";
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
import { confirm } from "~/components/ui/confirm";
import { Switch } from "~/components/ui/switch";
import { useCopyToClipboard } from "~/hooks/useCopyToClipboard";
import {
  checkDesktopUpdate,
  desktopOpenExternal,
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
import { MANUAL_UPGRADE_COMMAND, deriveHubUpdate } from "~/lib/hubUpdate";
import { cn } from "~/lib/utils";
import { visibleInterval } from "~/lib/visibility";
import { useAppStore } from "~/state/store";
import { checkHubUpdate, upgradeHub } from "~/state/sync";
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
      <HubSection />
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
  const hubUpdate = useAppStore((s) => s.hubUpdate);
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
    if (!desktopState) {
      void getDesktopState()
        .then((st) => {
          if (active) useAppStore.setState({ desktopState: st });
        })
        .catch(() => {});
    }
    const stop = visibleInterval(refresh, 3000, { immediate: true });
    window.addEventListener("focus", refresh);
    return () => {
      active = false;
      stop();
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
  const hubVersion = hubUpdate?.currentVersion || (isStandalone ? (entryNode?.info?.version ?? appVer) : entryNode?.info?.version);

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

function HubSection() {
  const hubUpdate = useAppStore((s) => s.hubUpdate);
  const hubTooOld = useAppStore((s) => s.hubTooOld);
  const stream = useAppStore((s) => s.stream);
  const upgradingTo = useAppStore((s) => s.upgradingTo);
  const desktopState = useAppStore((s) => s.desktopState);
  const nodes = useAppStore((s) => s.nodes);
  const order = useAppStore((s) => s.nodeOrder);
  const [busy, setBusy] = useState(false);

  const desktop = isDesktop();
  const desktopVer = desktopVersion();
  const derived = deriveHubUpdate({
    hubUpdate,
    hubTooOld,
    stream,
    upgradingTo,
    desktopVersion: desktopVer,
    desktopMode: desktopState?.mode,
  });

  if (derived.state === "hidden" || derived.state === "loading") return null;

  const entryNode = order.map((id) => nodes[id]!.node).find((n) => n.entryHost);
  const activeHub = desktopState?.hubs.find((h) => h.id === desktopState.activeId);
  const hostTitle = entryNode?.title || activeHub?.currentTitle || activeHub?.title || "";
  const platform = entryNode?.info ? `${entryNode.info.os}/${entryNode.info.arch}` : "";
  const metaBadge = [hostTitle, platform].filter(Boolean).join(" · ");
  const currentVer = hubUpdate?.currentVersion || entryNode?.info?.version || "";
  const hubOrigin = desktop ? activeHub?.currentOrigin || activeHub?.url || "" : window.location.origin;
  const infoDesc = [currentVer ? `当前版本 ${currentVer}` : "", hubOrigin].filter(Boolean).join(" · ");

  const handleCheck = async () => {
    setBusy(true);
    try {
      await attempt("检查 Hub 更新失败", checkHubUpdate);
    } finally {
      setBusy(false);
    }
  };

  const handleUpgrade = async (version: string, askConfirm: boolean) => {
    if (askConfirm) {
      const ok = await confirm({
        title: `把 Hub 升级到 ${version}？`,
        description:
          "Hub 会下载新版、校验后自动重启，所有设备会断开几秒再自动重连。正在运行的智能体任务不受影响；各机器的节点会在任务结束后自动换成新版。",
        action: "升级",
      });
      if (!ok) return;
    }
    setBusy(true);
    try {
      await attempt("启动 Hub 升级失败", () => upgradeHub(version));
    } finally {
      setBusy(false);
    }
  };

  const statusRow = renderHubStatus(derived, hubUpdate, desktopVer, busy, {
    onCheck: () => void handleCheck(),
    onUpgrade: (v, ask) => void handleUpgrade(v, ask),
  });

  return (
    <SettingsSection id="about-hub" title="Hub">
      <SettingsRow
        id="about-hub-info"
        title={
          <>
            <span>Hub</span>
            {metaBadge && <Badge variant="secondary">{metaBadge}</Badge>}
          </>
        }
        description={infoDesc}
      />
      <SettingsRow
        id="about-hub-update"
        title={statusRow.title}
        description={statusRow.description}
        control={statusRow.control}
      >
        {statusRow.children}
      </SettingsRow>
    </SettingsSection>
  );
}

function ErrorBox({ text }: { text: string }) {
  return (
    <div className="mt-1.5 rounded-md bg-destructive/8 px-2 py-1 font-mono text-[11px] text-destructive-foreground break-all dark:bg-destructive/16">
      {text}
    </div>
  );
}

function ManualUpgradeCommand() {
  const { copyToClipboard, isCopied } = useCopyToClipboard();
  return (
    <div className="mt-2 flex items-center gap-2 rounded-lg border border-border bg-background px-2.5 py-1.5 font-mono text-[11.5px]">
      <code className="min-w-0 flex-1 truncate text-foreground">{MANUAL_UPGRADE_COMMAND}</code>
      <Button size="xs" variant="outline" onClick={() => copyToClipboard(MANUAL_UPGRADE_COMMAND)}>
        {isCopied ? <CheckIcon className="size-3" /> : <CopyIcon className="size-3" />}
        {isCopied ? "已复制" : "复制"}
      </Button>
    </div>
  );
}

function renderHubStatus(
  derived: ReturnType<typeof deriveHubUpdate>,
  update: NonNullable<ReturnType<typeof useAppStore.getState>["hubUpdate"]> | null,
  desktopVer: string | null,
  busy: boolean,
  actions: {
    onCheck: () => void;
    onUpgrade: (version: string, askConfirm: boolean) => void;
  },
) {
  switch (derived.state) {
    case "restarting":
      return {
        title: (
          <>
            <span>Hub 正在重启</span>
            <Badge variant="warning">重新连接中…</Badge>
          </>
        ),
        description: `新版已装好，连上后这里会显示「Hub 已升级到 ${derived.targetVersion}」。各机器的节点会在当前任务结束后自动升级。`,
      };

    case "upgrading": {
      const u = update!;
      const progressText =
        u.totalBytes > 0n
          ? `${formatBytes(u.downloadedBytes)} / ${formatBytes(u.totalBytes)} · `
          : "正在准备下载… ";
      return {
        title: (
          <>
            <span>正在升级到 {derived.targetVersion}</span>
            <Badge variant="info">下载中</Badge>
          </>
        ),
        children: (
          <div className="mt-2 flex flex-col gap-1.5">
            <div className="h-1.5 w-full overflow-hidden rounded-full bg-accent-selected">
              <div
                className={cn(
                  "h-full rounded-full bg-info transition-[width] duration-200",
                  derived.percent === null && "w-1/3 animate-pulse",
                )}
                style={derived.percent !== null ? { width: `${derived.percent}%` } : undefined}
              />
            </div>
            <div className="text-muted-foreground text-xs">
              {progressText}下载完会校验 SHA256SUMS，然后 Hub 自动重启，各设备断开几秒后自动重连。正在运行的智能体任务不受影响。
            </div>
          </div>
        ),
      };
    }

    case "old":
      return {
        title: (
          <>
            <span>Hub 更新</span>
            <Badge variant="warning">Hub 版本过旧</Badge>
          </>
        ),
        description: "这台 Hub 还不支持在线升级，项目知识等新功能也用不了。请在 Hub 所在的机器上运行一次（之后就能在这里一键升级）：",
        children: <ManualUpgradeCommand />,
      };

    case "failed": {
      const u = update!;
      return {
        title: (
          <>
            <span>Hub 更新</span>
            <Badge variant="error">升级失败</Badge>
          </>
        ),
        description: (
          <>
            <ErrorBox text={u.upgradeError} />
            <div className="mt-1.5">Hub 还在运行 {u.currentVersion}，没有被改动。</div>
          </>
        ),
        control: u.availableVersion ? (
          <Button size="sm" onClick={() => actions.onUpgrade(u.availableVersion, false)} disabled={busy}>
            重试
          </Button>
        ) : undefined,
      };
    }

    case "unsupported": {
      const u = update!;
      const reason = u.unsupportedReason.replace(/。$/, "");
      return {
        title: (
          <>
            <span>Hub 更新</span>
            {u.availableVersion && <Badge variant="info">有新版本 {u.availableVersion}</Badge>}
            <Badge variant="warning">需要手动升级</Badge>
          </>
        ),
        description: `${reason}。请在 Hub 所在的机器上运行：`,
        children: <ManualUpgradeCommand />,
      };
    }

    case "available": {
      const u = update!;
      const checked = u.checkedAt > 0n ? ` · 上次检查：${formatRelativeTime(new Date(Number(u.checkedAt)))}` : "";
      return {
        title: (
          <>
            <span>Hub 更新</span>
            <Badge variant="info">有新版本 {u.availableVersion}</Badge>
            {derived.olderThanDesktop && <Badge variant="warning">比桌面端旧</Badge>}
          </>
        ),
        description: (
          <>
            <span>
              {u.currentVersion} → {u.availableVersion}
              {checked}
              {u.releaseUrl && (
                <>
                  {" · "}
                  <a
                    href={u.releaseUrl}
                    target="_blank"
                    rel="noopener noreferrer"
                    onClick={(e) => {
                      if (isDesktop()) {
                        e.preventDefault();
                        void desktopOpenExternal(u.releaseUrl);
                      }
                    }}
                    className="underline underline-offset-2 hover:text-foreground"
                  >
                    在 GitHub 查看
                  </a>
                </>
              )}
            </span>
            {u.checkError && <ErrorBox text={u.checkError} />}
          </>
        ),
        control: (
          <>
            <Button size="sm" variant="outline" onClick={actions.onCheck} disabled={busy}>
              检查更新
            </Button>
            <Button size="sm" onClick={() => actions.onUpgrade(u.availableVersion, true)} disabled={busy}>
              升级 Hub
            </Button>
          </>
        ),
        children: u.notes ? (
          <details open className="mt-3 rounded-lg border border-border/70 bg-background px-3 py-2 text-xs leading-relaxed">
            <summary className="cursor-pointer select-none font-medium text-foreground">更新说明</summary>
            <div className="mt-2">
              <Markdown text={u.notes} className="text-xs" />
            </div>
          </details>
        ) : undefined,
      };
    }

    case "skew": {
      const u = update!;
      return {
        title: (
          <>
            <span>Hub 更新</span>
            <Badge variant="warning">比桌面端旧</Badge>
          </>
        ),
        description: (
          <>
            <span>
              桌面端是 {desktopVer}，Hub 还是 {u.currentVersion}，部分新功能要升级 Hub 后才能用。Hub 还没查到新版本时，点「检查更新」。
            </span>
            {u.checkError && <ErrorBox text={u.checkError} />}
          </>
        ),
        control: (
          <Button size="sm" variant="outline" onClick={actions.onCheck} disabled={busy}>
            检查更新
          </Button>
        ),
      };
    }

    case "latest":
    default: {
      const u = update!;
      const checked = u.checkedAt > 0n ? `上次检查：${formatRelativeTime(new Date(Number(u.checkedAt)))}` : "尚未检查";
      return {
        title: (
          <>
            <span>Hub 更新</span>
            {u.checkError ? <Badge variant="error">检查失败</Badge> : <Badge variant="success">已是最新</Badge>}
          </>
        ),
        description: (
          <>
            <span>每 6 小时检查一次 · {checked}</span>
            {u.checkError && <ErrorBox text={u.checkError} />}
          </>
        ),
        control: (
          <Button size="sm" variant="outline" onClick={actions.onCheck} disabled={busy}>
            检查更新
          </Button>
        ),
      };
    }
  }
}
