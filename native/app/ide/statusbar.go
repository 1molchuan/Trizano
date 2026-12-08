package ide

import (
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/usage"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The status bar: h-6 gap-0.5 border-t bg-sidebar px-1.5 text-[12px].
	statusBox = s.Of(row, s.Height(24), s.NoShrink(true), s.Gap(2), s.Padding(0, 6), s.BorderWidth(1, 0, 0, 0), s.BorderColor(theme.Divider), s.Background(theme.Sidebar),
		s.FontSize(12), s.FixedLineHeight(16), muted)
	// An item of it: px-1.5 gap-1.5.
	statusItem = s.Of(row, s.NoShrink(true), s.Gap(6), s.Padding(0, 6))
	// One that acts: the whole bar's height, the accent hovered or open.
	statusButton = s.Of(bare, s.Height(24), s.NoShrink(true), s.Gap(4), s.Padding(0, 6), s.FontSize(12), s.FixedLineHeight(16), s.FontFeatures("tnum"), muted,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	statusDot = s.Of(theme.Dot, s.Background(theme.Clay))
)

// statusBar is the window's bottom row; the workbench fills it with what the
// open project has to say, a page without one with the connection's.
func (w *window) statusBar(items func()) {
	ui.Row().Role(ui.RoleStatus).Label("状态栏").Style(statusBox).Children(func() {
		if items != nil {
			items()
			return
		}
		ui.Row().Style(statusItem).Children(func() {
			ui.Box().Style(theme.Dot, s.Dynamic(func() s.Attr {
				if w.m.Stream.Get() == state.Live {
					return s.Background(theme.SuccessForeground)
				}
				return s.Background(theme.WarningForeground)
			}))
			ui.Text(func() string {
				if w.m.Stream.Get() == state.Live {
					return "已连接"
				}
				return "正在连接…"
			})
		})
	})
}

// editorItems are the status of the editor shown: the caret, the
// indentation, the encoding, the line ending and the language.
func (w *window) editorItems(st func() *editor.Status) {
	h := editor.Active()
	ui.ButtonBase().Label("转到行").Tooltip("转到行 (⌃G)").Style(statusButton).OnClick(func() { h.Trigger("editor.action.gotoLine") }).Children(func() {
		ui.Text(func() string { return "行 " + strconv.Itoa(st().Line) + "，列 " + strconv.Itoa(st().Column) })
	})
	w.statusMenu("切换缩进", "缩进设置", 176, func() string {
		if st().InsertSpaces {
			return "空格: " + strconv.Itoa(st().TabSize)
		}
		return "制表符: " + strconv.Itoa(st().TabSize)
	}, func(m *ui.MenuParts) {
		menu.Radio(m, "使用空格缩进", func() bool { return st().InsertSpaces }, func() { h.SetInsertSpaces(true) }, true)
		menu.Radio(m, "使用制表符缩进", func() bool { return !st().InsertSpaces }, func() { h.SetInsertSpaces(false) }, true)
		menu.Separator(m)
		for _, n := range []int{2, 4, 8} {
			menu.Radio(m, "缩进大小："+strconv.Itoa(n), func() bool { return st().TabSize == n }, func() { h.SetTabSize(n) }, true)
		}
	})
	ui.Text("UTF-8").Style(statusItem).Tooltip("文件编码（固定 UTF-8）")
	w.statusMenu("切换换行符", "行尾序列", 128, func() string { return st().EOL }, func(m *ui.MenuParts) {
		for _, eol := range []string{"LF", "CRLF"} {
			menu.Radio(m, eol, func() bool { return st().EOL == eol }, func() { h.SetEOL(eol) }, true)
		}
	})
	w.languagePicker(func() string { return editor.LanguageLabel(st().Language) })
}

// statusMenu is a button of the status bar opening a menu above it, at its
// end.
func (w *window) statusMenu(label, tip string, width float32, text func() string, items func(m *ui.MenuParts)) {
	open := ui.NewSignal(false)
	mb := ui.MenuBase(open)
	mb.Trigger.Label(label).Tooltip(tip).Style(statusButton, s.When(open, lit)).Children(func() { ui.Text(text) })
	mb.Popup(func(p ui.Element) {
		menu.Panel(p, width)
		items(mb)
	}, ui.Placement{Side: ui.SideTop, Align: s.End})
}

// languagePicker is the language of the file, which a click changes: a list
// of the 67 languages found by typing.
func (w *window) languagePicker(current func() string) {
	open := ui.NewSignal(false)
	btn := ui.ButtonBase().Label("切换语言模式").Tooltip("选择语言模式").Style(statusButton, s.When(open, lit)).
		OnClick(func() { open.Set(!open.Peek()) }).Children(func() { ui.Text(current) })
	ui.PopoverBase(btn, open, func(panel ui.Element) {
		menu.PopoverPanel(panel, 240)
		panel.Label("语言模式")
		query := ui.NewSignal("")
		active := ui.NewSignal(0)
		shown := ui.NewMemoFunc(func() []editor.Language {
			q := strings.ToLower(strings.TrimSpace(query.Get()))
			if q == "" {
				return editor.Languages
			}
			var out []editor.Language
			for _, l := range editor.Languages {
				if strings.Contains(strings.ToLower(l.Label), q) || strings.Contains(l.ID, q) {
					out = append(out, l)
				}
			}
			return out
		}, slices.Equal[[]editor.Language])
		cur := ui.NewMemo(func() int { return min(active.Get(), len(shown.Get())-1) })
		chosen := ui.NewSelector(cur)
		ui.Watch(query.Get, func(string, string) { active.Set(0) })
		var list *ui.ListElement[editor.Language, string]
		pick := func(l editor.Language) {
			open.Set(false)
			editor.Active().SetLanguage(l.ID)
		}
		ui.Column().Children(func() {
			ui.Row().Style(pickerField, s.Height(36), s.Padding(0, 10)).Children(func() {
				icon.Of(icon.Search, 14).Style(muted, s.NoShrink(true))
				ui.TextInputBase(query).Placeholder("搜索语言模式…").OnSubmit(func() {
					if l := shown.Peek(); len(l) > 0 {
						pick(l[cur.Peek()])
					}
				}).Label("搜索语言模式").Style(pickerInput).Focus()
			}).OnKey(func(k ui.KeyEvent) bool {
				step := map[ui.Key]int{ui.KeyDown: 1, ui.KeyUp: -1}[k.Key]
				if k.Mods != 0 || step == 0 {
					return false
				}
				if n := len(shown.Peek()); n > 0 {
					active.Set((cur.Peek() + step + n) % n)
					list.ScrollTo(cur.Peek(), 0)
				}
				return true
			})
			ui.Show(func() bool { return len(shown.Get()) == 0 }, func() {
				ui.Text("没有匹配的语言").Style(s.Padding(16, 0), s.TextAlign(s.Center), theme.TextXS, muted)
			}, func() {
				list = ui.List(shown, func(l editor.Language) string { return l.ID }, func(l editor.Language, _ ui.ListRow) {
					at := func() int { return slices.IndexFunc(shown.Get(), func(o editor.Language) bool { return o.ID == l.ID }) }
					ui.Row().Label(l.Label).Style(pickerRow, s.Justify(s.SpaceBetween), s.Padding(4, 8), s.Dynamic(func() s.Attr {
						if chosen.Is(at()) {
							return pickerOn
						}
						return s.Of()
					})).OnClick(func() { pick(l) }).OnPointerMove(func(float32, float32) { active.Set(at()) }).Children(func() {
						ui.Text(l.Label).Style(oneLine)
						ui.Row().Style(s.NoShrink(true), s.Gap(6)).Children(func() {
							if !editor.Highlighted(l.ID) && l.ID != "plaintext" {
								ui.Text("无高亮").Style(s.FontSize(10), s.FixedLineHeight(14), muted)
							}
							ui.Text(l.ID).Style(theme.Mono, s.FontSize(11), s.FixedLineHeight(16), muted)
						})
					})
				}).Label("语言模式").EstimatedRowHeight(28).Style(s.MaxHeight(256), s.Padding(4))
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End})
}

// usageRing is the account limits' ring at the status bar's end.
func usageRing(w *window) {
	usage.QuotaRing(w.m, w.act, usage.RingOptions{Size: 16, Side: ui.SideTop, Align: s.End, Style: s.Of(s.Height(24), s.Radius(0), s.Padding(0, 6))})
}
