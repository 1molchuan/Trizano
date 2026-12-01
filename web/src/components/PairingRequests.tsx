import { KeyRoundIcon, LaptopIcon, SmartphoneIcon } from "lucide-react";

import { DeviceKind, type Pairing } from "@molchuan/proto/hub/v1/auth";

import { Button } from "~/components/ui/button";
import { useAction } from "~/hooks/useAction";
import { hub } from "~/rpc/client";
import { useAppStore } from "~/state/store";

/** Devices asking to be let in, for the owner to approve after comparing codes. */
export function PairingRequests() {
  const pairings = useAppStore((s) => s.pairings);
  if (pairings.length === 0) return null;
  return (
    <div className="pointer-events-none fixed top-[calc(env(safe-area-inset-top)+--spacing(4))] right-[calc(env(safe-area-inset-right)+--spacing(4))] z-50 flex w-80 max-w-[calc(100vw-2rem)] flex-col gap-2">
      {pairings.map((p) => (
        <PairingCard key={p.pairing} pairing={p} />
      ))}
    </div>
  );
}

function PairingCard({ pairing: p }: { pairing: Pairing }) {
  // The card goes once the pairing is decided anywhere, which aborts a decision still on its way.
  const [busy, run] = useAction();
  const decide = (approve: boolean) =>
    run(approve ? "无法批准" : "无法拒绝", (signal) => hub.devices.decidePairing({ pairing: p.pairing, approve }, { signal }));
  const Icon =
    p.kind === DeviceKind.PASSKEY
      ? KeyRoundIcon
      : p.title.includes("桌面") || p.title.includes("Desktop")
        ? LaptopIcon
        : SmartphoneIcon;
  return (
    <div
      className="pointer-events-auto rounded-xl border border-border bg-popover px-4 py-3 text-popover-foreground shadow-lg/5"
      role="alertdialog"
      aria-label={`${p.title} 请求登录`}
    >
      <div className="flex items-start gap-3">
        <Icon className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        <div className="min-w-0 flex-1">
          <p className="font-medium text-sm">「{p.title}」请求登录</p>
          <p className="mt-0.5 break-words text-muted-foreground text-xs">来自 {p.remoteAddr}，确认对方屏幕上的验证码一致</p>
          <p className="mt-1.5 font-mono font-semibold text-lg tracking-[0.3em]">{p.code}</p>
        </div>
      </div>
      <div className="mt-2 flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={() => void decide(false)} disabled={busy}>
          拒绝
        </Button>
        <Button size="sm" onClick={() => void decide(true)} disabled={busy || !p.proven}>
          {p.proven ? "批准" : "等待对方验证…"}
        </Button>
      </div>
    </div>
  );
}
