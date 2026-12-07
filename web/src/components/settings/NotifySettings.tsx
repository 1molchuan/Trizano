import { clone, create } from "@bufbuild/protobuf";
import { timestampMs } from "@bufbuild/protobuf/wkt";
import { CheckIcon, ChevronRightIcon, CopyIcon, ExternalLinkIcon, InfoIcon, PlusIcon } from "lucide-react";
import { useEffect, useMemo, useRef, useState, type FormEvent } from "react";

import {
  LarkConfigSchema,
  NoticeKind,
  NotifyChannelSchema,
  NotifyChannelState,
  TelegramConfigSchema,
  WebhookConfigSchema,
  WebhookPreset,
  WeixinConfigSchema,
  type NotifyChannel,
  type NotifyChannelStatus,
  type NotifyWindow,
} from "@trizano/proto/hub/v1/notify";

import { Alert, AlertDescription } from "~/components/ui/alert";
import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { Checkbox } from "~/components/ui/checkbox";
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "~/components/ui/collapsible";
import { confirm } from "~/components/ui/confirm";
import {
  Dialog,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogPanel,
  DialogPopup,
  DialogTitle,
} from "~/components/ui/dialog";
import { Input } from "~/components/ui/input";
import { NumberField } from "~/components/ui/number-field";
import { Segmented, SegmentedItem } from "~/components/ui/segmented";
import { Select, SelectItem, SelectPopup, SelectTrigger, SelectValue } from "~/components/ui/select";
import { Spinner } from "~/components/ui/spinner";
import { Switch } from "~/components/ui/switch";
import { Textarea } from "~/components/ui/textarea";
import { bytesToBase64 } from "~/lib/desktop";
import { formatElapsed } from "~/lib/format";
import { getSetting } from "~/lib/settings";
import { hub } from "~/rpc/client";
import { storeEpoch, useAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";

import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

type ChannelKind = "telegram" | "lark" | "weixin" | "webhook";

const NOTICE_KINDS: { value: NoticeKind; label: string; hint: string }[] = [
  { value: NoticeKind.INPUT, label: "等你确认", hint: "权限审批、提问、计划确认" },
  { value: NoticeKind.COMPLETED, label: "已完成", hint: "会话正常结束一轮" },
  { value: NoticeKind.FAILED, label: "失败", hint: "会话运行出错" },
];

const WEBHOOK_PRESETS: { value: WebhookPreset; label: string; urlPlaceholder: string }[] = [
  { value: WebhookPreset.SERVERCHAN, label: "Server酱", urlPlaceholder: "https://sctapi.ftqq.com/<SendKey>.send" },
  { value: WebhookPreset.LARK_BOT, label: "飞书群机器人", urlPlaceholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..." },
  { value: WebhookPreset.WECOM_BOT, label: "企业微信群机器人", urlPlaceholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..." },
  { value: WebhookPreset.DINGTALK, label: "钉钉群机器人", urlPlaceholder: "https://oapi.dingtalk.com/robot/send?access_token=..." },
  { value: WebhookPreset.NTFY, label: "ntfy", urlPlaceholder: "https://ntfy.sh/<topic>" },
  { value: WebhookPreset.CUSTOM, label: "自定义", urlPlaceholder: "https://example.com/webhook" },
];

const DEFAULT_EVENTS: NoticeKind[] = [NoticeKind.INPUT, NoticeKind.COMPLETED, NoticeKind.FAILED];
const DEFAULT_INPUT_DELAY = 10;

function presetInfo(preset: WebhookPreset) {
  return WEBHOOK_PRESETS.find((p) => p.value === preset)!;
}

function channelKindLabel(channel: NotifyChannel): string {
  switch (channel.config.case) {
    case "telegram":
      return "Telegram";
    case "lark":
      return "飞书";
    case "weixin":
      return "微信";
    case "webhook":
      return `Webhook · ${presetInfo(channel.config.value.preset).label}`;
    default:
      return "未知";
  }
}

function noticeKindLabel(kind: NoticeKind): string {
  return NOTICE_KINDS.find((k) => k.value === kind)?.label ?? "";
}

function formatHeaders(headers: Record<string, string>): string {
  return Object.entries(headers)
    .map(([k, v]) => `${k}: ${v}`)
    .join("\n");
}

function parseHeaders(raw: string): Record<string, string> | null {
  const out: Record<string, string> = {};
  for (const line of raw.split(/\r?\n/)) {
    const trimmed = line.trim();
    if (!trimmed) continue;
    const idx = trimmed.indexOf(":");
    if (idx <= 0) return null;
    const key = trimmed.slice(0, idx).trim();
    if (!key) return null;
    out[key] = trimmed.slice(idx + 1).trim();
  }
  return out;
}

/** Notification channels configured on the current entry. */
export function NotifySettings() {
  const channels = useAppStore((s) => s.notifyChannels);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<NotifyChannel | null>(null);

  useEffect(() => {
    const epoch = storeEpoch();
    void attempt("无法读取通知渠道", async () => {
      const { channels: list } = await hub.notify.listChannels({});
      if (epoch === storeEpoch()) useAppStore.setState({ notifyChannels: list });
    });
  }, []);

  const openCreate = () => {
    setEditing(null);
    setDialogOpen(true);
  };

  const openEdit = (channel: NotifyChannel) => {
    setEditing(channel);
    setDialogOpen(true);
  };

  return (
    <div id="notify" className="flex scroll-my-6 flex-col gap-6">
      <Alert variant="info">
        <InfoIcon />
        <AlertDescription>渠道只在当前入口生效；同一个机器人不要在多个入口同时启用。</AlertDescription>
      </Alert>

      <SettingsSection
        title="通知渠道"
        action={
          <Button size="xs" variant="outline" onClick={openCreate}>
            <PlusIcon className="size-3.5" />
            添加渠道
          </Button>
        }
      >
        {channels.length === 0 ? (
          <SettingsEmpty>还没有配置通知渠道</SettingsEmpty>
        ) : (
          channels.map((channel) => (
            <ChannelRow key={channel.name} channel={channel} onEdit={() => openEdit(channel)} />
          ))
        )}
      </SettingsSection>

      {dialogOpen && (
        <ChannelDialog
          key={editing?.name ?? "__new__"}
          editing={editing}
          onClose={() => setDialogOpen(false)}
        />
      )}
    </div>
  );
}

function ChannelStatusBadge({ channel }: { channel: NotifyChannel }) {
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

function ChannelRow({ channel, onEdit }: { channel: NotifyChannel; onEdit: () => void }) {
  const isWeixin = channel.config.case === "weixin";
  const isBot = channel.config.case === "telegram" || channel.config.case === "lark" || isWeixin;
  const [toggling, setToggling] = useState(false);
  const [testing, setTesting] = useState(false);
  const [startingBind, setStartingBind] = useState(false);
  // The code StartBinding issued comes back in the channel's status, through NotifyChannelsChanged.
  const bind = !isWeixin && isBot && !channel.binding ? channel.status : undefined;
  const hasWeixinBind =
    isWeixin && Boolean(channel.status && (channel.status.bindQrPng.length > 0 || channel.status.bindNeedsCode));
  const canBind = isBot && (!channel.binding || (isWeixin && channel.status?.state === NotifyChannelState.ERROR));
  const [justBound, setJustBound] = useState(false);
  const prevBindState = useRef({ bound: Boolean(channel.binding), scanning: hasWeixinBind });

  useEffect(() => {
    const prev = prevBindState.current;
    const bound = Boolean(channel.binding);
    const rebindDone =
      prev.scanning && !hasWeixinBind && bound && channel.status?.state !== NotifyChannelState.ERROR;
    if (isWeixin && ((!prev.bound && bound) || rebindDone)) {
      setJustBound(true);
    } else if (hasWeixinBind || channel.status?.window?.expireTime) {
      setJustBound(false);
    }
    prevBindState.current = { bound, scanning: hasWeixinBind };
  }, [isWeixin, channel.binding, hasWeixinBind, channel.status?.state, channel.status?.window?.expireTime]);

  const toggle = async (enabled: boolean) => {
    const next = clone(NotifyChannelSchema, channel);
    next.enabled = enabled;
    setToggling(true);
    await attempt("无法更新通知渠道", () => hub.notify.updateChannel({ channel: next }));
    setToggling(false);
  };

  const test = async () => {
    setTesting(true);
    const res = await attempt("测试通知失败", () => hub.notify.testChannel({ name: channel.name }));
    setTesting(false);
    if (res) toast("测试通知已发送", channel.title, { tone: "success" });
  };

  const startBind = async () => {
    setStartingBind(true);
    await attempt("无法开始绑定", () => hub.notify.startBinding({ name: channel.name }));
    setStartingBind(false);
  };

  const remove = async () => {
    const yes =
      !getSetting("confirmDelete") ||
      (await confirm({
        title: `删除通知渠道「${channel.title}」？`,
        description: "删除后将停止向该渠道推送通知，且无法恢复。",
        action: "删除",
        destructive: true,
      }));
    if (yes) await attempt("无法删除通知渠道", () => hub.notify.deleteChannel({ name: channel.name }));
  };

  const meta: string[] = [];
  if (channel.bot) meta.push(channel.bot);
  if (isBot) {
    meta.push(channel.binding ? `已绑定 ${channel.binding.displayName || channel.binding.userId}` : "未绑定");
    if (!channel.allowInbound) meta.push("仅通知");
  }
  const eventLabels = channel.events.map(noticeKindLabel).filter(Boolean);
  if (eventLabels.length > 0) meta.push(eventLabels.join("、"));

  return (
    <SettingsRow
      id={`notify-${channel.name.replaceAll("/", "-")}`}
      title={
        <>
          <span className="truncate">{channel.title}</span>
          <Badge variant="outline">{channelKindLabel(channel)}</Badge>
          <ChannelStatusBadge channel={channel} />
        </>
      }
      description={
        <div className="flex flex-col gap-0.5">
          {meta.length > 0 && <span>{meta.join(" · ")}</span>}
          {isWeixin && channel.binding && <WeixinWindowStatus window={channel.status?.window} />}
          {channel.status?.error && <span className="text-destructive-foreground">{channel.status.error}</span>}
        </div>
      }
      control={
        <div className="flex flex-wrap items-center gap-2">
          {canBind && (
            <Button size="xs" variant="outline" disabled={startingBind} onClick={() => void startBind()}>
              {startingBind ? "生成中…" : isWeixin ? (channel.binding ? "重新扫码" : "扫码绑定") : "绑定"}
            </Button>
          )}
          <Button
            size="xs"
            variant="outline"
            disabled={testing || (isBot && !channel.binding)}
            onClick={() => void test()}
          >
            {testing ? "测试中…" : "测试"}
          </Button>
          <Button size="xs" variant="outline" onClick={onEdit}>
            编辑
          </Button>
          <Button size="xs" variant="ghost" className="text-destructive-foreground" onClick={() => void remove()}>
            删除
          </Button>
          <Switch
            checked={channel.enabled}
            disabled={toggling}
            onCheckedChange={(on) => void toggle(on)}
            aria-label={`启用 ${channel.title}`}
          />
        </div>
      }
    >
      {bind?.bindCode && (
        <BindPrompt code={bind.bindCode} expireMs={timestampMs(bind.bindExpireTime!)} bot={channel.bot} />
      )}
      {hasWeixinBind && channel.status && (
        <WeixinBindPrompt channelName={channel.name} status={channel.status} rebind={Boolean(channel.binding)} />
      )}
      {justBound && !hasWeixinBind && !channel.status?.window?.expireTime && (
        <div className="mt-3 rounded-lg border border-border bg-muted/40 px-3 py-2 text-muted-foreground text-xs">
          绑定已完成，给 ClawBot 发一句话以打开通知窗口。
        </div>
      )}
    </SettingsRow>
  );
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

function WeixinWindowStatus({ window: win }: { window?: NotifyWindow }) {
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

  if (!win || !expireMs) return <span>等你给 ClawBot 发第一句话</span>;

  const remainingMs = expireMs - now;
  const closed = remainingMs <= 0 || (win.limit > 0 && win.sent >= win.limit) || win.missed > 0;
  if (closed) {
    return (
      <span className="text-warning-foreground">
        {win.missed > 0
          ? `窗口已关闭，错过 ${win.missed} 条，给 ClawBot 发任意消息恢复`
          : "窗口已关闭，给 ClawBot 发任意消息恢复"}
      </span>
    );
  }
  return (
    <span>
      通知窗口还剩 {formatWindowRemaining(remainingMs)} · 已发 {win.sent}/{win.limit}
    </span>
  );
}

function WeixinBindPrompt({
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
          alt="微信绑定二维码"
          className="size-40 shrink-0 rounded-md border border-border bg-white p-2 [image-rendering:pixelated]"
        />
      )}
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <span className="text-muted-foreground">
          {expired
            ? `二维码已过期，请重新点击「${rebind ? "重新扫码" : "扫码绑定"}」。`
            : status.bindNeedsCode
              ? `请填写微信上显示的验证数字并提交${expireMs > 0 ? `（剩余 ${formatElapsed(remaining)}）` : ""}。`
              : `用微信扫描二维码完成绑定${expireMs > 0 ? `（剩余 ${formatElapsed(remaining)}）` : ""}。`}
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
              placeholder="输入微信上显示的数字"
              aria-label="微信验证数字"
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

function BindPrompt({ code, expireMs, bot }: { code: string; expireMs: number; bot: string }) {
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

function ChannelDialog({ editing, onClose }: { editing: NotifyChannel | null; onClose: () => void }) {
  const channels = useAppStore((s) => s.notifyChannels);
  const initialKind: ChannelKind = editing?.config.case ?? "telegram";
  const initialTg = editing?.config.case === "telegram" ? editing.config.value : undefined;
  const initialLark = editing?.config.case === "lark" ? editing.config.value : undefined;
  const initialWeixin = editing?.config.case === "weixin" ? editing.config.value : undefined;
  const initialWebhook = editing?.config.case === "webhook" ? editing.config.value : undefined;

  const [kind, setKind] = useState<ChannelKind>(initialKind);
  const [title, setTitle] = useState(editing?.title ?? "");
  const [events, setEvents] = useState<NoticeKind[]>(() => (editing ? [...editing.events] : [...DEFAULT_EVENTS]));
  const [inputDelaySeconds, setInputDelaySeconds] = useState(editing ? editing.inputDelaySeconds : DEFAULT_INPUT_DELAY);
  const [allowInbound, setAllowInbound] = useState(editing ? editing.allowInbound : true);

  // Telegram fields
  const [botToken, setBotToken] = useState("");
  const [proxyUrl, setProxyUrl] = useState(initialTg?.proxyUrl ?? "");
  const [tgApiBase, setTgApiBase] = useState(initialTg?.apiBase ?? "");

  // Feishu / Lark fields
  const [appId, setAppId] = useState(initialLark?.appId ?? "");
  const [appSecret, setAppSecret] = useState("");
  const [larkApiBase, setLarkApiBase] = useState(initialLark?.apiBase ?? "");

  // WeChat fields
  const [fallbackChannel, setFallbackChannel] = useState(initialWeixin?.fallbackChannel ?? "");
  const [wxApiBase, setWxApiBase] = useState(initialWeixin?.apiBase ?? "");

  // Webhook fields
  const [preset, setPreset] = useState<WebhookPreset>(
    initialWebhook && initialWebhook.preset !== WebhookPreset.UNSPECIFIED
      ? initialWebhook.preset
      : WebhookPreset.SERVERCHAN,
  );
  const [webhookUrl, setWebhookUrl] = useState("");
  const [signSecret, setSignSecret] = useState("");
  const [headersText, setHeadersText] = useState(initialWebhook ? formatHeaders(initialWebhook.headers) : "");
  const [bodyTemplate, setBodyTemplate] = useState(initialWebhook?.bodyTemplate ?? "");

  const [saving, setSaving] = useState(false);

  const toggleEvent = (ev: NoticeKind, checked: boolean) => {
    setEvents((prev) => {
      const next = new Set(prev);
      if (checked) next.add(ev);
      else next.delete(ev);
      return NOTICE_KINDS.map((k) => k.value).filter((k) => next.has(k));
    });
  };

  const submit = async (e: FormEvent) => {
    e.preventDefault();
    let config: NotifyChannel["config"];
    if (kind === "telegram") {
      config = {
        case: "telegram",
        value: create(TelegramConfigSchema, {
          botToken: botToken.trim(),
          proxyUrl: proxyUrl.trim(),
          apiBase: tgApiBase.trim(),
        }),
      };
    } else if (kind === "lark") {
      config = {
        case: "lark",
        value: create(LarkConfigSchema, {
          appId: appId.trim(),
          appSecret: appSecret.trim(),
          apiBase: larkApiBase.trim(),
        }),
      };
    } else if (kind === "weixin") {
      config = {
        case: "weixin",
        value: create(WeixinConfigSchema, {
          fallbackChannel,
          apiBase: wxApiBase.trim(),
        }),
      };
    } else {
      let headers: Record<string, string> = {};
      if (preset === WebhookPreset.CUSTOM) {
        const parsed = parseHeaders(headersText);
        if (!parsed) {
          toast("请求头格式有误", "每行请按 Name: Value 填写", { tone: "error" });
          return;
        }
        headers = parsed;
      }
      const needsSign = preset === WebhookPreset.LARK_BOT || preset === WebhookPreset.DINGTALK;
      config = {
        case: "webhook",
        value: create(WebhookConfigSchema, {
          preset,
          url: webhookUrl.trim(),
          headers,
          bodyTemplate: preset === WebhookPreset.CUSTOM ? bodyTemplate : "",
          signSecret: needsSign ? signSecret.trim() : "",
        }),
      };
    }

    const channel = create(NotifyChannelSchema, {
      name: editing?.name ?? "",
      title: title.trim(),
      enabled: editing ? editing.enabled : true,
      events,
      inputDelaySeconds,
      allowInbound: kind === "webhook" ? false : allowInbound,
      config,
    });

    setSaving(true);
    const res = await attempt("无法保存通知渠道", async () =>
      editing ? (await hub.notify.updateChannel({ channel })).channel : (await hub.notify.createChannel({ channel })).channel,
    );
    setSaving(false);
    if (res) onClose();
  };

  const selectedPreset = presetInfo(preset);
  const showSignSecret = preset === WebhookPreset.LARK_BOT || preset === WebhookPreset.DINGTALK;
  const showCustomWebhook = preset === WebhookPreset.CUSTOM;
  const fallbackOptions = [
    { value: "", label: "不转发" },
    ...channels
      .filter((c) => c.config.case !== "weixin" && c.name !== editing?.name)
      .map((c) => ({ value: c.name, label: c.title ? `${c.title} · ${channelKindLabel(c)}` : channelKindLabel(c) })),
  ];

  return (
    <Dialog open onOpenChange={(open) => !open && !saving && onClose()}>
      <DialogPopup className="sm:max-w-lg">
        <form onSubmit={(e) => void submit(e)} className="flex min-h-0 flex-1 flex-col">
          <DialogHeader>
            <DialogTitle>{editing ? "编辑通知渠道" : "添加通知渠道"}</DialogTitle>
            <DialogDescription>
              {kind === "weixin"
                ? "保存后点击「扫码绑定」用微信扫码登录。"
                : "保存时会校验机器人凭据；凭据字段留空表示不修改。"}
            </DialogDescription>
          </DialogHeader>
          <DialogPanel>
            <div className="flex flex-col gap-4">
              <div className="flex flex-col gap-1.5">
                <span className="font-medium text-xs">渠道类型</span>
                <Segmented<ChannelKind> value={kind} onValueChange={setKind} disabled={editing !== null}>
                  <SegmentedItem value="telegram">Telegram</SegmentedItem>
                  <SegmentedItem value="lark">飞书</SegmentedItem>
                  <SegmentedItem value="weixin">微信</SegmentedItem>
                  <SegmentedItem value="webhook">Webhook</SegmentedItem>
                </Segmented>
              </div>

              <label className="flex flex-col gap-1.5">
                <span className="font-medium text-xs">名称</span>
                <Input
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder={
                    kind === "telegram"
                      ? "个人 Telegram"
                      : kind === "lark"
                        ? "飞书机器人"
                        : kind === "weixin"
                          ? "个人微信"
                          : selectedPreset.label
                  }
                />
              </label>

              {kind === "telegram" && (
                <>
                  <label className="flex flex-col gap-1.5">
                    <span className="font-medium text-xs">Bot Token</span>
                    <Input
                      type="password"
                      autoComplete="off"
                      value={botToken}
                      onChange={(e) => setBotToken(e.target.value)}
                      placeholder={initialTg?.hasBotToken ? "已设置，留空不改" : "从 @BotFather 获取的 Token"}
                      className="font-mono"
                    />
                  </label>
                  <Collapsible defaultOpen={Boolean(initialTg?.proxyUrl || initialTg?.apiBase)}>
                    <CollapsibleTrigger className="flex items-center gap-1 text-muted-foreground text-xs hover:text-foreground [&[data-panel-open]>svg]:rotate-90">
                      <ChevronRightIcon className="size-3.5 transition-transform" />
                      高级
                    </CollapsibleTrigger>
                    <CollapsiblePanel>
                      <div className="flex flex-col gap-3 pt-3">
                        <label className="flex flex-col gap-1.5">
                          <span className="font-medium text-xs">代理地址</span>
                          <Input
                            value={proxyUrl}
                            onChange={(e) => setProxyUrl(e.target.value)}
                            placeholder="http://127.0.0.1:7890 或 socks5://127.0.0.1:1080"
                            className="font-mono"
                          />
                          <span className="text-muted-foreground text-xs">支持 http、https、socks5 代理，留空直连。</span>
                        </label>
                        <label className="flex flex-col gap-1.5">
                          <span className="font-medium text-xs">API 地址</span>
                          <Input
                            value={tgApiBase}
                            onChange={(e) => setTgApiBase(e.target.value)}
                            placeholder="https://api.telegram.org"
                            className="font-mono"
                          />
                          <span className="text-muted-foreground text-xs">自建反代地址，留空使用官方地址。</span>
                        </label>
                      </div>
                    </CollapsiblePanel>
                  </Collapsible>
                </>
              )}

              {kind === "lark" && (
                <>
                  <label className="flex flex-col gap-1.5">
                    <span className="font-medium text-xs">App ID</span>
                    <Input
                      value={appId}
                      onChange={(e) => setAppId(e.target.value)}
                      placeholder="cli_xxxxxxxxxxxx"
                      className="font-mono"
                    />
                  </label>
                  <label className="flex flex-col gap-1.5">
                    <span className="font-medium text-xs">App Secret</span>
                    <Input
                      type="password"
                      autoComplete="off"
                      value={appSecret}
                      onChange={(e) => setAppSecret(e.target.value)}
                      placeholder={initialLark?.hasAppSecret ? "已设置，留空不改" : "应用凭证 App Secret"}
                      className="font-mono"
                    />
                  </label>
                  <label className="flex flex-col gap-1.5">
                    <span className="font-medium text-xs">开放平台地址</span>
                    <Input
                      value={larkApiBase}
                      onChange={(e) => setLarkApiBase(e.target.value)}
                      placeholder="https://open.feishu.cn"
                      className="font-mono"
                    />
                    <span className="text-muted-foreground text-xs">
                      国内飞书留空（默认 https://open.feishu.cn），海外 Lark 填 https://open.larksuite.com。
                    </span>
                  </label>
                  <div className="flex flex-col gap-1.5 rounded-lg border border-border bg-muted/40 px-3 py-2.5 text-muted-foreground text-xs">
                    <span className="font-medium text-foreground">飞书开放平台配置步骤</span>
                    <ol className="flex list-decimal flex-col gap-1 ps-4">
                      <li>创建企业自建应用，开启机器人能力；</li>
                      <li>
                        开通权限：<code className="font-mono text-foreground">im:message</code>、
                        <code className="font-mono text-foreground">im:message:send_as_bot</code>，以及读取单聊消息的权限；
                      </li>
                      <li>
                        事件订阅选“使用长连接接收事件”，添加{" "}
                        <code className="font-mono text-foreground">im.message.receive_v1</code>；
                      </li>
                      <li>回调订阅同样选长连接，添加卡片回传交互；</li>
                      <li>发布版本。</li>
                    </ol>
                  </div>
                </>
              )}

              {kind === "weixin" && (
                <>
                  <div className="flex flex-col gap-1.5">
                    <span className="font-medium text-xs">兜底渠道</span>
                    <Select<string>
                      value={fallbackChannel}
                      onValueChange={(v) => setFallbackChannel(v ?? "")}
                      items={fallbackOptions}
                    >
                      <SelectTrigger size="sm" className="w-full" aria-label="兜底渠道">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectPopup align="start" alignItemWithTrigger={false}>
                        {fallbackOptions.map((o) => (
                          <SelectItem key={o.value} value={o.value}>
                            {o.label}
                          </SelectItem>
                        ))}
                      </SelectPopup>
                    </Select>
                    <span className="text-muted-foreground text-xs">微信通知窗口关闭时转发到此渠道。</span>
                  </div>

                  <Collapsible defaultOpen={Boolean(initialWeixin?.apiBase)}>
                    <CollapsibleTrigger className="flex items-center gap-1 text-muted-foreground text-xs hover:text-foreground [&[data-panel-open]>svg]:rotate-90">
                      <ChevronRightIcon className="size-3.5 transition-transform" />
                      高级
                    </CollapsibleTrigger>
                    <CollapsiblePanel>
                      <div className="flex flex-col gap-3 pt-3">
                        <label className="flex flex-col gap-1.5">
                          <span className="font-medium text-xs">iLink 地址</span>
                          <Input
                            value={wxApiBase}
                            onChange={(e) => setWxApiBase(e.target.value)}
                            placeholder="https://ilinkai.weixin.qq.com"
                            className="font-mono"
                          />
                          <span className="text-muted-foreground text-xs">扫码登录入口地址，留空使用官方地址。</span>
                        </label>
                      </div>
                    </CollapsiblePanel>
                  </Collapsible>

                  <div className="flex flex-col gap-1 rounded-lg border border-border bg-muted/40 px-3 py-2.5 text-muted-foreground text-xs">
                    <span className="font-medium text-foreground">使用说明</span>
                    <p>
                      需先在手机微信里开通 ClawBot。机器人只能在你最近一次给它发消息后的 24 小时内发通知，每个窗口约
                      10 条；窗口关闭期间的通知会转到兜底渠道，下次你给它发消息时补发一条汇总。
                    </p>
                  </div>
                </>
              )}

              {kind === "webhook" && (
                <>
                  <div className="flex flex-col gap-1.5">
                    <span className="font-medium text-xs">预设</span>
                    <Select<WebhookPreset>
                      value={preset}
                      onValueChange={(v) => setPreset(v as WebhookPreset)}
                      items={WEBHOOK_PRESETS}
                    >
                      <SelectTrigger size="sm" className="w-full" aria-label="Webhook 预设">
                        <SelectValue />
                      </SelectTrigger>
                      <SelectPopup align="start" alignItemWithTrigger={false}>
                        {WEBHOOK_PRESETS.map((p) => (
                          <SelectItem key={p.value} value={p.value}>
                            {p.label}
                          </SelectItem>
                        ))}
                      </SelectPopup>
                    </Select>
                  </div>

                  <label className="flex flex-col gap-1.5">
                    <span className="font-medium text-xs">Webhook 地址</span>
                    <Input
                      autoComplete="off"
                      value={webhookUrl}
                      onChange={(e) => setWebhookUrl(e.target.value)}
                      placeholder={initialWebhook?.hasUrl ? "已设置，留空不改" : selectedPreset.urlPlaceholder}
                      className="font-mono"
                    />
                  </label>

                  {showSignSecret && (
                    <label className="flex flex-col gap-1.5">
                      <span className="font-medium text-xs">签名密钥（可选）</span>
                      <Input
                        type="password"
                        autoComplete="off"
                        value={signSecret}
                        onChange={(e) => setSignSecret(e.target.value)}
                        placeholder={
                          initialWebhook?.hasSignSecret ? "已设置，留空不改" : "机器人在安全设置里开启签名校验时填写"
                        }
                        className="font-mono"
                      />
                    </label>
                  )}

                  {showCustomWebhook && (
                    <>
                      <label className="flex flex-col gap-1.5">
                        <span className="font-medium text-xs">请求头（可选）</span>
                        <Textarea
                          rows={3}
                          value={headersText}
                          onChange={(e) => setHeadersText(e.target.value)}
                          placeholder={"Content-Type: application/json\nAuthorization: Bearer ..."}
                          className="min-h-20 font-mono text-xs"
                        />
                        <span className="text-muted-foreground text-xs">每行一项，格式为 Name: Value。</span>
                      </label>
                      <label className="flex flex-col gap-1.5">
                        <span className="font-medium text-xs">请求体模板</span>
                        <Textarea
                          rows={4}
                          value={bodyTemplate}
                          onChange={(e) => setBodyTemplate(e.target.value)}
                          placeholder={'{"title": {{json .Title}}, "body": {{json .Body}}}'}
                          className="min-h-24 font-mono text-xs"
                        />
                        <span className="text-muted-foreground text-xs">
                          Go text/template，可用字段：<code className="font-mono">.Kind</code>、
                          <code className="font-mono">.Title</code>、<code className="font-mono">.Body</code>、
                          <code className="font-mono">.Location</code>、<code className="font-mono">.URL</code>，内置{" "}
                          <code className="font-mono">json</code> 函数。
                        </span>
                      </label>
                    </>
                  )}
                </>
              )}

              <div className="flex flex-col gap-2 border-border/50 border-t pt-4">
                <span className="font-medium text-xs">推送事件</span>
                <div className="flex flex-col gap-2">
                  {NOTICE_KINDS.map((item) => (
                    <label key={item.value} className="flex cursor-pointer items-start gap-2.5 text-sm">
                      <Checkbox
                        checked={events.includes(item.value)}
                        onCheckedChange={(checked) => toggleEvent(item.value, checked)}
                        className="mt-0.5"
                      />
                      <span className="flex flex-col">
                        <span>{item.label}</span>
                        <span className="text-muted-foreground text-xs">{item.hint}</span>
                      </span>
                    </label>
                  ))}
                </div>
              </div>

              {events.includes(NoticeKind.INPUT) && (
                <div className="flex items-center justify-between gap-4">
                  <div className="flex flex-col">
                    <span className="font-medium text-xs">等你确认延迟（秒）</span>
                    <span className="text-muted-foreground text-xs">
                      提示未处理超过此时长才推送，0 表示立即推送。
                    </span>
                  </div>
                  <NumberField
                    value={inputDelaySeconds}
                    onValueChange={setInputDelaySeconds}
                    min={0}
                    max={3600}
                    aria-label="等你确认延迟秒数"
                  />
                </div>
              )}

              {kind !== "webhook" && (
                <div className="flex items-center justify-between gap-4 border-border/50 border-t pt-4">
                  <div className="flex flex-col">
                    <span className="font-medium text-xs">接受按钮和回复</span>
                    <span className="text-muted-foreground text-xs">
                      关闭后仅发通知，不接收 IM 里的按钮点击和引用回复。
                    </span>
                  </div>
                  <Switch checked={allowInbound} onCheckedChange={setAllowInbound} aria-label="接受按钮和回复" />
                </div>
              )}
            </div>
          </DialogPanel>
          <DialogFooter>
            <Button type="button" variant="outline" disabled={saving} onClick={onClose}>
              取消
            </Button>
            <Button type="submit" disabled={saving}>
              {saving ? "保存中…" : "保存"}
            </Button>
          </DialogFooter>
        </form>
      </DialogPopup>
    </Dialog>
  );
}
