package settingsui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/notify"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
)

// switchRow is a row of a device setting a switch turns on and off.
func (p *page) switchRow(id, title, desc string, st *settings.Setting[bool]) {
	p.row(row{id: id, title: title, desc: desc, setting: dev(p, st), toggle: true, control: func() { toggle(p.shell, of(st), title) }})
}

// selectRow is a row of a device setting a select chooses, its choices
// labeled in order.
func selectRow[T comparable](p *page, id, title, desc string, st *settings.Setting[T], labels ...string) {
	p.row(row{id: id, title: title, desc: desc, setting: dev(p, st), control: func() { selectOf(p.shell, of(st), choices(st.Choices, labels...), title) }})
}

// segmentedRow is a row of a device setting a segmented control chooses.
func segmentedRow[T comparable](p *page, id, title, desc string, st *settings.Setting[T], labels ...string) {
	p.row(row{id: id, title: title, desc: desc, setting: dev(p, st), control: func() { segmented(of(st), choices(st.Choices, labels...), title) }})
}

// numberRow and inputRow are rows of a number and of a text a field sets.
func (p *page) numberRow(id, title, desc string, st *settings.Setting[int]) {
	p.row(row{id: id, title: title, desc: desc, setting: dev(p, st), control: func() { number(st, st.Min, st.Max, title) }})
}

func (p *page) inputRow(id, title, desc string, st *settings.Setting[string], placeholder string) {
	p.row(row{id: id, title: title, desc: desc, setting: dev(p, st), control: func() { textField(p.shell, st.Get, st.Set, func() string { return placeholder }, title) }})
}

func general(p *page) {
	set := p.set
	p.section("", "通知", nil, func() {
		p.notifications()
		p.switchRow("in-app-notifications", "应用内通知", "窗口在前台时，别的会话完成、失败或等你确认时弹出提示。", set.InAppNotifications)
	})
	more := ui.NewSignal(false)
	// A link to one of the display switches opens them.
	p.reveal = func(id string) string {
		if strings.HasPrefix(id, "sidebar-show-") {
			more.Set(true)
		}
		return id
	}
	p.section("", "侧栏", nil, func() {
		selectRow(p, "sidebar-group", "侧栏分组", "侧栏列表的分组方式，也可在侧栏筛选菜单中切换。", set.SidebarGroup, "机器", "工作区", "时间", "状态")
		selectRow(p, "session-sort", "会话排序", "侧栏每个工作区里会话的顺序，命令面板里的会话同序。", set.SessionSort, "最近活动", "创建时间", "最近发消息")
		p.switchRow("hide-child-sessions", "隐藏子会话", "不在侧栏中展开或显示由主会话派生的子会话。", set.HideChildSessions)
		p.row(row{id: "sidebar-display", title: "显示项", desc: "会话行里显示的内容：时间、工作区、机器和分支。", control: func() {
			ui.Button("").Label("更多显示项").Style(theme.Outline, p.xs()).OnClick(func() { more.Set(!more.Peek()) }).Children(func() {
				ui.Text("更多显示项")
				icon.Of(icon.ChevronRight, 12).Style(s.Rotate(func() float32 {
					if more.Get() {
						return 90
					}
					return 0
				}), ui.Animate(&ui.Transition{Pose: true}))
			})
		}})
		ui.Show(more.Get, func() {
			selectRow(p, "sidebar-show-children", "展开的父会话先显示几个子会话", "运行中、待处理、失败、未读和当前打开的子会话另计。", set.SidebarShowChildren, "3", "5", "全部")
			p.switchRow("sidebar-show-time", "显示时间", "在侧栏会话行末尾显示最近活动时间。", set.SidebarShowTime)
			p.switchRow("sidebar-show-workspace", "显示工作区", "在侧栏会话行下方显示所属工作区。", set.SidebarShowWorkspace)
			p.switchRow("sidebar-show-machine", "显示机器", "在侧栏会话行下方显示所属机器。", set.SidebarShowMachine)
			p.switchRow("sidebar-show-branch", "显示分支", "在侧栏会话行下方显示 Git 分支。", set.SidebarShowBranch)
		})
	})
	p.section("", "确认", nil, func() {
		p.switchRow("confirm-archive", "归档前确认", "点会话行上的归档按钮后，要在 3 秒内再点一次才归档。", set.ConfirmArchive)
		p.switchRow("confirm-delete", "删除前确认", "删除会话、工作区或移除机器前先询问。", set.ConfirmDelete)
		p.switchRow("confirm-terminal-close", "关闭终端前确认", "关闭仍在运行的终端前先询问，其中运行的进程会被结束。", set.ConfirmTerminalClose)
	})
	p.section("", "显示", nil, func() {
		selectRow(p, "time-format", "时间格式", "消息、后台任务和归档的时间。", set.TimeFormat, "跟随系统", "12 小时", "24 小时")
	})
}

// notifyModes are the choices of the session notifications, and whether
// each wants the system's notifications (NOTIFY).
var notifyModes = []struct {
	value  settings.Notifications
	label  string
	system bool
}{
	{settings.NotifyOff, "关闭", false},
	{settings.NotifySystem, "系统通知", true},
	{settings.NotifySound, "提示音", false},
	{settings.NotifyBoth, "通知和提示音", true},
}

// notifications is the row of the session notifications
// (NotificationsRow): choosing a mode of system notifications asks for the
// permission, and falls back without it; a test tries the mode out. The
// modes mean what package notify does with them, the same in a browser
// and on a desktop.
func (p *page) notifications() {
	value := p.set.Notifications
	supported := notify.SystemSupported()
	perm := ui.NewSignal(permission())
	wantsSystem := func() bool { v := value.Get(); return v == settings.NotifySystem || v == settings.NotifyBoth }
	wantsSound := func() bool { v := value.Get(); return v == settings.NotifySound || v == settings.NotifyBoth }
	say := func(title, desc string, tone toast.Tone) {
		toast.Show(p.c, toast.Toast{Title: title, Description: desc, Tone: tone})
	}
	request := func(done func(string)) {
		requestPermission(p.c, func(got string) {
			perm.Set(got)
			done(got)
		})
	}
	choose := func(next settings.Notifications) {
		value.Set(next)
		if next != settings.NotifySystem && next != settings.NotifyBoth {
			return
		}
		request(func(got string) {
			if got == "granted" {
				return
			}
			if desktop {
				say("系统未允许 Trizano 发送通知", "请在系统通知设置中允许 Trizano 发送通知。", toast.Warning)
			} else {
				say("浏览器拒绝了通知权限", "可在浏览器地址栏网站权限中重新开启；提示音仍可正常使用。", toast.Warning)
			}
			if !desktop && next == settings.NotifyBoth {
				value.Set(settings.NotifySound)
			} else {
				value.Set(settings.NotifyOff)
			}
		})
	}
	test := func() {
		if wantsSound() {
			p.hooks.Beep()
		}
		if !wantsSystem() || !supported {
			if wantsSound() {
				say("已播放测试提示音", "", toast.Success)
			} else {
				say("当前环境不支持系统通知", "", toast.Warning)
			}
			return
		}
		send := func(got string) {
			if got != "granted" {
				say(pickText(desktop, "系统未允许通知权限", "尚未授予浏览器通知权限"), "", toast.Warning)
				return
			}
			p.hooks.Notify("Trizano 测试通知", "权限审批和对话完成提醒已就绪。", func(err error) { say("发送桌面通知失败", toast.Message(err), toast.Error) })
			say(pickText(desktop, "已发送系统测试通知", "已发送浏览器测试通知"), "", toast.Success)
		}
		if perm.Peek() == "default" {
			request(send)
		} else {
			send(perm.Peek())
		}
	}
	var modes []choice[settings.Notifications]
	for _, m := range notifyModes {
		modes = append(modes, choice[settings.Notifications]{value: m.value, label: m.label, disabled: m.system && !supported})
	}
	p.row(row{
		id: "notifications", title: "会话通知", setting: dev(p, value),
		desc: func() string {
			out := "会话需要权限确认、完成或失败时，窗口不在前台时发系统通知或放提示音。"
			switch {
			case !secure():
				out += "当前页面不是 HTTPS，浏览器不允许系统通知；提示音和应用内提示不受影响。"
			case !supported:
				out += "这个浏览器没有系统通知（iOS 上要先添加到主屏幕）；提示音和应用内提示不受影响。"
			case wantsSystem() && perm.Get() == "default":
				out += "尚未授予系统通知权限，点右侧按钮立即授权。"
			case wantsSystem() && perm.Get() == "denied":
				out += pickText(desktop, "系统已关闭 Trizano 的通知权限，请在系统设置中重新允许。", "浏览器已拒绝通知权限，请在浏览器地址栏网站权限中重新允许。")
			}
			return out
		},
		control: func() {
			ui.Show(func() bool { return wantsSystem() && supported && perm.Get() == "default" }, func() {
				ui.Button("授权通知").Style(theme.Outline, p.xs()).OnClick(func() {
					request(func(got string) {
						if got == "granted" {
							say("已开启系统通知", "", toast.Success)
						} else {
							say(pickText(desktop, "系统未允许通知权限", "浏览器拒绝了通知权限"), "", toast.Warning)
						}
					})
				})
			})
			ui.Show(func() bool { return value.Get() != settings.NotifyOff }, func() {
				ui.Button("").Label("测试").Style(theme.Ghost, p.xs()).OnClick(test).Children(func() {
					icon.Of(icon.BellRing, 14)
					ui.Text("测试")
				})
			})
			selectOf(p.shell, bridge(value.Get, choose), modes, "会话通知")
		},
	})
}

// pickText is yes when on holds, and no when it does not.
func pickText(on bool, yes, no string) string {
	if on {
		return yes
	}
	return no
}
