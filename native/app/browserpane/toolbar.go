package browserpane

import (
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
)

// smMin is Tailwind's sm: from this width the preset button names its size.
const smMin = 640

var (
	// The toolbar (BrowserToolbar): a hairline under it; its row h-10 gap-1 px-2.
	toolbarBox = s.Of(s.NoShrink(true), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	toolbarRow = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(40), s.Gap(4), s.Padding(0, 8))
	// The address: h-7 rounded-lg on the card, mono text-xs, px-2.5; its ring
	// as the focus puts it.
	addressBox = s.Of(s.Grow(1), s.MinWidth(0), s.Direction(s.Horizontal), s.Align(s.Center), s.Height(28), s.Padding(0, 10), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), s.FocusWithin(s.BorderColor(s.Palette.BorderStrong), s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus.Alpha(0.25)})))
	addressInput = s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Height(20), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), theme.Mono, theme.TextXS,
		s.Shadow([]s.BoxShadow{}), s.PlaceholderColor(s.Palette.TextMuted), s.Hover(), s.Focused(s.BorderWidth(0), s.Shadow([]s.BoxShadow{})))
	// The preset button: h-7 rounded-lg border on the card, px-2 text-xs.
	presetButton = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.NoShrink(true), s.Height(28), s.Gap(4), s.Padding(0, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Background(theme.Card), theme.TextXS, s.TextColor(s.Palette.Text.Alpha(0.85)), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)),
		s.Disabled(s.Opacity(0.5), s.Cursor(s.CursorDefault)))
	// The refresh button is panes.Button's look, whose icon turns as the page loads.
	panesButton    = s.Of(theme.Ghost, theme.ButtonIconSM, s.TextColor(theme.Subtle), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)), s.Disabled(s.Opacity(0.64), s.Cursor(s.CursorDefault)))
	annotateButton = s.Of(s.Height(28), s.NoShrink(true), s.Gap(4))
	// The annotation hint: bg-primary/10 px-3 py-1.5, text-xs text-primary.
	hintBar  = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8), s.Padding(6, 12), s.Background(s.Palette.Accent.Alpha(0.1)), theme.TextXS, s.TextColor(s.Palette.Accent))
	hintText = s.Of(s.Grow(1), s.MinWidth(0))
	exitHint = s.Of(s.NoShrink(true), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.FontWeight(s.Medium), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Accent.Alpha(0.15))))
)

// toolbar is what the toolbar shows and asks, which the pane gives it,
// each read bound.
type toolbar struct {
	hasTab, canGoBack, canGoForward, loading func() bool
	// tabKey is the tab shown, whose address the bar tells again as it
	// changes.
	tabKey, url func() string
	preset      func() Preset
	// showExternal says the tab is a forwarded one, which can open in the
	// system's browser.
	showExternal func() bool
	annotating   *ui.Signal[bool]
	spaceHeld    func() bool

	back, forward, reload, openExternal func()
	submit                              func(raw string)
	choose                              func(Preset)
}

// view draws the toolbar.
func (t *toolbar) view() {
	c := ui.Current()
	address := ui.NewSignal("")
	focused := ui.NewSignal(false)
	// What the bar tells follows the tab's address while it is not being
	// edited, and lets what was typed go as the focus leaves.
	type shown struct {
		url, tab string
		focused  bool
	}
	ui.Watch(func() shown { return shown{t.url(), t.tabKey(), focused.Get()} }, func(sh, _ shown) {
		if sh.focused {
			return
		}
		if sh.url != "" && sh.url != "about:blank" {
			address.Set(sh.url)
		} else {
			address.Set("")
		}
	})
	wide := ui.NewMemo(func() bool { return c.Size().Get().Width >= smMin })
	ui.Column().Style(toolbarBox).Children(func() {
		ui.Row().Style(toolbarRow).Children(func() {
			panes.Button(icon.ArrowLeft, "后退").Disabled(func() bool { return !t.canGoBack() }).OnClick(t.back)
			panes.Button(icon.ArrowRight, "前进").Disabled(func() bool { return !t.canGoForward() }).OnClick(t.forward)
			ui.Button("").Label("刷新").Tooltip("刷新").Style(panesButton).Disabled(func() bool { return !t.hasTab() }).OnClick(t.reload).Children(func() {
				ui.Show(t.loading, func() { icon.Spinning(icon.RotateCw, 16) }, func() { icon.Of(icon.RotateCw, 16) })
			})
			ui.Row().Style(addressBox).Children(func() {
				// As the web's form, a submit lets the focus go: else the bar
				// made anew with the first tab would take it back.
				in := ui.TextInput(address).Placeholder("输入 URL，如 http://127.0.0.1:5173").OnSubmit(func() {
					raw := address.Peek()
					focused.Set(false)
					t.submit(raw)
				})
				in.Label("浏览器地址栏").Style(addressInput).FocusBind(focused, true).OnFocus(func(on bool) {
					if on {
						in.SetTextSelection(0, utf8.RuneCountInString(address.Peek()))
					}
				})
			})
			ui.Show(t.showExternal, func() { panes.Button(icon.ExternalLink, "在系统浏览器打开").OnClick(t.openExternal) })
			ui.Button("").Label("切换视口尺寸").Style(presetButton).Disabled(func() bool { return !t.hasTab() }).
				PopoverMenuButton(func(m *ui.Menu) {
					for _, v := range Viewports {
						m.Item(v.Label).Radio(t.preset() == v.ID).OnClick(func() { t.choose(v.ID) })
					}
				}, ui.PopoverMenuButtonOptions{Placement: ui.Placement{Align: s.End}}).
				Children(func() {
					ui.DynamicOn(t.preset, func(p Preset) {
						switch p {
						case Mobile:
							icon.Of(icon.Smartphone, 14)
						case Tablet:
							icon.Of(icon.Tablet, 14)
						default:
							icon.Of(icon.Monitor, 14)
						}
					})
					ui.Show(wide.Get, func() { ui.Text(func() string { return viewportOf(t.preset()).Label }) })
				})
			ui.Button("").Label("批注").Style(s.Dynamic(func() s.Attr {
				if t.annotating.Get() {
					return theme.Primary
				}
				return theme.Outline
			}), theme.ButtonXS, annotateButton).
				Disabled(func() bool { return !t.hasTab() }).Checked(t.annotating.Get).OnClick(func() { t.annotating.Set(!t.annotating.Peek()) }).Children(func() {
				icon.Of(icon.Crosshair, 14)
				ui.Text("批注")
			})
		})
		ui.Show(t.annotating.Get, func() {
			ui.Row().Style(hintBar).Children(func() {
				ui.Text(func() string {
					if t.spaceHeld() {
						return "已按住空格键：当前输入将直接操作网页，松开恢复批注"
					}
					return "点击任意位置即可添加批注，也可拖动选取区域。按住空格键时可暂时操作网页"
				}).Style(hintText)
				ui.ButtonBase().Style(exitHint).Label("退出批注").OnClick(func() { t.annotating.Set(false) }).Children(func() { ui.Text("退出") })
			})
		})
	})
}
