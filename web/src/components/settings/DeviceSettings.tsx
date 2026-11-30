import { timestampDate } from "@bufbuild/protobuf/wkt";
import {
  CopyIcon,
  ExternalLinkIcon,
  KeyRoundIcon,
  LaptopIcon,
  Link2Icon,
  LogOutIcon,
  PlusIcon,
  ServerIcon,
  SmartphoneIcon,
} from "lucide-react";
import { useEffect, useState } from "react";

import { DeviceKind, type Device } from "@molchuan/proto/hub/v1/auth";

import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { Input } from "~/components/ui/input";
import { Switch } from "~/components/ui/switch";
import {
  clearDesktopHubToken,
  desktopOpenExternal,
  getDesktopState,
  isDesktop,
  removeDesktopHub,
  saveDesktopHub,
  selectDesktopHub,
  stopDesktopStandalone,
  type DesktopState,
} from "~/lib/desktop";
import { bootAndConnectStandalone } from "~/lib/desktopAuth";
import { formatClock } from "~/lib/format";
import { hub } from "~/rpc/client";
import { checkSignIn, useAuth } from "~/state/auth";
import { resetAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";

import { SettingsRow, SettingsSection } from "./SettingsSection";
import { SwitchToHubDialog, type HubTarget } from "./SwitchToHubDialog";

/** The devices that may sign in, plus desktop dual-mode endpoint management. */
export function DeviceSettings() {
  const me = useAuth((s) => s.me);
  const desktop = isDesktop();
  const [devices, setDevices] = useState<Device[]>([]);
  const [desktopState, setDesktopState] = useState<DesktopState | null>(null);
  const [busy, setBusy] = useState(false);
  const [portText, setPortText] = useState("47910");
  const [listenAll, setListenAll] = useState(false);
  const [addingHub, setAddingHub] = useState(false);
  const [hubTitle, setHubTitle] = useState("");
  const [hubUrl, setHubUrl] = useState("https://");
  const [switching, setSwitching] = useState(false);

  const load = () => attempt("无法读取设备", async () => setDevices((await hub.devices.listDevices({})).devices));
  useEffect(() => void load(), []);
  useEffect(() => {
    if (!desktop) return;
    void getDesktopState()
      .then((s) => {
        setDesktopState(s);
        setPortText(String(s.standalone.port || 47910));
        setListenAll(s.standalone.listenAll);
      })
      .catch(() => {});
  }, [desktop]);

  const revoke = async (d: Device) => {
    const self = d.name === me?.name;
    const yes = await confirm({
      title: self ? `移除这台设备「${d.title}」？` : `移除「${d.title}」？`,
      description: self ? "会立即退出登录，之后要重新配对。" : "它会立即退出登录，之后要重新配对。",
      action: "移除",
      destructive: true,
    });
    if (!yes || !(await attempt("无法移除设备", () => hub.devices.revokeDevice({ name: d.name })))) return;
    if (self) {
      if (desktop) await clearDesktopHubToken().catch(() => {});
      useAuth.setState({ me: null });
    } else {
      void load();
    }
  };

  const logout = async () => {
    if (await attempt("无法退出登录", () => hub.auth.logout({}))) {
      if (desktop) await clearDesktopHubToken().catch(() => {});
      useAuth.setState({ me: null });
    }
  };

  const activateStandalone = async () => {
    const port = Number.parseInt(portText.trim(), 10);
    if (!Number.isFinite(port) || port < 1024 || port > 65535) {
      toast("端口无效", "请输入 1024 - 65535 之间的端口");
      return;
    }
    setBusy(true);
    try {
      resetAppStore();
      const { state, device } = await bootAndConnectStandalone({ port, listenAll });
      setDesktopState(state);
      useAuth.setState({ me: device, error: undefined });
      toast("已切换到本机独立端点", state.standalone.webUrl, { tone: "success" });
      void load();
    } catch (err) {
      toast("启动本机端点失败", err instanceof Error ? err.message : String(err));
    } finally {
      setBusy(false);
    }
  };

  const stopStandalone = async () => {
    setBusy(true);
    try {
      const next = await stopDesktopStandalone();
      setDesktopState(next);
      toast("本机独立端点已停止", undefined, { tone: "success" });
    } catch (err) {
      toast("停止失败", String(err));
    } finally {
      setBusy(false);
    }
  };

  const switchHub = async (id: string) => {
    setBusy(true);
    try {
      const next = await selectDesktopHub(id);
      setDesktopState(next);
      resetAppStore();
      useAuth.setState({ me: undefined, error: undefined });
      await checkSignIn();
    } catch (err) {
      toast("切换 Hub 失败", String(err));
    } finally {
      setBusy(false);
    }
  };

  const addHub = async () => {
    const clean = hubUrl.trim();
    if (!clean) return;
    setBusy(true);
    try {
      const next = await saveDesktopHub({ title: hubTitle.trim() || clean.replace(/^https?:\/\//, ""), url: clean });
      setDesktopState(next);
      setAddingHub(false);
      setHubTitle("");
      setHubUrl("https://");
      resetAppStore();
      useAuth.setState({ me: undefined, error: undefined });
      await checkSignIn();
    } catch (err) {
      toast("保存 Hub 失败", String(err));
    } finally {
      setBusy(false);
    }
  };

  /** Leaves the local endpoint for a hub at a URL, then stops the endpoint and its node. */
  const switchFromStandalone = async (target: HubTarget) => {
    setBusy(true);
    try {
      setDesktopState("id" in target ? await selectDesktopHub(target.id) : await saveDesktopHub(target));
      setSwitching(false);
      try {
        setDesktopState(await stopDesktopStandalone());
      } catch (err) {
        toast("已切换，但本机端点没能停止", String(err));
      }
      resetAppStore();
      useAuth.setState({ me: undefined, error: undefined });
      await checkSignIn();
    } catch (err) {
      toast("切换失败", String(err));
    } finally {
      setBusy(false);
    }
  };

  const deleteHub = async (id: string) => {
    try {
      const next = await removeDesktopHub(id);
      setDesktopState(next);
    } catch (err) {
      toast("删除 Hub 失败", String(err));
    }
  };

  const copyWebUrl = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url);
      toast("已复制本地 Web 端地址", url, { tone: "success", duration: 2000 });
    } catch {
      toast("复制失败", url);
    }
  };

  return (
    <>
      {desktop && desktopState && (
        <>
          <SettingsSection
            id="desktop-standalone"
            title="本机独立端点（T3code 模式 · 衍生本地 Web）"
            action={
              <div className="flex items-center gap-1.5">
                {desktopState.mode === "standalone" && (
                  <Button size="xs" disabled={busy} onClick={() => setSwitching(true)}>
                    <Link2Icon className="size-3.5" />
                    切换到网址…
                  </Button>
                )}
                {desktopState.standalone.running && (
                  <Button
                    size="xs"
                    variant="outline"
                    onClick={() => void desktopOpenExternal(desktopState.standalone.webUrl)}
                  >
                    <ExternalLinkIcon className="size-3.5" />
                    打开本地 Web 端
                  </Button>
                )}
                {desktopState.standalone.running && desktopState.mode !== "standalone" && (
                  <Button size="xs" variant="ghost" disabled={busy} onClick={() => void stopStandalone()}>
                    停止
                  </Button>
                )}
              </div>
            }
          >
            <SettingsRow
              id="desktop-standalone-row"
              title={
                <>
                  <LaptopIcon className="size-4 text-primary" />
                  本机独立端点
                  {desktopState.mode === "standalone" && <Badge variant="secondary">当前模式</Badge>}
                  {desktopState.standalone.running && <Badge variant="outline">运行中</Badge>}
                </>
              }
              description={
                desktopState.standalone.running ? (
                  <span className="flex flex-wrap items-center gap-2">
                    <span>本地 Web 端：</span>
                    <code className="font-mono text-foreground">{desktopState.standalone.webUrl}</code>
                    <button
                      type="button"
                      className="inline-flex cursor-pointer items-center gap-1 text-primary hover:underline"
                      onClick={() => void copyWebUrl(desktopState.standalone.webUrl)}
                    >
                      <CopyIcon className="size-3" />
                      复制
                    </button>
                  </span>
                ) : (
                  "在本机独立运行完整 Hub 与本地节点，不连接外部网站，同时开放本地 127.0.0.1 Web 端。"
                )
              }
              control={
                <Button size="xs" disabled={busy} onClick={() => void activateStandalone()}>
                  {desktopState.mode === "standalone" ? "应用设置并重启" : "切换到本机端点"}
                </Button>
              }
            >
              <div className="mt-2.5 flex flex-wrap items-center gap-3">
                <label className="flex items-center gap-2 text-xs">
                  <span className="text-muted-foreground">端口</span>
                  <Input
                    value={portText}
                    onChange={(e) => setPortText(e.target.value.replace(/[^0-9]/g, ""))}
                    className="h-7 w-24 font-mono text-xs"
                  />
                </label>
                <label className="flex items-center gap-2 text-xs">
                  <span className="text-muted-foreground">允许局域网设备访问 (0.0.0.0)</span>
                  <Switch checked={listenAll} onCheckedChange={setListenAll} aria-label="允许局域网设备访问" />
                </label>
              </div>
            </SettingsRow>
          </SettingsSection>

          <SwitchToHubDialog
            open={switching}
            onOpenChange={setSwitching}
            hubs={desktopState.hubs}
            busy={busy}
            onSwitch={(target) => void switchFromStandalone(target)}
          />

          <SettingsSection
            id="desktop-hubs"
            title="连接已有 Hub（与现有 Web 同步）"
            action={
              <Button size="xs" variant="outline" onClick={() => setAddingHub((v) => !v)}>
                <PlusIcon />
                添加 Hub 地址
              </Button>
            }
          >
            {addingHub && (
              <div className="flex flex-col gap-2 px-3 py-3 sm:px-4">
                <div className="flex flex-wrap gap-2">
                  <Input
                    value={hubTitle}
                    onChange={(e) => setHubTitle(e.target.value)}
                    placeholder="名称（如 Mac mini / 线上站点）"
                    className="h-8 min-w-36 flex-1 text-xs"
                  />
                  <Input
                    value={hubUrl}
                    onChange={(e) => setHubUrl(e.target.value)}
                    placeholder="https://code.example.com 或 http://127.0.0.1:47900"
                    className="h-8 min-w-52 flex-[2] font-mono text-xs"
                  />
                </div>
                <div className="flex justify-end gap-2">
                  <Button size="xs" variant="ghost" onClick={() => setAddingHub(false)}>
                    取消
                  </Button>
                  <Button size="xs" disabled={busy} onClick={() => void addHub()}>
                    保存并切换
                  </Button>
                </div>
              </div>
            )}
            {desktopState.hubs.map((h) => {
              const active = desktopState.mode === "remote" && h.id === desktopState.activeId;
              return (
                <SettingsRow
                  key={h.id}
                  id={`hub-${h.id}`}
                  title={
                    <>
                      <Link2Icon className="size-4 text-muted-foreground" />
                      {h.title}
                      {active && <Badge variant="secondary">当前连接</Badge>}
                    </>
                  }
                  description={<span className="font-mono">{h.url}</span>}
                  control={
                    <div className="flex items-center gap-1.5">
                      {!active && (
                        <Button size="xs" variant="outline" disabled={busy} onClick={() => void switchHub(h.id)}>
                          切换同步
                        </Button>
                      )}
                      {!active && desktopState.hubs.length > 1 && (
                        <Button size="xs" variant="ghost" className="text-destructive-foreground" onClick={() => void deleteHub(h.id)}>
                          移除
                        </Button>
                      )}
                    </div>
                  }
                />
              );
            })}
          </SettingsSection>
        </>
      )}
      <p className="px-3 text-muted-foreground text-xs sm:px-4">
        这些设备可以登录当前连接的 Hub。新设备（桌面端、手机端或浏览器）发起配对后，在已登录设备上点「批准」，或在 Hub 所在机器运行 <code className="font-mono">molchuan approve 配对码</code>。
      </p>
      <SettingsSection
        id="devices"
        title="已授权设备"
        action={
          <Button size="xs" variant="outline" onClick={() => void logout()}>
            <LogOutIcon />
            退出登录
          </Button>
        }
      >
        {devices.map((d) => {
          const Icon = d.kind === DeviceKind.PASSKEY ? KeyRoundIcon : d.title.includes("桌面") || d.title.includes("Desktop") ? ServerIcon : SmartphoneIcon;
          return (
            <SettingsRow
              key={d.name}
              id={`device-${d.name.slice(d.name.lastIndexOf("/") + 1)}`}
              title={
                <>
                  <Icon className="size-4 text-muted-foreground" />
                  {d.title}
                  {d.name === me?.name && <Badge variant="secondary">当前设备</Badge>}
                  <Badge variant="outline">{d.kind === DeviceKind.PASSKEY ? "passkey" : "设备密钥"}</Badge>
                </>
              }
              description={d.lastSeenTime && `最近使用 ${formatClock(timestampDate(d.lastSeenTime))}`}
              control={
                <Button size="xs" variant="ghost" className="text-destructive-foreground" onClick={() => void revoke(d)}>
                  移除
                </Button>
              }
            />
          );
        })}
      </SettingsSection>
    </>
  );
}
