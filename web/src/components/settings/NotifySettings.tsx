import { clone } from "@bufbuild/protobuf";
import { timestampMs } from "@bufbuild/protobuf/wkt";
import { InfoIcon, PlusIcon } from "lucide-react";
import { useEffect, useMemo, useState, type FormEvent } from "react";

import {
  NotifyChannelSchema,
  NotifyChannelState,
  type NotifyChannel,
  type NotifyPlugin,
} from "@trizano/proto/hub/v1/notify";

import { Alert, AlertDescription } from "~/components/ui/alert";
import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { confirm } from "~/components/ui/confirm";
import { Input } from "~/components/ui/input";
import { Switch } from "~/components/ui/switch";
import { getSetting } from "~/lib/settings";
import { hub } from "~/rpc/client";
import { storeEpoch, useAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";

import { BindPrompt, ChannelStatusBadge, QrBindPrompt, WindowStatus } from "./NotifyBindPrompts";
import { ChannelDialog, noticeKindLabel } from "./NotifyChannelDialog";
import { SettingsEmpty, SettingsRow, SettingsSection } from "./SettingsSection";

/** Notification channels configured on the current entry. */
export function NotifySettings() {
  const channels = useAppStore((s) => s.notifyChannels);
  const [plugins, setPlugins] = useState<NotifyPlugin[]>([]);
  const [pluginsLoading, setPluginsLoading] = useState(true);
  const [dialogOpen, setDialogOpen] = useState(false);
  const [editing, setEditing] = useState<NotifyChannel | null>(null);

  useEffect(() => {
    const epoch = storeEpoch();
    let cancelled = false;
    void attempt("无法读取通知渠道", async () => {
      const { channels: list } = await hub.notify.listChannels({});
      if (epoch === storeEpoch()) useAppStore.setState({ notifyChannels: list });
    });
    void (async () => {
      const res = await attempt("无法读取通知插件", () => hub.notify.listPlugins({}));
      if (cancelled) return;
      if (res) setPlugins(res.plugins);
      setPluginsLoading(false);
    })();
    return () => {
      cancelled = true;
    };
  }, []);

  const pluginsByName = useMemo(() => new Map(plugins.map((p) => [p.name, p])), [plugins]);

  const upsertPlugin = (plugin: NotifyPlugin) => {
    setPlugins((prev) => {
      const idx = prev.findIndex((p) => p.name === plugin.name);
      return idx >= 0 ? prev.map((p, i) => (i === idx ? plugin : p)) : [...prev, plugin];
    });
  };

  const removePlugin = (name: string) => {
    setPlugins((prev) => prev.filter((p) => p.name !== name));
  };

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
            <ChannelRow
              key={channel.name}
              channel={channel}
              plugin={pluginsByName.get(channel.plugin)}
              onEdit={() => openEdit(channel)}
            />
          ))
        )}
      </SettingsSection>

      <CustomPluginsSection
        plugins={plugins.filter((p) => !p.official)}
        onInstalled={upsertPlugin}
        onRemoved={removePlugin}
      />

      {dialogOpen && (
        <ChannelDialog
          key={editing?.name ?? "__new__"}
          editing={editing}
          plugins={plugins}
          pluginsLoading={pluginsLoading}
          onPluginInstalled={upsertPlugin}
          onClose={() => setDialogOpen(false)}
        />
      )}
    </div>
  );
}

function ChannelRow({
  channel,
  plugin,
  onEdit,
}: {
  channel: NotifyChannel;
  plugin?: NotifyPlugin;
  onEdit: () => void;
}) {
  const caps = plugin?.capabilities;
  const canReceive = Boolean(caps?.receive);
  const canBindQr = Boolean(caps?.bindQr);
  const hasWindow = Boolean(caps?.window);
  const needsBind = canReceive || canBindQr;

  const [toggling, setToggling] = useState(false);
  const [testing, setTesting] = useState(false);
  const [startingBind, setStartingBind] = useState(false);

  // The code or QR StartBinding issued comes back in the channel's status, through NotifyChannelsChanged.
  const codeBind = canReceive && !canBindQr && !channel.binding ? channel.status : undefined;
  const hasQrBind =
    canBindQr && Boolean(channel.status && (channel.status.bindQrPng.length > 0 || channel.status.bindNeedsCode));
  const canBind = needsBind && (!channel.binding || (canBindQr && channel.status?.state === NotifyChannelState.ERROR));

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
  if (needsBind) {
    meta.push(channel.binding ? `已绑定 ${channel.binding.displayName || channel.binding.userId}` : "未绑定");
  }
  if (canReceive && !channel.allowInbound) meta.push("仅通知");
  const eventLabels = channel.events.map(noticeKindLabel).filter(Boolean);
  if (eventLabels.length > 0) meta.push(eventLabels.join("、"));

  return (
    <SettingsRow
      id={`notify-${channel.name.replaceAll("/", "-")}`}
      title={
        <>
          <span className="truncate">{channel.title}</span>
          <Badge variant="outline">{plugin?.title || channel.plugin}</Badge>
          <ChannelStatusBadge channel={channel} />
        </>
      }
      description={
        <div className="flex flex-col gap-0.5">
          {meta.length > 0 && <span>{meta.join(" · ")}</span>}
          {hasWindow && (!needsBind || channel.binding) && <WindowStatus window={channel.status?.window} />}
          {channel.status?.error && <span className="text-destructive-foreground">{channel.status.error}</span>}
        </div>
      }
      control={
        <div className="flex flex-wrap items-center gap-2">
          {canBind && (
            <Button size="xs" variant="outline" disabled={startingBind} onClick={() => void startBind()}>
              {startingBind ? "生成中…" : canBindQr ? (channel.binding ? "重新扫码" : "扫码绑定") : "绑定"}
            </Button>
          )}
          <Button
            size="xs"
            variant="outline"
            disabled={testing || (needsBind && !channel.binding)}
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
      {codeBind?.bindCode && (
        <BindPrompt code={codeBind.bindCode} expireMs={timestampMs(codeBind.bindExpireTime!)} bot={channel.bot} />
      )}
      {hasQrBind && channel.status && (
        <QrBindPrompt channelName={channel.name} status={channel.status} rebind={Boolean(channel.binding)} />
      )}
    </SettingsRow>
  );
}

function CustomPluginsSection({
  plugins,
  onInstalled,
  onRemoved,
}: {
  plugins: NotifyPlugin[];
  onInstalled: (plugin: NotifyPlugin) => void;
  onRemoved: (name: string) => void;
}) {
  const [path, setPath] = useState("");
  const [adding, setAdding] = useState(false);
  const [removing, setRemoving] = useState<string | null>(null);

  const add = async (e: FormEvent) => {
    e.preventDefault();
    const trimmed = path.trim();
    if (!trimmed) return;
    setAdding(true);
    const res = await attempt("无法添加插件", () =>
      hub.notify.installPlugin({ source: { case: "path", value: trimmed } }),
    );
    setAdding(false);
    if (res?.plugin) {
      onInstalled(res.plugin);
      setPath("");
      toast("已添加插件", res.plugin.title || res.plugin.name, { tone: "success" });
    }
  };

  const remove = async (plugin: NotifyPlugin) => {
    const yes =
      !getSetting("confirmDelete") ||
      (await confirm({
        title: `移除自定义插件「${plugin.title || plugin.name}」？`,
        description: "移除后将不再在列表中显示该插件；正在使用它的渠道需先删除。",
        action: "移除",
        destructive: true,
      }));
    if (!yes) return;
    setRemoving(plugin.name);
    const res = await attempt("无法移除插件", () => hub.notify.removePlugin({ name: plugin.name }));
    setRemoving(null);
    if (res) onRemoved(plugin.name);
  };

  return (
    <SettingsSection
      id="notify-custom-plugins"
      title="自定义插件"
      description="填写入口所在机器上的可执行文件路径，添加第三方通知渠道插件。"
    >
      <div className="px-3 py-3 sm:px-4">
        <form onSubmit={(e) => void add(e)} className="flex items-center gap-2">
          <Input
            value={path}
            onChange={(e) => setPath(e.target.value)}
            placeholder="/path/to/trizano-notify-custom"
            aria-label="自定义插件路径"
            className="flex-1 font-mono"
          />
          <Button type="submit" size="sm" variant="outline" disabled={adding || !path.trim()}>
            {adding ? "添加中…" : "添加"}
          </Button>
        </form>
      </div>
      {plugins.map((plugin) => (
        <SettingsRow
          key={plugin.name}
          id={`notify-plugin-${plugin.name}`}
          title={
            <>
              <span className="truncate">{plugin.title || plugin.name}</span>
              <Badge variant="secondary" className="font-mono font-normal text-muted-foreground">
                {plugin.name}
              </Badge>
              {plugin.version && (
                <span className="font-mono font-normal text-muted-foreground text-xs">{plugin.version}</span>
              )}
            </>
          }
          description={<code className="break-all font-mono">{plugin.path}</code>}
          control={
            <Button
              size="xs"
              variant="ghost"
              className="text-destructive-foreground"
              disabled={removing === plugin.name}
              onClick={() => void remove(plugin)}
            >
              {removing === plugin.name ? "移除中…" : "移除"}
            </Button>
          }
        />
      ))}
    </SettingsSection>
  );
}
