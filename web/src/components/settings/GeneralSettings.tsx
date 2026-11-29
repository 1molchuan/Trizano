import { useSetting, setSetting, type DeviceSettings } from "~/lib/settings";
import { toast } from "~/state/toast";

import { ChoiceSelect, SettingSelect, SettingSwitch } from "./controls";
import { SettingsRow, SettingsSection } from "./SettingsSection";

const NOTIFY: { value: DeviceSettings["notifications"]; label: string; system: boolean }[] = [
  { value: "off", label: "关闭", system: false },
  { value: "system", label: "系统通知", system: true },
  { value: "sound", label: "提示音", system: false },
  { value: "both", label: "通知和提示音", system: true },
];

export function GeneralSettings() {
  return (
    <>
      <SettingsSection title="通知">
        <NotificationsRow />
        <SettingsRow
          id="in-app-notifications"
          title="应用内通知"
          description="窗口在前台时，别的会话完成、失败或等你确认时弹出提示。"
          setting="inAppNotifications"
          control={<SettingSwitch setting="inAppNotifications" aria-label="应用内通知" />}
        />
      </SettingsSection>
      <SettingsSection title="侧栏">
        <SettingsRow
          id="session-sort"
          title="会话排序"
          description="侧栏每个工作区里会话的顺序，命令面板里的会话同序。"
          setting="sessionSort"
          control={
            <SettingSelect
              setting="sessionSort"
              options={[
                { value: "activity", label: "最近活动" },
                { value: "created", label: "创建时间" },
              ]}
            />
          }
        />
        <SettingsRow
          id="running-shelf"
          title="进行中分组"
          description="在侧栏顶部列出所有机器上正在工作或等待确认的会话。"
          setting="runningShelf"
          control={<SettingSwitch setting="runningShelf" aria-label="进行中分组" />}
        />
      </SettingsSection>
      <SettingsSection title="确认">
        <SettingsRow
          id="confirm-archive"
          title="归档前确认"
          description="点会话行上的归档按钮后，要在 3 秒内再点一次才归档。"
          setting="confirmArchive"
          control={<SettingSwitch setting="confirmArchive" aria-label="归档前确认" />}
        />
        <SettingsRow
          id="confirm-delete"
          title="删除前确认"
          description="删除会话、工作区或移除机器前先询问。"
          setting="confirmDelete"
          control={<SettingSwitch setting="confirmDelete" aria-label="删除前确认" />}
        />
        <SettingsRow
          id="confirm-terminal-close"
          title="关闭终端前确认"
          description="关闭仍在运行的终端前先询问，其中运行的进程会被结束。"
          setting="confirmTerminalClose"
          control={<SettingSwitch setting="confirmTerminalClose" aria-label="关闭终端前确认" />}
        />
      </SettingsSection>
      <SettingsSection title="显示">
        <SettingsRow
          id="time-format"
          title="时间格式"
          description="消息、后台任务和归档的时间。"
          setting="timeFormat"
          control={
            <SettingSelect
              setting="timeFormat"
              options={[
                { value: "system", label: "跟随系统" },
                { value: "12h", label: "12 小时" },
                { value: "24h", label: "24 小时" },
              ]}
            />
          }
        />
      </SettingsSection>
    </>
  );
}

/**
 * System notifications need the browser's permission, asked in the click that
 * chose them, a secure page, and a browser that has them: iOS Safari has none
 * outside an app added to the home screen.
 */
function NotificationsRow() {
  const value = useSetting("notifications");
  const secure = window.isSecureContext;
  const supported = secure && "Notification" in window;

  const choose = async (next: DeviceSettings["notifications"]) => {
    setSetting("notifications", next);
    if (!NOTIFY.find((o) => o.value === next)!.system) return;
    if ((await Notification.requestPermission()) === "granted") return;
    toast("浏览器拒绝了通知权限", undefined, { tone: "warning" });
    setSetting("notifications", "off");
  };

  return (
    <SettingsRow
      id="notifications"
      title="会话通知"
      description={
        <>
          会话完成、失败或等你确认时，在窗口不在前台时发系统通知或放提示音。
          {!secure
            ? "当前页面不是 HTTPS，浏览器不允许系统通知；提示音和应用内提示不受影响。"
            : !supported && "这个浏览器没有系统通知（iOS 上要先添加到主屏幕）；提示音和应用内提示不受影响。"}
        </>
      }
      setting="notifications"
      control={
        <ChoiceSelect
          value={value}
          onValueChange={(v) => void choose(v)}
          options={NOTIFY.map((o) => ({ value: o.value, label: o.label, disabled: o.system && !supported }))}
          aria-label="会话通知"
        />
      }
    />
  );
}
