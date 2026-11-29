import { timestampDate } from "@bufbuild/protobuf/wkt";
import { KeyRoundIcon, LogOutIcon, SmartphoneIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { DeviceKind, type Device } from "@molchuan/proto/hub/v1/auth";

import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { formatClock } from "~/lib/format";
import { hub } from "~/rpc/client";
import { useAuth } from "~/state/auth";
import { attempt } from "~/state/toast";

import { SettingsRow, SettingsSection } from "./SettingsSection";

/** The devices that may sign in, with a way to sign any of them out for good. */
export function DeviceSettings() {
  const me = useAuth((s) => s.me);
  const [devices, setDevices] = useState<Device[]>([]);

  const load = () => attempt("无法读取设备", async () => setDevices((await hub.devices.listDevices({})).devices));
  useEffect(() => void load(), []);

  const revoke = async (d: Device) => {
    const self = d.name === me?.name;
    const yes = await confirm({
      title: self ? `移除这台设备「${d.title}」？` : `移除「${d.title}」？`,
      description: self ? "会立即退出登录，之后要重新配对。" : "它会立即退出登录，之后要重新配对。",
      action: "移除",
      destructive: true,
    });
    if (!yes || !(await attempt("无法移除设备", () => hub.devices.revokeDevice({ name: d.name })))) return;
    if (self) useAuth.setState({ me: null });
    else void load();
  };

  const logout = async () => {
    if (await attempt("无法退出登录", () => hub.auth.logout({}))) useAuth.setState({ me: null });
  };

  return (
    <>
      <p className="px-3 text-muted-foreground text-xs sm:px-4">
        这些设备可以登录这个 hub。新设备在登录页点“配对这台设备”，创建只属于这个 hub 的 passkey；已登录的设备上会弹出批准请求，也可以在 hub 所在的机器上运行 <code className="font-mono">molchuan approve 配对码</code>。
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
