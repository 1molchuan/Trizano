import { timestampMs } from "@bufbuild/protobuf/wkt";
import { CheckIcon, CopyIcon, ExternalLinkIcon } from "lucide-react";
import { useEffect, useMemo, useState, type FormEvent } from "react";

import {
  NotifyChannelState,
  type NotifyChannel,
  type NotifyChannelStatus,
  type NotifyWindow,
} from "@trizano/proto/hub/v1/notify";

import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { Input } from "~/components/ui/input";
import { Spinner } from "~/components/ui/spinner";
import { bytesToBase64 } from "~/lib/desktop";
import { formatElapsed } from "~/lib/format";
import { hub } from "~/rpc/client";
import { attempt, toast } from "~/state/toast";

export function ChannelStatusBadge({ channel }: { channel: NotifyChannel }) {
  const state = channel.status?.state ?? NotifyChannelState.STOPPED;
  switch (state) {
    case NotifyChannelState.READY:
      return <Badge variant="success">正常</Badge>;
    case NotifyChannelState.CONNECTING:
      return (
        <Badge variant="info">
          <Spinner className="size-3" />
          连接中
        </Badge>
      );
    case NotifyChannelState.ERROR:
      return <Badge variant="error">出错</Badge>;
    default:
      return <Badge variant="secondary">未启用</Badge>;
  }
}

function useRemainingSeconds(expireMs: number): number {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    const start = Date.now();
    setNow(start);
    if (start >= expireMs) return;
    const timer = setInterval(() => {
      const current = Date.now();
      setNow(current);
      if (current >= expireMs) clearInterval(timer);
    }, 1_000);
    return () => clearInterval(timer);
  }, [expireMs]);

  return Math.max(0, Math.ceil((expireMs - now) / 1_000));
}

function formatWindowRemaining(ms: number): string {
  const hours = ms / 3_600_000;
  if (hours >= 1) return `${Math.round(hours)} 小时`;
  return `${Math.max(1, Math.ceil(ms / 60_000))} 分钟`;
}

/** Reply window status for plugins with the `window` capability. */
export function WindowStatus({ window: win }: { window?: NotifyWindow }) {
  const expireMs = win?.expireTime ? timestampMs(win.expireTime) : 0;
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!expireMs) return;
    const current = Date.now();
    setNow(current);
    if (current >= expireMs) return;
    const timer = setInterval(() => {
      const t = Date.now();
      setNow(t);
      if (t >= expireMs) clearInterval(timer);
    }, 60_000);
    return () => clearInterval(timer);
  }, [expireMs]);

  if (!win || !expireMs) return <span className="text-warning-foreground">已绑定，给机器人发一句话以打开通知窗口</span>;

  const remainingMs = expireMs - now;
  const closed = remainingMs <= 0 || (win.limit > 0 && win.sent >= win.limit) || win.missed > 0;
  if (closed) {
    return (
      <span className="text-warning-foreground">
        {win.missed > 0
          ? `窗口已关闭，错过 ${win.missed} 条，给机器人发任意消息恢复`
          : "窗口已关闭，给机器人发任意消息恢复"}
      </span>
    );
  }
  return (
    <span>
      通知窗口还剩 {formatWindowRemaining(remainingMs)} · 已发 {win.sent}/{win.limit}
    </span>
  );
}

/** QR binding prompt for plugins with the `bind_qr` capability. */
export function QrBindPrompt({
  channelName,
  status,
  rebind,
}: {
  channelName: string;
  status: NotifyChannelStatus;
  rebind: boolean;
}) {
  const expireMs = status.bindExpireTime ? timestampMs(status.bindExpireTime) : 0;
  const remaining = useRemainingSeconds(expireMs);
  const [code, setCode] = useState("");
  const [submitting, setSubmitting] = useState(false);

  const qrSrc = useMemo(
    () => (status.bindQrPng.length > 0 ? `data:image/png;base64,${bytesToBase64(status.bindQrPng)}` : ""),
    [status.bindQrPng],
  );

  const submitCode = async (e: FormEvent) => {
    e.preventDefault();
    const trimmed = code.trim();
    if (!trimmed) return;
    setSubmitting(true);
    const res = await attempt("提交验证数字失败", () =>
      hub.notify.submitBindingCode({ name: channelName, code: trimmed }),
    );
    setSubmitting(false);
    if (res) setCode("");
  };

  const expired = expireMs > 0 && remaining === 0;

  return (
    <div className="mt-3 flex flex-col gap-3 rounded-lg border border-border bg-muted/40 p-3 text-xs sm:flex-row sm:items-start">
      {qrSrc && (
        <img
          src={qrSrc}
          alt="绑定二维码"
          className="size-40 shrink-0 rounded-md border border-border bg-white p-2 [image-rendering:pixelated]"
        />
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <span className="text-muted-foreground">
          {expired
            ? `二维码已过期，请重新点击「${rebind ? "重新扫码" : "扫码绑定"}」。`
            : status.bindNeedsCode
              ? `请填写手机上显示的验证数字并提交${expireMs > 0 ? `（剩余 ${formatElapsed(remaining)}）` : ""}。`
              : `扫描二维码完成绑定${expireMs > 0 ? `（剩余 ${formatElapsed(remaining)}）` : ""}。`}
        </span>
        {status.bindQrUrl && !expired && (
          <a
            href={status.bindQrUrl}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex w-fit items-center gap-1 text-foreground underline underline-offset-2 hover:text-primary"
          >
            在手机上打开
            <ExternalLinkIcon className="size-3" />
          </a>
        )}
        {status.bindNeedsCode && !expired && (
          <form onSubmit={(e) => void submitCode(e)} className="flex items-center gap-2 pt-1">
            <Input
              value={code}
              onChange={(e) => setCode(e.target.value)}
              inputMode="numeric"
              autoComplete="one-time-code"
              placeholder="输入显示的验证数字"
              aria-label="验证数字"
              className="max-w-44 font-mono"
            />
            <Button type="submit" size="sm" disabled={submitting || !code.trim()}>
              {submitting ? "提交中…" : "提交"}
            </Button>
          </form>
        )}
      </div>
    </div>
  );
}

/** `/bind <code>` prompt for plugins with `receive` and without `bind_qr`. */
export function BindPrompt({ code, expireMs, bot }: { code: string; expireMs: number; bot: string }) {
  const remaining = useRemainingSeconds(expireMs);
  const [copied, setCopied] = useState(false);
  const command = `/bind ${code}`;

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(command);
      setCopied(true);
      setTimeout(() => setCopied(false), 1_800);
    } catch {
      toast("复制失败", "请手动复制绑定指令", { tone: "error" });
    }
  };

  return (
    <div className="mt-3 flex flex-col gap-2 rounded-lg border border-border bg-muted/40 px-3 py-2.5 text-xs">
      <div className="flex items-center gap-2">
        <code className="min-w-0 flex-1 font-mono text-foreground text-sm">{command}</code>
        <Button size="icon-xs" variant="ghost" onClick={() => void copy()} aria-label="复制绑定指令">
          {copied ? <CheckIcon className="size-3.5 text-success" /> : <CopyIcon className="size-3.5" />}
        </Button>
      </div>
      <span className="text-muted-foreground">
        {remaining > 0
          ? `把上面的消息${bot ? `发给 ${bot} ` : "发给机器人"}即可完成绑定（剩余 ${formatElapsed(remaining)}）。`
          : "绑定码已过期，请重新点击「绑定」。"}
      </span>
    </div>
  );
}
