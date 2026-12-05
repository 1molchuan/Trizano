import { KeyRoundIcon, LaptopIcon, ServerIcon, SmartphoneIcon } from "lucide-react";
import { useState } from "react";
import { create } from "zustand";

import { DeviceKind, type Pairing } from "@trizano/proto/hub/v1/auth";
import { EnrollmentRole } from "@trizano/proto/hub/v1/enrollment";
import type { NodeEnrollment } from "@trizano/proto/hub/v1/node";

import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { Input } from "~/components/ui/input";
import { useAction } from "~/hooks/useAction";
import { hub } from "~/rpc/client";
import { useAppStore } from "~/state/store";

/** Enrollment IDs currently rendered inline (e.g. inside AddNodeForm). */
const useSuppressedEnrollments = create<{ ids: Set<string> }>(() => ({ ids: new Set() }));

export function suppressNodeEnrollment(id: string) {
  useSuppressedEnrollments.setState((s) => {
    const ids = new Set(s.ids);
    ids.add(id);
    return { ids };
  });
}

export function unsuppressNodeEnrollment(id: string) {
  useSuppressedEnrollments.setState((s) => {
    if (!s.ids.has(id)) return s;
    const ids = new Set(s.ids);
    ids.delete(id);
    return { ids };
  });
}

/** Devices and nodes asking to be let in, for the owner to approve after comparing codes. */
export function PairingRequests() {
  const pairings = useAppStore((s) => s.pairings);
  const nodeEnrollments = useAppStore((s) => s.nodeEnrollments);
  const suppressed = useSuppressedEnrollments((s) => s.ids);
  const visibleEnrollments = nodeEnrollments.filter((e) => !suppressed.has(e.enrollment));
  if (pairings.length === 0 && visibleEnrollments.length === 0) return null;
  return (
    <div className="pointer-events-none fixed top-[calc(env(safe-area-inset-top)+--spacing(4))] right-[calc(env(safe-area-inset-right)+--spacing(4))] z-50 flex w-84 max-w-[calc(100vw-2rem)] flex-col gap-2">
      {pairings.map((p) => (
        <PairingCard key={p.pairing} pairing={p} />
      ))}
      {visibleEnrollments.map((e) => (
        <NodeEnrollmentCard key={e.enrollment} enrollment={e} />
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
          <div className="flex items-center gap-1.5">
            <Badge variant="outline" className="shrink-0">
              设备
            </Badge>
            <p className="truncate font-medium text-sm">「{p.title}」请求登录</p>
          </div>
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

function NodeEnrollmentCard({ enrollment: e }: { enrollment: NodeEnrollment }) {
  const [busy, run] = useAction();
  const [code, setCode] = useState("");
  const canApprove = e.proven && code.length === 6;
  const entry = e.role === EnrollmentRole.ENTRY;
  const decide = (approve: boolean) =>
    run(
      `${approve ? "无法批准" : "无法拒绝"}${entry ? "入口" : "节点"}`,
      (signal) => hub.nodes.decideNodeEnrollment({ enrollment: e.enrollment, approve, code: approve ? code : "" }, { signal }),
    );
  const meta = e.metadata;
  const hostLine = [
    meta?.user && meta?.hostname ? `${meta.user}@${meta.hostname}` : meta?.hostname || meta?.user,
    meta?.os && meta?.arch ? `${meta.os}/${meta.arch}` : meta?.os || meta?.arch,
  ]
    .filter(Boolean)
    .join(" · ");
  return (
    <div
      className="pointer-events-auto rounded-xl border border-primary/30 bg-popover px-4 py-3 text-popover-foreground shadow-lg/5"
      role="alertdialog"
      aria-label={entry ? `${e.title} 请求作为入口加入` : `${e.title} 请求注册为节点`}
    >
      <div className="flex items-start gap-3">
        <ServerIcon className="mt-0.5 size-4 shrink-0 text-primary" />
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-1.5">
            <Badge variant="secondary" className="shrink-0">
              {entry ? "入口" : "节点"}
            </Badge>
            <p className="truncate font-medium text-sm">{entry ? `「${e.title}」请求作为入口加入` : `「${e.title}」请求接入`}</p>
          </div>
          {hostLine && <p className="mt-0.5 break-words font-mono text-muted-foreground text-xs">{hostLine}</p>}
          <p className="mt-0.5 break-words text-muted-foreground text-xs">
            来自 {e.remoteAddr || "未知地址"}
            {e.keyFingerprint ? ` · ${e.keyFingerprint}` : ""}
          </p>
          <div className="mt-2">
            <Input
              value={code}
              onChange={(ev) => setCode(ev.target.value.replace(/\D/g, "").slice(0, 6))}
              onKeyDown={(ev) => {
                if (ev.key === "Enter" && canApprove && !busy) void decide(true);
              }}
              inputMode="numeric"
              autoComplete="one-time-code"
              maxLength={6}
              placeholder={entry ? "输入新入口的 6 位验证码" : "输入节点终端 6 位验证码"}
              aria-label={entry ? "新入口 6 位验证码" : "节点 6 位验证码"}
              className="h-8 font-mono tracking-[0.25em] placeholder:tracking-normal"
              disabled={busy || !e.proven}
            />
          </div>
          <p className="mt-1.5 text-[11px] text-muted-foreground/80">
            {entry
              ? "批准后，这台入口也能签名册（批准或移除设备、节点和入口），请确认是你自己的机器。"
              : "批准后，该节点可经跨节点委派编排其他节点。"}
          </p>
        </div>
      </div>
      <div className="mt-2 flex justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={() => void decide(false)} disabled={busy}>
          拒绝
        </Button>
        <Button size="sm" onClick={() => void decide(true)} disabled={busy || !canApprove}>
          {e.proven ? "允许接入" : entry ? "等待对方验证…" : "等待节点验证…"}
        </Button>
      </div>
    </div>
  );
}
