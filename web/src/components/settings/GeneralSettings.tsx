import { BellRingIcon } from "lucide-react";
import { useEffect, useState } from "react";

import { Button } from "~/components/ui/button";
import {
  desktopNotificationPermission,
  desktopNotify,
  desktopRequestNotificationPermission,
  isDesktop,
} from "~/lib/desktop";
import {
  playSound,
  supportsSystemNotifications,
  unlockSound,
  webNotificationPermission,
} from "~/lib/notifications";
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
          id="sidebar-group"
          title="侧栏分组"
          description="侧栏列表的分组方式，也可在侧栏筛选菜单中切换。"
          setting="sidebarGroup"
          control={
            <SettingSelect
              setting="sidebarGroup"
              options={[
                { value: "machine", label: "机器" },
                { value: "workspace", label: "工作区" },
                { value: "time", label: "时间" },
                { value: "status", label: "状态" },
              ]}
            />
          }
        />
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
                { value: "prompt", label: "最近发消息" },
              ]}
            />
          }
        />
        <SettingsRow
          id="hide-child-sessions"
          title="隐藏子会话"
          description="不在侧栏中展开或显示由主会话派生的子会话。"
          setting="hideChildSessions"
          control={<SettingSwitch setting="hideChildSessions" aria-label="隐藏子会话" />}
        />
        <SettingsRow
          id="sidebar-show-children"
          title="展开的父会话先显示几个子会话"
          description="运行中、待处理、失败、未读和当前打开的子会话另计。"
          setting="sidebarShowChildren"
          control={
            <SettingSelect
              setting="sidebarShowChildren"
              options={[
                { value: 3, label: "3" },
                { value: 5, label: "5" },
                { value: 0, label: "全部" },
              ]}
            />
          }
        />
        <SettingsRow
          id="sidebar-show-time"
          title="显示时间"
          description="在侧栏会话行末尾显示最近活动时间。"
          setting="sidebarShowTime"
          control={<SettingSwitch setting="sidebarShowTime" aria-label="显示时间" />}
        />
        <SettingsRow
          id="sidebar-show-workspace"
          title="显示工作区"
          description="在侧栏会话行下方显示所属工作区。"
          setting="sidebarShowWorkspace"
          control={<SettingSwitch setting="sidebarShowWorkspace" aria-label="显示工作区" />}
        />
        <SettingsRow
          id="sidebar-show-machine"
          title="显示机器"
          description="在侧栏会话行下方显示所属机器。"
          setting="sidebarShowMachine"
          control={<SettingSwitch setting="sidebarShowMachine" aria-label="显示机器" />}
        />
        <SettingsRow
          id="sidebar-show-branch"
          title="显示分支"
          description="在侧栏会话行下方显示 Git 分支。"
          setting="sidebarShowBranch"
          control={<SettingSwitch setting="sidebarShowBranch" aria-label="显示分支" />}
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
 * System notifications use the native desktop notification API via
 * `/_desktop/notify` (MyGo `mygo.NewNotification`) on Desktop, or the browser
 * Notification API on HTTPS Web pages (iOS Safari only has them once added to
 * the home screen).
 */
function NotificationsRow() {
  const value = useSetting("notifications");
  const desktop = isDesktop();
  const secure = desktop || window.isSecureContext;
  const supported = supportsSystemNotifications(desktop);
  const [permission, setPermission] = useState<NotificationPermission>(() =>
    desktop ? "granted" : webNotificationPermission(),
  );
  const wantsSystem = desktop ? value !== "off" : value === "system" || value === "both";
  const wantsSound = !desktop && (value === "sound" || value === "both");

  useEffect(() => {
    if (!desktop) {
      setPermission(webNotificationPermission());
      return;
    }
    let alive = true;
    void desktopNotificationPermission()
      .then((p) => {
        if (alive) setPermission(p);
      })
      .catch(() => {});
    return () => {
      alive = false;
    };
  }, [desktop]);

  const requestPermission = async (): Promise<NotificationPermission> => {
    const next = desktop ? await desktopRequestNotificationPermission() : await Notification.requestPermission();
    setPermission(next);
    return next;
  };

  const choose = async (next: DeviceSettings["notifications"]) => {
    setSetting("notifications", next);
    if (!desktop && (next === "sound" || next === "both")) unlockSound();
    const needsSystemPerm = desktop ? next !== "off" : NOTIFY.find((o) => o.value === next)!.system;
    if (!needsSystemPerm) return;
    const perm = await requestPermission();
    if (perm === "granted") return;
    toast(
      desktop ? "系统未允许 Trizano 发送通知" : "浏览器拒绝了通知权限",
      desktop ? "请在系统通知设置中允许 Trizano 发送通知。" : "可在浏览器地址栏网站权限中重新开启；提示音仍可正常使用。",
      { tone: "warning" },
    );
    setSetting("notifications", !desktop && next === "both" ? "sound" : "off");
  };

  const sendTest = async () => {
    if (wantsSound) {
      unlockSound();
      playSound("completed");
    }
    if (wantsSystem && supported) {
      let perm = permission;
      if (perm === "default") perm = await requestPermission();
      if (perm !== "granted") {
        toast(desktop ? "系统未允许通知权限" : "尚未授予浏览器通知权限", undefined, { tone: "warning" });
        return;
      }
      if (desktop) {
        try {
          await desktopNotify("Trizano 测试通知", "权限审批和对话完成提醒已就绪。", "test", value === "system");
          toast("已发送系统测试通知", undefined, { tone: "success" });
        } catch (err) {
          toast("发送桌面通知失败", err instanceof Error ? err.message : String(err), { tone: "error" });
        }
      } else {
        new Notification("Trizano 测试通知", {
          body: "权限审批和对话完成提醒已就绪。",
          tag: "trizano-test",
          icon: "/favicon.svg",
        });
        toast("已发送浏览器测试通知", undefined, { tone: "success" });
      }
      return;
    }
    if (wantsSound) toast("已播放测试提示音", undefined, { tone: "success" });
    else toast("当前环境不支持系统通知", undefined, { tone: "warning" });
  };

  return (
    <SettingsRow
      id="notifications"
      title="会话通知"
      description={
        <>
          会话需要权限确认、完成或失败时，窗口不在前台时发系统通知或放提示音。
          {!desktop && !secure
            ? "当前页面不是 HTTPS，浏览器不允许系统通知；提示音和应用内提示不受影响。"
            : !supported
              ? "这个浏览器没有系统通知（iOS 上要先添加到主屏幕）；提示音和应用内提示不受影响。"
              : wantsSystem && permission === "default"
                ? "尚未授予系统通知权限，点右侧按钮立即授权。"
                : wantsSystem && permission === "denied"
                  ? desktop
                    ? "系统已关闭 Trizano 的通知权限，请在系统设置中重新允许。"
                    : "浏览器已拒绝通知权限，请在浏览器地址栏网站权限中重新允许。"
                  : null}
        </>
      }
      setting="notifications"
      control={
        <div className="flex flex-wrap items-center justify-end gap-2">
          {wantsSystem && supported && permission === "default" && (
            <Button
              variant="outline"
              size="xs"
              onClick={() =>
                void requestPermission().then((perm) => {
                  if (perm === "granted") toast("已开启系统通知", undefined, { tone: "success" });
                  else toast(desktop ? "系统未允许通知权限" : "浏览器拒绝了通知权限", undefined, { tone: "warning" });
                })
              }
            >
              授权通知
            </Button>
          )}
          {value !== "off" && (
            <Button variant="ghost" size="xs" onClick={() => void sendTest()}>
              <BellRingIcon className="size-3.5" />
              测试
            </Button>
          )}
          <ChoiceSelect
            value={value}
            onValueChange={(v) => void choose(v)}
            options={NOTIFY.map((o) => ({ value: o.value, label: o.label, disabled: o.system && !supported }))}
            aria-label="会话通知"
          />
        </div>
      }
    />
  );
}
