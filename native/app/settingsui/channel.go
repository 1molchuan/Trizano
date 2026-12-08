package settingsui

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	hubv1 "github.com/1molchuan/trizano/server/gen/trizano/hub/v1"
)

// The dialog that adds or edits a channel (ChannelDialog): the plugin
// first, downloaded if need be, then the form its fields describe.

// defaultDelay is the seconds a new channel waits before telling of a
// prompt, and maxDelay the most it may wait (DEFAULT_INPUT_DELAY, the
// NumberField's max).
const defaultDelay, maxDelay = 10, 3600

var (
	// Loading: py-8 gap-2, text-sm muted, centered; nothing: py-8 (py-6).
	loadingBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.PaddingY(32), theme.TextSM, muted)
	noneWords  = s.Of(theme.TextSM, muted, s.TextAlign(s.Center))
	// The plugins: rounded-lg border-border/60, a line of border/50 between;
	// one px-3 py-2.5 gap-3, hovered on bg-muted/50, at 60% while another
	// downloads; its title font-medium text-sm.
	pluginList  = s.Of(s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.6)), s.Overflow(s.Clip))
	pluginRule  = s.Rule{Width: 1, Color: s.Palette.Border.Alpha(0.5)}
	pluginRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Padding(10, 12))
	pluginPick  = s.Of(pluginRow, s.Width(s.Fill), s.Height(s.Auto), s.Radius(0), s.BorderWidth(0), s.Background(s.Transparent), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Muted.Alpha(0.5))), s.Disabled(s.Opacity(0.6)))
	pluginHead  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.MinWidth(0), theme.TextSM, s.FontWeight(s.Medium))
	pluginWords = s.Of(s.Gap(2), s.MinWidth(0))
	pluginAbout = s.Of(theme.TextXS, muted, s.MaxLines(2))
	// A plugin not downloaded: rounded-lg border bg-muted/40 px-3 py-3, gap-3,
	// text-sm.
	missingBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12), s.Padding(12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)), theme.TextSM)
	// The form: gap-4. A field gap-1.5, its label font-medium text-xs, what
	// helps text-xs muted; the plugin's notes rounded-lg border bg-muted/40
	// px-3 py-2.5.
	formField  = s.Gap(6)
	formLabel  = s.Of(theme.TextXS, s.FontWeight(s.Medium))
	formHelp   = s.Of(theme.TextXS, muted)
	formNotes  = s.Of(s.Padding(10, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Muted.Alpha(0.4)))
	formInput  = s.Of(theme.Field, s.Width(s.Fill))
	formText   = s.Of(theme.Field, mono, theme.TextXS, s.Width(s.Fill), s.Height(s.Auto), s.MinHeight(80), s.Padding(6, 11))
	starWords  = s.Of(s.Margin(0, 0, 0, 2), s.TextColor(theme.DestructiveForeground))
	formSelect = s.Width(s.Fill)
	// "高级": gap-1, text-xs muted, the foreground hovered; its fields pt-3
	// gap-3.
	advancedHead = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.AlignSelf(s.Start), s.Gap(4), theme.TextXS, muted, s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	advancedBody = s.Of(s.Gap(12), s.Padding(12, 0, 0, 0))
	// A part apart: border-t border-border/50 pt-4.
	ruled = s.Of(s.BorderWidth(1, 0, 0, 0), s.BorderColor(s.Palette.Border.Alpha(0.5)), s.Padding(16, 0, 0, 0))
	// A setting of the form: its words and its control apart, gap-4.
	formSetting = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(16))
	// An event: items-start gap-2.5, text-sm; its box size-4 mt-0.5,
	// rounded-[.25rem] border-input bg-background, bg-primary checked.
	eventRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Start), s.Gap(10), theme.TextSM, s.Cursor(s.CursorPointer))
	checkBox = s.Of(s.Width(16), s.Height(16), s.NoShrink(true), s.Margin(2, 0, 0, 0), s.Radius(4), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background),
		s.Align(s.Center), s.Justify(s.Center), s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	checkOn = s.Of(s.Background(s.Palette.Accent), s.BorderColor(s.Palette.Accent), s.TextColor(s.Palette.AccentText))
	// "更换插件" stands at the start of the footer.
	footStart = s.Margin(0, s.AutoMargin, 0, 0)
)

// fieldVisible reports whether a field shows by the values of the others
// (isFieldVisible).
func fieldVisible(f *hubv1.NotifyField, values map[string]string) bool {
	return f.GetShowIfKey() == "" || slices.Contains(f.GetShowIfValues(), values[f.GetShowIfKey()])
}

// fieldValues are what a plugin's form starts with: a channel's values, or
// the fields' defaults, the first option of a select; secrets empty
// (initialFieldValues).
func fieldValues(plugin *hubv1.NotifyPlugin, editing *hubv1.NotifyChannel) map[string]string {
	out := map[string]string{}
	for _, f := range plugin.GetFields() {
		v, set := editing.GetValues()[f.GetKey()]
		switch {
		case f.GetType() == hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SECRET:
			v = ""
		case set:
		case f.GetDefaultValue() != "":
			v = f.GetDefaultValue()
		case f.GetType() == hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SELECT && len(f.GetOptions()) > 0:
			v = f.GetOptions()[0].GetValue()
		}
		out[f.GetKey()] = v
	}
	return out
}

// channelValues are the values a form saves of the fields that show: a
// secret only if typed, trimmed; a text whole; the others trimmed. missing
// is the label of the first required field left empty, "" for none.
func channelValues(fields []*hubv1.NotifyField, values map[string]string, secretsSet []string) (out map[string]string, missing string) {
	out = map[string]string{}
	for _, f := range fields {
		if !fieldVisible(f, values) {
			continue
		}
		raw := values[f.GetKey()]
		secret := f.GetType() == hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SECRET
		if missing == "" && f.GetRequired() && !(secret && slices.Contains(secretsSet, f.GetKey())) && strings.TrimSpace(raw) == "" {
			missing = cmpOr(f.GetLabel(), f.GetKey())
		}
		switch {
		case secret:
			if t := strings.TrimSpace(raw); t != "" {
				out[f.GetKey()] = t
			}
		case f.GetType() == hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_TEXT:
			out[f.GetKey()] = raw
		default:
			out[f.GetKey()] = strings.TrimSpace(raw)
		}
	}
	return out, missing
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// channelDialog adds a channel, or edits one as it was as the dialog
// opened.
func (h *notifyHost) channelDialog(editing *hubv1.NotifyChannel, close func()) {
	p, hub := h.page, h.act.Hub()
	selected := ui.NewSignal(editing.GetPlugin())
	downloading := ui.NewSignal("")
	saving := ui.NewSignal(false)
	busy := func() bool { return saving.Get() || downloading.Get() != "" }
	chosen := func() *hubv1.NotifyPlugin { return h.plugin(selected.Get()) }
	download := func(name string) {
		downloading.Set(name)
		var res *hubv1.InstallPluginResponse
		p.attempt("无法下载插件", func(ctx context.Context) (err error) {
			res, err = hub.Notify.InstallPlugin(ctx, &hubv1.InstallPluginRequest{Source: &hubv1.InstallPluginRequest_Name{Name: name}})
			return err
		}, func(ok bool) {
			downloading.Set("")
			if ok {
				h.upsert(res.GetPlugin())
				selected.Set(res.GetPlugin().GetName())
			}
		})
	}
	downloadButton := func(name string) {
		ui.Button("").Label("下载 "+name).Style(theme.Outline, p.xs(), s.NoShrink(true)).Disabled(func() bool { return downloading.Get() != "" }).
			OnClick(func() { download(name) }).Children(func() {
			ui.Show(func() bool { return downloading.Get() == name }, func() {
				icon.Spinner(12, "下载中")
				ui.Text("下载中…")
			}, func() {
				icon.Of(icon.Download, 14)
				ui.Text("下载插件")
			})
		})
	}
	loading := func() {
		ui.Row().Style(loadingBox).Children(func() {
			icon.Spinner(16, "正在加载插件")
			ui.Text("正在加载插件…")
		})
	}
	stage := func() int {
		switch pl := chosen(); {
		case selected.Get() == "":
			return 0
		case pl == nil || !pl.GetInstalled():
			return 1
		}
		return 2
	}
	dialog.Frame(p.c, dialog.Options{Label: "通知渠道", MaxWidth: 512, Close: closeUnless(busy, close)}, func(wide func() bool) {
		ui.DynamicOn(stage, func(at int) {
			switch at {
			case 0:
				dialog.Header(wide, nil, "选择通知插件", "选择一个通知渠道插件；官方插件可按需下载。")
				dialog.Panel(s.Of(), func() {
					ui.Show(func() bool { return h.loading.Get() && len(h.plugins.Get()) == 0 }, loading, func() {
						ui.Show(func() bool { return len(h.plugins.Get()) == 0 }, func() {
							ui.Text("暂无可用插件").Style(noneWords, s.PaddingY(32))
						}, func() {
							ui.Column().Style(pluginList).Dividers(pluginRule).Children(func() {
								ui.For(h.plugins.Get, func(x *hubv1.NotifyPlugin) *hubv1.NotifyPlugin { return x }, func(plugin *hubv1.NotifyPlugin) {
									h.pluginChoice(plugin, selected, downloading, downloadButton)
								})
							})
						})
					})
				})
				dialog.Footer(wide, dialog.Touch, nil, func(tall s.Attr) {
					ui.Button("取消").Style(theme.Outline, tall).Disabled(func() bool { return downloading.Get() != "" }).OnClick(close)
				})
			case 1:
				dialog.Header(wide, nil, pickText(editing != nil, "编辑通知渠道", "添加通知渠道"), "")
				dialog.Panel(s.Of(), func() {
					ui.Dynamic(func() {
						pl := chosen()
						switch {
						case h.loading.Get():
							loading()
						case pl != nil:
							ui.Row().Style(missingBox).Children(func() {
								ui.Text("插件「"+pluginTitle(pl)+"」尚未安装，请先下载。").Style(muted, s.Shrink(1), s.MinWidth(0))
								downloadButton(pl.GetName())
							})
						default:
							ui.Text("未找到插件「"+selected.Get()+"」。").Style(noneWords, s.PaddingY(24))
						}
					})
				})
				dialog.Footer(wide, dialog.Touch, nil, func(tall s.Attr) {
					off := func() bool { return downloading.Get() != "" }
					if editing == nil {
						button(s.Of(theme.Ghost, tall, footStart), "更换插件", icon.ArrowLeft).Disabled(off).OnClick(func() { selected.Set("") })
					}
					ui.Button("关闭").Style(theme.Outline, tall).Disabled(off).OnClick(close)
				})
			default:
				h.channelForm(ui.Untrack(chosen), editing, wide, saving, func() { selected.Set("") }, close)
			}
		})
	})
}

// pluginChoice is a plugin to choose, or to download first.
func (h *notifyHost) pluginChoice(plugin *hubv1.NotifyPlugin, selected, downloading *ui.Signal[string], download func(name string)) {
	if !plugin.GetInstalled() {
		ui.Row().Style(pluginRow).Children(func() {
			ui.Column().Style(pluginWords).Children(func() {
				ui.Text(pluginTitle(plugin)).Style(pluginHead, oneLine)
				if plugin.GetDescription() != "" {
					ui.Text(plugin.GetDescription()).Style(pluginAbout)
				}
			})
			download(plugin.GetName())
		})
		return
	}
	ui.Button("").Label("选择插件 " + pluginTitle(plugin)).Style(pluginPick).Disabled(func() bool { return downloading.Get() != "" }).
		OnClick(func() { selected.Set(plugin.GetName()) }).Children(func() {
		ui.Row().Style(pluginHead).Children(func() {
			ui.Text(pluginTitle(plugin)).Style(oneLine)
			if !plugin.GetOfficial() {
				h.badge("自定义", theme.BadgeSecondary, nil)
			}
			if plugin.GetVersion() != "" {
				ui.Text(plugin.GetVersion()).Style(pluginVersion)
			}
		})
		icon.Of(icon.ChevronRight, 16).Style(muted)
	})
}

// channelForm is the form of a plugin's channel (ChannelForm): its name,
// the plugin's fields, the channel to fall back to, the notices it sends,
// how long it waits before telling of a prompt, and whether it takes
// answers back. change, unless editing, goes back to the plugins.
func (h *notifyHost) channelForm(plugin *hubv1.NotifyPlugin, editing *hubv1.NotifyChannel, wide func() bool, saving *ui.Signal[bool], change, close func()) {
	p, hub := h.page, h.act.Hub()
	caps := plugin.GetCapabilities()
	title := ui.NewSignal(editing.GetTitle())
	values := ui.NewSignalFunc(fieldValues(plugin, editing), maps.Equal)
	fallback := ui.NewSignal(editing.GetFallbackChannel())
	events := ui.NewSignalFunc([]hubv1.NoticeKind{hubv1.NoticeKind_NOTICE_KIND_INPUT, hubv1.NoticeKind_NOTICE_KIND_COMPLETED, hubv1.NoticeKind_NOTICE_KIND_FAILED}, slices.Equal)
	delay := ui.NewSignal(defaultDelay)
	inbound := ui.NewSignal(true)
	if editing != nil {
		events.Set(slices.Clone(editing.GetEvents()))
		delay.Set(int(editing.GetInputDelaySeconds()))
		inbound.Set(editing.GetAllowInbound())
	}
	secrets := editing.GetSecretsSet()
	visible := func(advanced bool) []*hubv1.NotifyField {
		var out []*hubv1.NotifyField
		for _, f := range plugin.GetFields() {
			if f.GetAdvanced() == advanced && fieldVisible(f, values.Get()) {
				out = append(out, f)
			}
		}
		return out
	}
	savedAdvanced := editing != nil && slices.ContainsFunc(plugin.GetFields(), func(f *hubv1.NotifyField) bool {
		v := editing.GetValues()[f.GetKey()]
		return f.GetAdvanced() && (v != "" && v != f.GetDefaultValue() || slices.Contains(secrets, f.GetKey()))
	})
	submit := func() {
		vals, missing := channelValues(plugin.GetFields(), values.Peek(), secrets)
		if missing != "" {
			toast.Show(p.c, toast.Toast{Title: "请填写必填项", Description: missing, Tone: toast.Error})
			return
		}
		ch := &hubv1.NotifyChannel{
			Name: editing.GetName(), Title: strings.TrimSpace(title.Peek()), Enabled: editing == nil || editing.GetEnabled(),
			Events: events.Peek(), InputDelaySeconds: int32(delay.Peek()), AllowInbound: caps.GetReceive() && inbound.Peek(),
			Plugin: plugin.GetName(), Values: vals,
		}
		if caps.GetWindow() {
			ch.FallbackChannel = fallback.Peek()
		}
		saving.Set(true)
		p.attempt("无法保存通知渠道", func(ctx context.Context) (err error) {
			if editing != nil {
				_, err = hub.Notify.UpdateChannel(ctx, &hubv1.UpdateChannelRequest{Channel: ch})
			} else {
				_, err = hub.Notify.CreateChannel(ctx, &hubv1.CreateChannelRequest{Channel: ch})
			}
			return err
		}, func(ok bool) {
			saving.Set(false)
			if ok {
				close()
			}
		})
	}
	fields := func(advanced bool) {
		ui.DynamicOn(func() string {
			var keys []string
			for _, f := range visible(advanced) {
				keys = append(keys, f.GetKey())
			}
			return strings.Join(keys, "\n")
		}, func(string) {
			for _, f := range ui.Untrack(func() []*hubv1.NotifyField { return visible(advanced) }) {
				h.pluginField(f, values, slices.Contains(secrets, f.GetKey()), submit)
			}
		})
	}
	dialog.Header(wide, nil, pickText(editing != nil, "编辑通知渠道", "添加 "+pluginTitle(plugin)),
		pickText(caps.GetBindQr(), "保存后点击「扫码绑定」完成绑定。", "保存时会校验配置；密钥字段留空表示不修改。"))
	dialog.Panel(formBox, func() {
		if plugin.GetDescription() != "" {
			ui.Column().Style(formNotes).Children(func() {
				markdown.View(plugin.GetDescription(), &markdown.Options{Size: 12, LineHeight: 16, Color: s.Palette.TextMuted, App: p.m, Act: p.act}).DragAxis(s.Horizontal)
			})
		}
		ui.Column().Style(formField).Children(func() {
			ui.Text("名称").Style(formLabel)
			ui.TextInput(title).Placeholder(pluginTitle(plugin)).OnSubmit(submit).Label("名称").Style(formInput, p.field())
		})
		fields(false)
		if caps.GetWindow() {
			ui.Column().Style(formField).Children(func() {
				ui.Text("兜底渠道").Style(formLabel)
				options := []choice[string]{{value: "", label: "不转发"}}
				for _, c := range p.m.NotifyChannels.Peek() {
					if c.GetName() == editing.GetName() || h.plugin(c.GetPlugin()).GetCapabilities().GetWindow() {
						continue
					}
					words := cmpOr(h.plugin(c.GetPlugin()).GetTitle(), c.GetPlugin())
					if c.GetTitle() != "" {
						words = c.GetTitle() + " · " + words
					}
					options = append(options, choice[string]{value: c.GetName(), label: words})
				}
				selectOf(p.shell, fallback, options, "兜底渠道").Style(formSelect)
				ui.Text("回复窗口关闭期间的通知将转发到此渠道。").Style(formHelp)
			})
		}
		if slices.ContainsFunc(plugin.GetFields(), func(f *hubv1.NotifyField) bool { return f.GetAdvanced() }) {
			ui.Show(func() bool { return len(visible(true)) > 0 }, func() {
				open := ui.NewSignal(savedAdvanced)
				co := ui.CollapsibleBase(open)
				co.Trigger.Label("高级").Style(advancedHead).Children(func() {
					icon.Of(icon.ChevronRight, 14).Style(s.Dynamic(func() s.Attr {
						if open.Get() {
							return s.Rotate(90)
						}
						return s.Rotate(0)
					}))
					ui.Text("高级")
				})
				co.Panel(func(panel ui.Element) {
					panel.Style(advancedBody)
					fields(true)
				})
			})
		}
		ui.Column().Style(ruled, s.Gap(8)).Children(func() {
			ui.Text("推送事件").Style(formLabel)
			ui.Column().Style(s.Gap(8)).Children(func() {
				for _, n := range noticeKinds {
					on := bridge(func() bool { return slices.Contains(events.Get(), n.kind) }, func(on bool) {
						var next []hubv1.NoticeKind
						for _, k := range noticeKinds {
							if k.kind == n.kind && on || k.kind != n.kind && slices.Contains(events.Peek(), k.kind) {
								next = append(next, k.kind)
							}
						}
						events.Set(next)
					})
					ui.CheckboxBase(on).Label(n.label).Style(eventRow).Children(func() {
						ui.Box().Style(checkBox, s.When(on.Get, checkOn)).Children(func() {
							icon.Of(icon.Check, 12).Hidden(func() bool { return !on.Get() })
						})
						ui.Column().Children(func() {
							ui.Text(n.label)
							ui.Text(n.hint).Style(formHelp)
						})
					})
				}
			})
		})
		ui.Show(func() bool { return slices.Contains(events.Get(), hubv1.NoticeKind_NOTICE_KIND_INPUT) }, func() {
			ui.Row().Style(formSetting).Children(func() {
				ui.Column().Style(lead).Children(func() {
					ui.Text("等你确认延迟（秒）").Style(formLabel)
					ui.Text("提示未处理超过此时长才推送，0 表示立即推送。").Style(formHelp)
				})
				count(delay, 0, maxDelay, "等你确认延迟秒数")
			})
		})
		if caps.GetReceive() {
			ui.Row().Style(formSetting, ruled).Children(func() {
				ui.Column().Style(lead).Children(func() {
					ui.Text("接受按钮和回复").Style(formLabel)
					ui.Text("关闭后仅发通知，不接收 IM 里的按钮点击和引用回复。").Style(formHelp)
				})
				toggle(p.shell, inbound, "接受按钮和回复")
			})
		}
	})
	dialog.Footer(wide, dialog.Touch, nil, func(tall s.Attr) {
		off := saving.Get
		if editing == nil {
			button(s.Of(theme.Ghost, tall, footStart), "更换插件", icon.ArrowLeft).Disabled(off).OnClick(change)
		}
		ui.Button("取消").Style(theme.Outline, tall).Disabled(off).OnClick(close)
		ui.Button("").Label("保存").Style(theme.Primary, tall).Disabled(off).OnClick(submit).
			Children(func() { ui.Text(func() string { return pickText(saving.Get(), "保存中…", "保存") }) })
	})
}

// pluginField is the input of a field of a plugin's form (PluginFieldInput):
// a secret masked, which says when it is set; a select of its options;
// text of several lines; or a line. Enter in a line saves the form.
func (h *notifyHost) pluginField(f *hubv1.NotifyField, values *ui.Signal[map[string]string], secretSet bool, submit func()) {
	key := f.GetKey()
	name := cmpOr(f.GetLabel(), key)
	value := bridge(func() string { return values.Get()[key] }, func(v string) {
		next := maps.Clone(values.Peek())
		next[key] = v
		values.Set(next)
	})
	ui.Column().Style(formField).Children(func() {
		ui.RichText(func() {
			ui.Text(name)
			if f.GetRequired() {
				ui.Text("*").Style(starWords)
			}
		}).Style(formLabel)
		switch f.GetType() {
		case hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SECRET:
			placeholder := f.GetPlaceholder()
			if secretSet {
				placeholder = "已设置，留空不改"
			}
			ui.TextInput(value).Password(true).Autofill(ui.AutofillNone).Placeholder(placeholder).OnSubmit(submit).Label(name).Style(formInput, mono, h.field())
		case hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_SELECT:
			var options []choice[string]
			for _, o := range f.GetOptions() {
				options = append(options, choice[string]{value: o.GetValue(), label: cmpOr(o.GetLabel(), o.GetValue())})
			}
			selectOf(h.shell, value, options, name).Style(formSelect)
		case hubv1.NotifyFieldType_NOTIFY_FIELD_TYPE_TEXT:
			ui.TextArea(value).Placeholder(f.GetPlaceholder()).Label(name).Style(formText)
		default:
			ui.TextInput(value).Placeholder(f.GetPlaceholder()).OnSubmit(submit).Label(name).Style(formInput, mono, h.field())
		}
		if f.GetHelp() != "" {
			ui.Text(f.GetHelp()).Style(formHelp)
		}
	})
}

// count is a whole number from lo to hi, which a step or the end of typing
// sets (NumberField).
func count(v *ui.Signal[int], lo, hi int, name string) {
	text := ui.NewSignal(strconv.Itoa(v.Peek()))
	ui.Watch(v.Get, func(n, _ int) { text.Set(strconv.Itoa(n)) })
	set := func(n int) {
		v.Set(min(max(n, lo), hi))
		text.Set(strconv.Itoa(v.Peek()))
	}
	typed := func() {
		if n, err := strconv.Atoi(strings.TrimSpace(text.Peek())); err == nil {
			set(n)
		} else {
			text.Set(strconv.Itoa(v.Peek()))
		}
	}
	ui.Row().Style(numberBox).Children(func() {
		ui.Button("").Label("减小").Style(stepButton).Disabled(func() bool { return v.Get() <= lo }).OnClick(func() { set(v.Peek() - 1) }).
			Children(func() { icon.Of(icon.Minus, 14) })
		ui.TextInput(text).OnSubmit(typed).OnFocus(func(in bool) {
			if !in {
				typed()
			}
		}).Label(name).Style(numberText)
		ui.Button("").Label("增大").Style(stepButton).Disabled(func() bool { return v.Get() >= hi }).OnClick(func() { set(v.Peek() + 1) }).
			Children(func() { icon.Of(icon.Plus, 14) })
	})
}
