import { timestampDate } from "@bufbuild/protobuf/wkt";
import { KeyRoundIcon, LogOutIcon, SmartphoneIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { DeviceKind, type Device } from "@molchuan/proto/hub/v1/auth";

import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPanel,
  DialogPopup,
  DialogTitle,
} from "~/components/ui/dialog";
import { hub } from "~/rpc/client";
import { useAuth } from "~/state/auth";
import { attempt } from "~/state/toast";

/** The devices that may sign in, with a way to sign any of them out for good. */
export function DevicesDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const me = useAuth((s) => s.me);
  const [devices, setDevices] = useState<Device[]>([]);

  const load = () => attempt("无法读取设备", async () => setDevices((await hub.devices.listDevices({})).devices));
  useEffect(() => {
    if (open) void load();
  }, [open]);

  const revoke = async (d: Device) => {
    const self = d.name === me?.name;
    const question = self
      ? `移除这台设备「${d.title}」？会立即退出登录，之后要重新配对。`
      : `移除「${d.title}」？它会立即退出登录，之后要重新配对。`;
    if (!window.confirm(question)) return;
    if (!(await attempt("无法移除设备", () => hub.devices.revokeDevice({ name: d.name })))) return;
    if (self) useAuth.setState({ me: null });
    else void load();
  };

  const logout = async () => {
    if (await attempt("无法退出登录", () => hub.auth.logout({}))) useAuth.setState({ me: null });
  };

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogPopup className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>设备与登录</DialogTitle>
          <DialogDescription>这些设备可以登录这个 hub。新设备配对时，会在已登录的设备上弹出批准请求。</DialogDescription>
        </DialogHeader>
        <DialogPanel>
          <ul className="flex flex-col divide-y divide-border rounded-lg border border-border">
            {devices.map((d) => {
              const Icon = d.kind === DeviceKind.PASSKEY ? KeyRoundIcon : SmartphoneIcon;
              return (
                <li key={d.name} className="flex items-center gap-3 px-3 py-2">
                  <Icon className="size-4 shrink-0 text-muted-foreground" />
                  <div className="min-w-0 flex-1">
                    <p className="flex items-center gap-2 truncate font-medium text-sm">
                      {d.title}
                      {d.name === me?.name && <Badge variant="secondary">这台设备</Badge>}
                    </p>
                    <p className="text-muted-foreground text-xs">
                      {d.kind === DeviceKind.PASSKEY ? "passkey" : "设备密钥"} · 最近使用{" "}
                      {d.lastSeenTime && timestampDate(d.lastSeenTime).toLocaleString()}
                    </p>
                  </div>
                  <Button variant="ghost" size="sm" className="text-destructive-foreground" onClick={() => void revoke(d)}>
                    移除
                  </Button>
                </li>
              );
            })}
          </ul>
        </DialogPanel>
        <DialogFooter>
          <Button variant="outline" onClick={() => void logout()}>
            <LogOutIcon />
            退出登录
          </Button>
        </DialogFooter>
      </DialogPopup>
    </Dialog>
  );
}
