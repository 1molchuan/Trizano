package settingsui

import (
	"net/url"
	"regexp"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/theme"
)

// The desktop app's way off its own local endpoint (SwitchToHubDialog): the
// person picks a hub saved before or types the address of one, and the
// desktop's shell switches to it. Only the desktop app has it.

// Hub is a hub the desktop app keeps.
type Hub struct{ ID, Title, URL string }

// HubTarget is a hub to switch to: a kept one by ID, or else a new one to
// keep, by Title and URL.
type HubTarget struct{ ID, Title, URL string }

// NewHub is the choice of a hub not kept yet.
const NewHub = "new"

// HubChoice is the choice the dialog shows: what the person picked while it
// still exists, else the first hub kept, so that the default follows the
// hubs as they load or go; picked is "" before they pick.
func HubChoice(picked string, hubs []Hub) string {
	if picked == NewHub || slices.ContainsFunc(hubs, func(h Hub) bool { return h.ID == picked }) {
		return picked
	}
	if len(hubs) == 0 {
		return NewHub
	}
	return hubs[0].ID
}

// IsHubURL reports whether text names a hub's address, with or without its
// scheme, http or https (isHubUrl).
func IsHubURL(text string) bool {
	t := strings.TrimSpace(text)
	if !strings.Contains(t, "://") {
		t = "http://" + t
	}
	u, err := url.Parse(t)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Hostname() != ""
}

var scheme = regexp.MustCompile(`^https?://`)

var (
	// The choices: gap-2; a hub rounded-lg border px-3 py-2, gap-0.5, on
	// bg-accent/50 hovered, its border and a ring of --ring chosen; its
	// title text-sm, its address font-mono text-xs muted, both cut.
	hubChoices = s.Of(s.Gap(8))
	hubOption  = s.Of(s.Gap(2), s.Padding(8, 12), s.MinWidth(0), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.5))),
		s.Checked(s.BorderColor(s.Palette.Focus), s.Shadow(s.BoxShadow{Spread: 1, Color: s.Palette.Focus})),
		s.FocusVisible(s.Shadow(s.BoxShadow{Spread: 2, Color: s.Palette.Focus})))
	hubTitle = s.Of(theme.TextSM, s.SingleLine(true), s.MinWidth(0))
	hubURL   = s.Of(mono, theme.TextXS, muted, s.SingleLine(true), s.MinWidth(0))
	// The new hub's fields: mt-2 gap-2, h-8 text-xs.
	newHubBox   = s.Of(s.Margin(8, 0, 0, 0), s.Gap(8))
	newHubField = s.Of(theme.Field, theme.TextXS, s.Width(s.Fill))
)

// SwitchToHub is the dialog, open while open holds, of the hubs the desktop
// keeps: onSwitch takes the one chosen, which the desktop's shell connects
// to before it stops its endpoint, while busy holds.
func SwitchToHub(open *ui.Signal[bool], hubs func() []Hub, busy func() bool, onSwitch func(HubTarget)) {
	c := ui.Current()
	picked := ui.NewSignal("")
	title, address := ui.NewSignal(""), ui.NewSignal("https://")
	choice := func() string { return HubChoice(picked.Get(), hubs()) }
	target := func() HubTarget {
		if ch := choice(); ch != NewHub {
			return HubTarget{ID: ch}
		}
		u := strings.TrimSpace(address.Peek())
		t := strings.TrimSpace(title.Peek())
		if t == "" {
			t = scheme.ReplaceAllString(u, "")
		}
		return HubTarget{Title: t, URL: u}
	}
	close := func() { open.Set(false) }
	ui.Show(open.Get, func() {
		dialog.Frame(c, dialog.Options{Label: "切换到网址", MaxWidth: 512, Close: close}, func(wide func() bool) {
			dialog.Header(wide, nil, "切换到网址", "改为连接已经发布的 Hub，比如 Mac mini 的 Tailscale 地址。会先确认能连上它，再停止本机独立端点和它的节点，上面正在运行的会话会中断；以后可以在这里切回本机。")
			dialog.Panel(s.Of(), func() {
				sel := bridge(choice, picked.Set)
				ui.DynamicOn(func() string {
					var ids []string
					for _, h := range hubs() {
						ids = append(ids, h.ID+"\n"+h.Title+"\n"+h.URL)
					}
					return strings.Join(ids, "\n\n")
				}, func(string) {
					ui.RadioGroup(func() {
						for _, h := range ui.Untrack(hubs) {
							ui.RadioBase(sel, h.ID).Label(h.Title).Style(hubOption).Children(func() {
								ui.Text(h.Title).Style(hubTitle)
								ui.Text(h.URL).Style(hubURL)
							})
						}
						ui.RadioBase(sel, NewHub).Label("新网址").Style(hubOption, theme.TextSM).Children(func() { ui.Text("新网址") })
					}).Label("要切换到的 Hub").Style(hubChoices)
				})
				ui.Show(func() bool { return choice() == NewHub }, func() {
					ui.Column().Style(newHubBox).Children(func() {
						ui.TextInput(address).Placeholder("https://code.example.com").Label("Hub 网址").Style(newHubField, mono)
						ui.TextInput(title).Placeholder("名称（可不填，如 Mac mini）").Label("Hub 名称").Style(newHubField)
					})
				})
			})
			dialog.Footer(wide, dialog.Touch, nil, func(tall s.Attr) {
				ui.Button("取消").Style(theme.Ghost, tall).OnClick(close)
				ui.Button("切换并停止本机端点").Style(theme.Primary, tall).
					Disabled(func() bool { return busy() || choice() == NewHub && !IsHubURL(address.Get()) }).
					OnClick(func() { onSwitch(target()) })
			})
		})
	})
}
