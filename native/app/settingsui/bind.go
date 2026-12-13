package settingsui

import (
	"context"
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/timeline/worklog"
	"github.com/1molchuan/trizano/native/app/toast"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// What a channel's row tells of it (NotifyBindPrompts): its state, its reply
// window, and the steps of binding it to the owner's chat.

// windowTick is how often the reply window's time left is told again, and
// countTick how often a binding's code counts down: the web's intervals.
const (
	windowTick = time.Minute
	countTick  = time.Second
)

var (
	// A prompt: mt-3 rounded-lg border bg-muted/40, text-xs; the code's px-3
	// py-2.5 gap-2, the QR code's p-3 gap-3, side by side from sm.
	promptBox  = s.Of(s.Margin(12, 0, 0, 0), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), theme.TextXS)
	codePrompt = s.Of(s.Gap(8), s.Padding(10, 12))
	qrPrompt   = s.Of(s.Gap(12), s.Padding(12))
	qrWide     = s.Of(s.Direction(s.Horizontal), s.Align(s.Start))
	qrNarrow   = s.Of(s.Direction(s.Vertical), s.Align(s.Stretch))
	// The command to send: font-mono text-sm in the foreground.
	bindCommand = s.Of(s.Grow(1), s.MinWidth(0), mono, theme.TextSM, s.TextColor(s.Palette.Text))
	// The QR code: size-40, rounded-md border bg-white p-2, its pixels square.
	qrBox  = s.Of(s.Width(160), s.Height(160), s.NoShrink(true), s.Padding(8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.White))
	qrSide = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(8))
	// The link to open on the phone: gap-1, underlined, in the foreground.
	phoneLink = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.AlignSelf(s.Start), s.Gap(4), s.Underline(true), s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer),
		s.Hover(s.TextColor(s.Palette.Accent)))
	// The number the phone shows: pt-1 gap-2; its field at most w-44.
	numberRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(4, 0, 0, 0))
	numberInput = s.Of(theme.Field, mono, s.Width(s.Fill), s.MaxWidth(176))
	warned      = s.TextColor(theme.WarningForeground)
)

// statusBadge is a channel's state (ChannelStatusBadge).
func (p *page) statusBadge(ch func() *hubv1.NotifyChannel) {
	st := func() hubv1.NotifyChannelState { return ch().GetStatus().GetState() }
	p.badge(func() string {
		switch st() {
		case hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY:
			return "正常"
		case hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING:
			return "连接中"
		case hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR:
			return "出错"
		}
		return "未启用"
	}, s.Dynamic(func() s.Attr {
		switch st() {
		case hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_READY:
			return theme.BadgeSuccess
		case hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING:
			return theme.BadgeInfo
		case hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_ERROR:
			return theme.BadgeError
		}
		return theme.BadgeSecondary
	}), func() {
		ui.Show(func() bool { return st() == hubv1.NotifyChannelState_NOTIFY_CHANNEL_STATE_CONNECTING }, func() { icon.Spinner(12, "连接中") })
	})
}

// clock is the time, told again every tick until the time until gives, and
// from where it starts as that changes.
func (p *page) clock(tick time.Duration, until func() time.Time) func() time.Time {
	now := ui.NewSignal(p.c.Now())
	stop := func() {}
	ui.OnCleanup(func() { stop() })
	var next func()
	next = func() {
		now.Set(p.c.Now())
		if now.Peek().Before(ui.Untrack(until)) {
			stop = p.c.After(tick, next)
		}
	}
	ui.Watch(until, func(time.Time, time.Time) {
		stop()
		next()
	})
	return now.Get
}

// secondsLeft are the whole seconds from now to until, none once past
// (useRemainingSeconds).
func secondsLeft(now, until time.Time) int {
	return max(0, int(math.Ceil(until.Sub(now).Seconds())))
}

// windowLeft is the time a reply window has left (formatWindowRemaining).
func windowLeft(d time.Duration) string {
	if h := d.Hours(); h >= 1 {
		return fmt.Sprintf("%d 小时", int(math.Round(h)))
	}
	return fmt.Sprintf("%d 分钟", max(1, int(math.Ceil(d.Minutes()))))
}

// windowStatus is the reply window of a bot that writes only within one
// (WindowStatus).
func (p *page) windowStatus(ch func() *hubv1.NotifyChannel) {
	win := func() *hubv1.NotifyWindow { return ch().GetStatus().GetWindow() }
	expire := func() time.Time { return win().GetExpireTime().AsTime() }
	now := p.clock(windowTick, expire)
	closed := func() bool {
		w := win()
		return !now().Before(expire()) || w.GetLimit() > 0 && w.GetSent() >= w.GetLimit() || w.GetMissed() > 0
	}
	ui.Text(func() string {
		w := win()
		switch {
		case w.GetExpireTime() == nil:
			return "已绑定，给机器人发一句话以打开通知窗口"
		case w.GetMissed() > 0:
			return fmt.Sprintf("窗口已关闭，错过 %d 条，给机器人发任意消息恢复", w.GetMissed())
		case closed():
			return "窗口已关闭，给机器人发任意消息恢复"
		}
		return fmt.Sprintf("通知窗口还剩 %s · 已发 %d/%d", windowLeft(expire().Sub(now())), w.GetSent(), w.GetLimit())
	}).Style(s.When(func() bool { return win().GetExpireTime() == nil || closed() }, warned))
}

// bindPrompt is the code to send a bot to bind it, as "/bind <code>", and
// the time left to (BindPrompt).
func (p *page) bindPrompt(ch func() *hubv1.NotifyChannel) {
	status := func() *hubv1.NotifyChannelStatus { return ch().GetStatus() }
	expire := func() time.Time { return status().GetBindExpireTime().AsTime() }
	now := p.clock(countTick, expire)
	left := func() int { return secondsLeft(now(), expire()) }
	command := func() string { return "/bind " + status().GetBindCode() }
	copied, copy := p.copier(copiedTime, func(error) {
		toast.Show(p.c, toast.Toast{Title: "复制失败", Description: "请手动复制绑定指令", Tone: toast.Error})
	})
	ui.Column().Style(promptBox, codePrompt).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Text(command).Style(bindCommand)
			ui.Button("").Label("复制绑定指令").Style(theme.Ghost, theme.ButtonIconXS).OnClick(func() { copy(ui.Untrack(command)) }).Children(func() {
				ui.Show(copied, func() { icon.Of(icon.Check, 14).Style(copiedOK) }, func() { icon.Of(icon.Copy, 14) })
			})
		})
		ui.Text(func() string {
			if left() == 0 {
				return "绑定码已过期，请重新点击「绑定」。"
			}
			to := "发给机器人"
			if bot := ch().GetBot(); bot != "" {
				to = "发给 " + bot + " "
			}
			return "把上面的消息" + to + "即可完成绑定（剩余 " + worklog.FormatElapsed(float64(left())) + "）。"
		}).Style(muted)
	})
}

// qrPrompt is the QR code to scan to bind a bot, then the number the phone
// shows to send, and the time left to (QrBindPrompt). rebind says the bot
// was bound before.
func (p *page) qrPrompt(ch func() *hubv1.NotifyChannel) {
	hub := p.act.Hub()
	status := func() *hubv1.NotifyChannelStatus { return ch().GetStatus() }
	expire := func() time.Time { return status().GetBindExpireTime().AsTime() }
	now := p.clock(countTick, expire)
	timed := func() bool { return status().GetBindExpireTime() != nil }
	left := func() int { return secondsLeft(now(), expire()) }
	expired := func() bool { return timed() && left() == 0 }
	remaining := func() string {
		if !timed() {
			return ""
		}
		return "（剩余 " + worklog.FormatElapsed(float64(left())) + "）"
	}
	code := ui.NewSignal("")
	submitting := ui.NewSignal(false)
	submit := func() {
		trimmed := strings.TrimSpace(code.Peek())
		if trimmed == "" {
			return
		}
		submitting.Set(true)
		p.attempt("提交验证数字失败", func(ctx context.Context) error {
			_, err := hub.Notify.SubmitBindingCode(ctx, &hubv1.SubmitBindingCodeRequest{Name: ui.Untrack(ch).GetName(), Code: trimmed})
			return err
		}, func(ok bool) {
			submitting.Set(false)
			if ok {
				code.Set("")
			}
		})
	}
	ui.Box().Style(promptBox, qrPrompt, pick(p.sm, qrWide, qrNarrow)).Children(func() {
		ui.DynamicOn(func() string { return string(status().GetBindQrPng()) }, func(png string) {
			if png == "" {
				return
			}
			bm, err := ui.DecodeBitmap([]byte(png))
			if err != nil {
				p.m.Report(err)
				return
			}
			ui.Box().Style(qrBox).Children(func() {
				ui.Image(bm.Pixelated()).Label("绑定二维码").Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})
		ui.Column().Style(qrSide).Children(func() {
			ui.Text(func() string {
				switch {
				case expired():
					return "二维码已过期，请重新点击「" + pickText(ch().GetBinding() != nil, "重新扫码", "扫码绑定") + "」。"
				case status().GetBindNeedsCode():
					return "请填写手机上显示的验证数字并提交" + remaining() + "。"
				}
				return "扫描二维码完成绑定" + remaining() + "。"
			}).Style(muted)
			ui.Show(func() bool { return status().GetBindQrUrl() != "" && !expired() }, func() {
				ui.Row().Style(phoneLink).Label("在手机上打开").OnClick(func() { p.c.OpenURL(status().GetBindQrUrl()) }).Children(func() {
					ui.Text("在手机上打开")
					icon.Of(icon.ExternalLink, 12)
				})
			})
			ui.Show(func() bool { return status().GetBindNeedsCode() && !expired() }, func() {
				ui.Row().Style(numberRow).Children(func() {
					ui.TextInput(code).Keyboard(ui.KeyboardNumber).Autofill(ui.AutofillOneTimeCode).Placeholder("输入显示的验证数字").OnSubmit(submit).
						Label("验证数字").Style(numberInput, p.field())
					ui.Button("").Label("提交").Style(theme.Primary, pick(p.sm, theme.ButtonSM, smNarrowGap)).
						Disabled(func() bool { return submitting.Get() || strings.TrimSpace(code.Get()) == "" }).OnClick(submit).
						Children(func() { ui.Text(func() string { return pickText(submitting.Get(), "提交中…", "提交") }) })
				})
			})
		})
	})
}
