import { timestampDate } from "@bufbuild/protobuf/wkt";
import { KeyRoundIcon, LogOutIcon, PlusIcon, ServerIcon, SmartphoneIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { DeviceKind, type Device } from "@molchuan/proto/hub/v1/auth";

import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { Input } from "~/components/ui/input";
import {
  clearDesktopHubToken,
  getDesktopState,
  isDesktop,
  removeDesktopHub,
  saveDesktopHub,
  selectDesktopHub,
  type DesktopState,
} from "~/lib/desktop";
import { formatClock } from "~/lib/format";
import { hub } from "~/rpc/client";
import { checkSignIn, useAuth } from "~/state/auth";
import { resetAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";

import { SettingsRow, SettingsSection } from "./SettingsSection";

/** The devices that may sign in, with a way to sign any of them out for good. */
export function DeviceSettings() {
  const me = useAuth((s) => s.me);
  const desktop = isDesktop();
  const [devices, setDevices] = useState<Device[]>([]);
  const [desktopState, setDesktopState] = useState<DesktopState | null>(null);
  const [addingHub, setAddingHub] = useState(false);
  const [hubTitle, setHubTitle] = useState("");
  const [hubUrl, setHubUrl] = useState("https://");

  const load = () => attempt("无法读取设备", async () => setDevices((await hub.devices.listDevices({})).devices));
  useEffect(() => void load(), []);
  useEffect(() => {
    if (desktop) void getDesktopState().then(setDesktopState).catch(() => {});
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

  const switchHub = async (id: string) => {
    try {
      const next = await selectDesktopHub(id);
      setDesktopState(next);
      resetAppStore();
      useAuth.setState({ me: undefined, error: undefined });
      await checkSignIn();
    } catch (err) {
      toast("切换 Hub 失败", String(err));
    }
  };

  const addHub = async () => {
    const clean = hubUrl.trim();
    if (!clean) return;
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

  return (
    <>
      {desktop && desktopState && (
        <SettingsSection
          id="desktop-hubs"
          title="桌面端 Hub 连接"
          action={
            <Button size="xs" variant="outline" onClick={() => setAddingHub((v) => !v)}>
              <PlusIcon />
              添加 Hub
            </Button>
          }
        >
          {addingHub && (
            <div className="flex flex-col gap-2 px-3 py-3 sm:px-4">
              <div className="flex flex-wrap gap-2">
                <Input
                  value={hubTitle}
                  onChange={(e) => setHubTitle(e.target.value)}
                  placeholder="名称（如 Mac mini）"
                  className="h-8 min-w-36 flex-1 text-xs"
                />
                <Input
                  value={hubUrl}
                  onChange={(e) => setHubUrl(e.target.value)}
                  placeholder="https://code.example.com"
                  className="h-8 min-w-52 flex-[2] font-mono text-xs"
                />
              </div>
              <div className="flex justify-end gap-2">
                <Button size="xs" variant="ghost" onClick={() => setAddingHub(false)}>
                  取消
                </Button>
                <Button size="xs" onClick={() => void addHub()}>
                  保存并切换
                </Button>
              </div>
            </div>
          )}
          {desktopState.hubs.map((h) => {
            const active = h.id === desktopState.activeId;
            return (
              <SettingsRow
                key={h.id}
                id={`hub-${h.id}`}
                title={
                  <>
                    <ServerIcon className="size-4 text-muted-foreground" />
                    {h.title}
                    {active && <Badge variant="secondary">当前连接</Badge>}
                  </>
                }
                description={<span className="font-mono">{h.url}</span>}
                control={
                  <div className="flex items-center gap-1.5">
                    {!active && (
                      <Button size="xs" variant="outline" onClick={() => void switchHub(h.id)}>
                        切换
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
      )}
      <p className="px-3 text-muted-foreground text-xs sm:px-4">
        这些设备可以登录这个 hub。新设备在登录页点“配对这台设备”；已登录的设备上会弹出批准请求，也可以在 hub 所在的机器上运行 <code className="font-mono">molchuan approve 配对码</code>。
      </p>
      <SettingsSection
        id="devices"
        title="设备"
        action={
          <Button size="xs" variant="outline" onClick={() => void logout()}>
            <LogOutIcon />
            退出登录
          </Button>
        }
      >
        {devices.map((d) => {
          const Icon = d.kind === DeviceKind.PASSKEY ? KeyRoundIcon : SmartphoneIcon;
          return (
            <SettingsRow
              key={d.name}
              id={`device-${d.name.slice(d.name.lastIndexOf("/") + 1)}`}
              title={
                <>
                  <Icon className="size-4 text-muted-foreground" />
                  {d.title}
                  {d.name === me?.name && <Badge variant="secondary">这台设备</Badge>}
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
