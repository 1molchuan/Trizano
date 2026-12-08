import { create } from "@bufbuild/protobuf";
import { ArrowLeftIcon, ChevronRightIcon, DownloadIcon } from "lucide-react";
import { useMemo, useState, type FormEvent } from "react";

import {
  NoticeKind,
  NotifyChannelSchema,
  NotifyFieldType,
  type NotifyChannel,
  type NotifyField,
  type NotifyPlugin,
} from "@trizano/proto/hub/v1/notify";

import { Markdown } from "~/components/Markdown";
import { Badge } from "~/components/ui/badge";
import { Button } from "~/components/ui/button";
import { Checkbox } from "~/components/ui/checkbox";
import { Collapsible, CollapsiblePanel, CollapsibleTrigger } from "~/components/ui/collapsible";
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
import { Select, SelectItem, SelectPopup, SelectTrigger, SelectValue } from "~/components/ui/select";
import { Spinner } from "~/components/ui/spinner";
import { Switch } from "~/components/ui/switch";
import { Textarea } from "~/components/ui/textarea";
import { hub } from "~/rpc/client";
import { useAppStore } from "~/state/store";
import { attempt, toast } from "~/state/toast";

export const NOTICE_KINDS: { value: NoticeKind; label: string; hint: string }[] = [
  { value: NoticeKind.INPUT, label: "等你确认", hint: "权限审批、提问、计划确认" },
  { value: NoticeKind.COMPLETED, label: "已完成", hint: "会话正常结束一轮" },
  { value: NoticeKind.FAILED, label: "失败", hint: "会话运行出错" },
];

const DEFAULT_EVENTS: NoticeKind[] = [NoticeKind.INPUT, NoticeKind.COMPLETED, NoticeKind.FAILED];
const DEFAULT_INPUT_DELAY = 10;

export function noticeKindLabel(kind: NoticeKind): string {
  return NOTICE_KINDS.find((k) => k.value === kind)?.label ?? "";
}

function isFieldVisible(field: NotifyField, values: Record<string, string>): boolean {
  if (!field.showIfKey) return true;
  return field.showIfValues.includes(values[field.showIfKey] ?? "");
}

function initialFieldValues(plugin: NotifyPlugin, editing: NotifyChannel | null): Record<string, string> {
  const out: Record<string, string> = {};
  for (const field of plugin.fields) {
    if (field.type === NotifyFieldType.SECRET) {
      out[field.key] = "";
    } else if (editing && field.key in editing.values) {
      out[field.key] = editing.values[field.key]!;
    } else if (field.defaultValue) {
      out[field.key] = field.defaultValue;
    } else if (field.type === NotifyFieldType.SELECT && field.options.length > 0) {
      out[field.key] = field.options[0]!.value;
    } else {
      out[field.key] = "";
    }
  }
  return out;
}

/** Create or edit a notification channel using its plugin's form descriptor. */
export function ChannelDialog({
  editing,
  plugins,
  pluginsLoading,
  onPluginInstalled,
  onClose,
}: {
  editing: NotifyChannel | null;
  plugins: NotifyPlugin[];
  pluginsLoading: boolean;
  onPluginInstalled: (plugin: NotifyPlugin) => void;
  onClose: () => void;
}) {
  const pluginsByName = useMemo(() => new Map(plugins.map((p) => [p.name, p])), [plugins]);
  const [selectedName, setSelectedName] = useState<string | null>(editing ? editing.plugin : null);
  const [downloading, setDownloading] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);

  const selectedPlugin = selectedName ? pluginsByName.get(selectedName) : undefined;
  const busy = saving || downloading !== null;

  const downloadPlugin = async (name: string) => {
    setDownloading(name);
    const res = await attempt("无法下载插件", () =>
      hub.notify.installPlugin({ source: { case: "name", value: name } }),
    );
    setDownloading(null);
    if (res?.plugin) {
      onPluginInstalled(res.plugin);
      setSelectedName(res.plugin.name);
    }
  };

  return (
    <Dialog open onOpenChange={(open) => !open && !busy && onClose()}>
      <DialogPopup className="sm:max-w-lg">
        {selectedName === null ? (
          <>
            <DialogHeader>
              <DialogTitle>选择通知插件</DialogTitle>
              <DialogDescription>选择一个通知渠道插件；官方插件可按需下载。</DialogDescription>
            </DialogHeader>
            <DialogPanel>
              {pluginsLoading && plugins.length === 0 ? (
                <div className="flex items-center justify-center gap-2 py-8 text-muted-foreground text-sm">
                  <Spinner className="size-4" />
                  正在加载插件…
                </div>
              ) : plugins.length === 0 ? (
                <p className="py-8 text-center text-muted-foreground text-sm">暂无可用插件</p>
              ) : (
                <div className="flex flex-col divide-y divide-border/50 rounded-lg border border-border/60">
                  {plugins.map((plugin) =>
                    plugin.installed ? (
                      <button
                        key={plugin.name}
                        type="button"
                        disabled={downloading !== null}
                        onClick={() => setSelectedName(plugin.name)}
                        className="flex cursor-pointer items-center justify-between gap-3 px-3 py-2.5 text-left transition-colors hover:bg-muted/50 disabled:pointer-events-none disabled:opacity-60"
                      >
                        <div className="flex min-w-0 flex-col gap-0.5">
                          <div className="flex items-center gap-1.5 font-medium text-sm">
                            <span className="truncate">{plugin.title || plugin.name}</span>
                            {!plugin.official && <Badge variant="secondary">自定义</Badge>}
                            {plugin.version && (
                              <span className="font-mono font-normal text-muted-foreground text-xs">{plugin.version}</span>
                            )}
                          </div>
                        </div>
                        <ChevronRightIcon className="size-4 shrink-0 text-muted-foreground" />
                      </button>
                    ) : (
                      <div key={plugin.name} className="flex items-center justify-between gap-3 px-3 py-2.5">
                        <div className="flex min-w-0 flex-col gap-0.5">
                          <span className="truncate font-medium text-sm">{plugin.title || plugin.name}</span>
                          {plugin.description && (
                            <span className="line-clamp-2 text-muted-foreground text-xs">{plugin.description}</span>
                          )}
                        </div>
                        <Button
                          size="xs"
                          variant="outline"
                          disabled={downloading !== null}
                          onClick={() => void downloadPlugin(plugin.name)}
                          className="shrink-0"
                        >
                          {downloading === plugin.name ? (
                            <>
                              <Spinner className="size-3" />
                              下载中…
                            </>
                          ) : (
                            <>
                              <DownloadIcon className="size-3.5" />
                              下载插件
                            </>
                          )}
                        </Button>
                      </div>
                    ),
                  )}
                </div>
              )}
            </DialogPanel>
            <DialogFooter>
              <Button type="button" variant="outline" disabled={downloading !== null} onClick={onClose}>
                取消
              </Button>
            </DialogFooter>
          </>
        ) : !selectedPlugin || !selectedPlugin.installed ? (
          <>
            <DialogHeader>
              <DialogTitle>{editing ? "编辑通知渠道" : "添加通知渠道"}</DialogTitle>
            </DialogHeader>
            <DialogPanel>
              {pluginsLoading ? (
                <div className="flex items-center justify-center gap-2 py-8 text-muted-foreground text-sm">
                  <Spinner className="size-4" />
                  正在加载插件…
                </div>
              ) : selectedPlugin ? (
                <div className="flex items-center justify-between gap-3 rounded-lg border border-border bg-muted/40 px-3 py-3 text-sm">
                  <span className="text-muted-foreground">
                    插件「{selectedPlugin.title || selectedPlugin.name}」尚未安装，请先下载。
                  </span>
                  <Button
                    size="xs"
                    variant="outline"
                    disabled={downloading !== null}
                    onClick={() => void downloadPlugin(selectedPlugin.name)}
                    className="shrink-0"
                  >
                    {downloading === selectedPlugin.name ? (
                      <>
                        <Spinner className="size-3" />
                        下载中…
                      </>
                    ) : (
                      <>
                        <DownloadIcon className="size-3.5" />
                        下载插件
                      </>
                    )}
                  </Button>
                </div>
              ) : (
                <p className="py-6 text-center text-muted-foreground text-sm">未找到插件「{selectedName}」。</p>
              )}
            </DialogPanel>
            <DialogFooter>
              {!editing && (
                <Button
                  type="button"
                  variant="ghost"
                  className="me-auto"
                  disabled={downloading !== null}
                  onClick={() => setSelectedName(null)}
                >
                  <ArrowLeftIcon className="size-3.5" />
                  更换插件
                </Button>
              )}
              <Button type="button" variant="outline" disabled={downloading !== null} onClick={onClose}>
                关闭
              </Button>
            </DialogFooter>
          </>
        ) : (
          <ChannelForm
            key={selectedPlugin.name}
            plugin={selectedPlugin}
            editing={editing}
            pluginsByName={pluginsByName}
            onChangePlugin={editing ? undefined : () => setSelectedName(null)}
            onSavingChange={setSaving}
            onClose={onClose}
          />
        )}
      </DialogPopup>
    </Dialog>
  );
}

function ChannelForm({
  plugin,
  editing,
  pluginsByName,
  onChangePlugin,
  onSavingChange,
  onClose,
}: {
  plugin: NotifyPlugin;
  editing: NotifyChannel | null;
  pluginsByName: Map<string, NotifyPlugin>;
  onChangePlugin?: () => void;
  onSavingChange: (saving: boolean) => void;
  onClose: () => void;
}) {
  const channels = useAppStore((s) => s.notifyChannels);
  const caps = plugin.capabilities;
  const canReceive = Boolean(caps?.receive);
  const canBindQr = Boolean(caps?.bindQr);
  const hasWindow = Boolean(caps?.window);
  const secretsSet = useMemo(() => new Set(editing?.secretsSet ?? []), [editing]);

  const [title, setTitle] = useState(editing?.title ?? "");
  const [values, setValues] = useState<Record<string, string>>(() => initialFieldValues(plugin, editing));
  const [fallbackChannel, setFallbackChannel] = useState(editing?.fallbackChannel ?? "");
  const [events, setEvents] = useState<NoticeKind[]>(() => (editing ? [...editing.events] : [...DEFAULT_EVENTS]));
  const [inputDelaySeconds, setInputDelaySeconds] = useState(editing ? editing.inputDelaySeconds : DEFAULT_INPUT_DELAY);
  const [allowInbound, setAllowInbound] = useState(editing ? editing.allowInbound : true);
  const [saving, setSaving] = useState(false);

  const visibleFields = plugin.fields.filter((f) => isFieldVisible(f, values));
  const basicFields = visibleFields.filter((f) => !f.advanced);
  const advancedFields = visibleFields.filter((f) => f.advanced);
  const hasSavedAdvanced =
    editing !== null &&
    plugin.fields.some(
      (f) => f.advanced && (Boolean(editing.values[f.key] && editing.values[f.key] !== f.defaultValue) || secretsSet.has(f.key)),
    );

  const fallbackOptions = [
    { value: "", label: "不转发" },
    ...channels
      .filter((c) => c.name !== editing?.name && !pluginsByName.get(c.plugin)?.capabilities?.window)
      .map((c) => {
        const pluginTitle = pluginsByName.get(c.plugin)?.title || c.plugin;
        return { value: c.name, label: c.title ? `${c.title} · ${pluginTitle}` : pluginTitle };
      }),
  ];

  const setField = (key: string, value: string) => {
    setValues((prev) => ({ ...prev, [key]: value }));
  };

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
    for (const field of visibleFields) {
      const isSecret = field.type === NotifyFieldType.SECRET;
      if (!field.required || (isSecret && secretsSet.has(field.key))) continue;
      if (!(values[field.key] ?? "").trim()) {
        toast("请填写必填项", field.label || field.key, { tone: "error" });
        return;
      }
    }

    const nextValues: Record<string, string> = {};
    for (const field of visibleFields) {
      const raw = values[field.key] ?? "";
      if (field.type === NotifyFieldType.SECRET) {
        const trimmed = raw.trim();
        if (trimmed) nextValues[field.key] = trimmed;
      } else if (field.type === NotifyFieldType.TEXT) {
        nextValues[field.key] = raw;
      } else {
        nextValues[field.key] = raw.trim();
      }
    }

    const channel = create(NotifyChannelSchema, {
      name: editing?.name ?? "",
      title: title.trim(),
      enabled: editing ? editing.enabled : true,
      events,
      inputDelaySeconds,
      allowInbound: canReceive ? allowInbound : false,
      plugin: plugin.name,
      values: nextValues,
      fallbackChannel: hasWindow ? fallbackChannel : "",
    });

    setSaving(true);
    onSavingChange(true);
    const res = await attempt("无法保存通知渠道", async () =>
      editing ? (await hub.notify.updateChannel({ channel })).channel : (await hub.notify.createChannel({ channel })).channel,
    );
    setSaving(false);
    onSavingChange(false);
    if (res) onClose();
  };

  return (
    <form onSubmit={(e) => void submit(e)} className="flex min-h-0 flex-1 flex-col">
      <DialogHeader>
        <DialogTitle>{editing ? "编辑通知渠道" : `添加 ${plugin.title || plugin.name}`}</DialogTitle>
        <DialogDescription>
          {canBindQr ? "保存后点击「扫码绑定」完成绑定。" : "保存时会校验配置；密钥字段留空表示不修改。"}
        </DialogDescription>
      </DialogHeader>
      <DialogPanel>
        <div className="flex flex-col gap-4">
          {plugin.description && (
            <div className="rounded-lg border border-border bg-muted/40 px-3 py-2.5">
              <Markdown text={plugin.description} className="text-muted-foreground text-xs" />
            </div>
          )}

          <label className="flex flex-col gap-1.5">
            <span className="font-medium text-xs">名称</span>
            <Input
              value={title}
              onChange={(e) => setTitle(e.target.value)}
              placeholder={plugin.title || plugin.name}
            />
          </label>

          {basicFields.map((field) => (
            <PluginFieldInput
              key={field.key}
              field={field}
              value={values[field.key] ?? ""}
              secretSet={secretsSet.has(field.key)}
              onChange={(v) => setField(field.key, v)}
            />
          ))}

          {hasWindow && (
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
              <span className="text-muted-foreground text-xs">回复窗口关闭期间的通知将转发到此渠道。</span>
            </div>
          )}

          {advancedFields.length > 0 && (
            <Collapsible defaultOpen={hasSavedAdvanced}>
              <CollapsibleTrigger className="flex items-center gap-1 text-muted-foreground text-xs hover:text-foreground [&[data-panel-open]>svg]:rotate-90">
                <ChevronRightIcon className="size-3.5 transition-transform" />
                高级
              </CollapsibleTrigger>
              <CollapsiblePanel>
                <div className="flex flex-col gap-3 pt-3">
                  {advancedFields.map((field) => (
                    <PluginFieldInput
                      key={field.key}
                      field={field}
                      value={values[field.key] ?? ""}
                      secretSet={secretsSet.has(field.key)}
                      onChange={(v) => setField(field.key, v)}
                    />
                  ))}
                </div>
              </CollapsiblePanel>
            </Collapsible>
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

          {canReceive && (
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
        {onChangePlugin && (
          <Button type="button" variant="ghost" className="me-auto" disabled={saving} onClick={onChangePlugin}>
            <ArrowLeftIcon className="size-3.5" />
            更换插件
          </Button>
        )}
        <Button type="button" variant="outline" disabled={saving} onClick={onClose}>
          取消
        </Button>
        <Button type="submit" disabled={saving}>
          {saving ? "保存中…" : "保存"}
        </Button>
      </DialogFooter>
    </form>
  );
}

function FieldLabel({ field }: { field: NotifyField }) {
  return (
    <span className="font-medium text-xs">
      {field.label || field.key}
      {field.required && <span className="ms-0.5 text-destructive-foreground">*</span>}
    </span>
  );
}

function PluginFieldInput({
  field,
  value,
  secretSet,
  onChange,
}: {
  field: NotifyField;
  value: string;
  secretSet: boolean;
  onChange: (value: string) => void;
}) {
  const isSecret = field.type === NotifyFieldType.SECRET;
  const needValue = field.required && !(isSecret && secretSet);

  switch (field.type) {
    case NotifyFieldType.SECRET:
      return (
        <label className="flex flex-col gap-1.5">
          <FieldLabel field={field} />
          <Input
            type="password"
            autoComplete="off"
            value={value}
            onChange={(e) => onChange(e.target.value)}
            placeholder={secretSet ? "已设置，留空不改" : field.placeholder}
            required={!field.advanced && needValue}
            className="font-mono"
          />
          {field.help && <span className="text-muted-foreground text-xs">{field.help}</span>}
        </label>
      );
    case NotifyFieldType.SELECT: {
      const items = field.options.map((o) => ({ value: o.value, label: o.label || o.value }));
      return (
        <div className="flex flex-col gap-1.5">
          <FieldLabel field={field} />
          <Select<string> value={value} onValueChange={(v) => onChange(v ?? "")} items={items}>
            <SelectTrigger size="sm" className="w-full" aria-label={field.label || field.key}>
              <SelectValue placeholder={field.placeholder} />
            </SelectTrigger>
            <SelectPopup align="start" alignItemWithTrigger={false}>
              {items.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectPopup>
          </Select>
          {field.help && <span className="text-muted-foreground text-xs">{field.help}</span>}
        </div>
      );
    }
    case NotifyFieldType.TEXT:
      return (
        <label className="flex flex-col gap-1.5">
          <FieldLabel field={field} />
          <Textarea
            rows={3}
            value={value}
            onChange={(e) => onChange(e.target.value)}
            placeholder={field.placeholder}
            required={!field.advanced && needValue}
            className="min-h-20 font-mono text-xs"
          />
          {field.help && <span className="text-muted-foreground text-xs">{field.help}</span>}
        </label>
      );
    default:
      return (
        <label className="flex flex-col gap-1.5">
          <FieldLabel field={field} />
          <Input
            value={value}
            onChange={(e) => onChange(e.target.value)}
            placeholder={field.placeholder}
            required={!field.advanced && needValue}
            className="font-mono"
          />
          {field.help && <span className="text-muted-foreground text-xs">{field.help}</span>}
        </label>
      );
  }
}
