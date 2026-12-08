package app

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/sidebar"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	bar      = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(12), s.Padding(8, 12), s.MinHeight(52))
	heading  = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	subtitle = s.Of(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	// A finger needs 44 DIPs to hit the button.
	back = s.Of(s.MinHeight(44), s.MinWidth(44))
)

// header shows the open session's title, where it runs and how it is.
func header(m *state.App, wide *ui.Memo[bool]) {
	// The session may be gone while its key is still open, deleted from
	// another client.
	cur := ui.NewMemo(func() *state.Session {
		key := m.Open.Get()
		for _, n := range m.Nodes.Get() {
			for _, se := range n.Sessions.Get() {
				if se.Key == key {
					return se
				}
			}
		}
		return nil
	})
	info := func() *nodev1.Session {
		if se := cur.Get(); se != nil {
			return se.Info.Get()
		}
		return &nodev1.Session{}
	}
	ui.Row().Style(bar).Children(func() {
		ui.Button("← 返回").Label("返回").Style(back).Hidden(wide).OnClick(func() { m.Open.Set(state.SessionKey{}) })
		ui.Column().Style(heading).Children(func() {
			ui.Text(func() string { return sidebar.Title(info()) }).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(func() string { return where(m, info()) }).Style(subtitle)
		})
		ui.Text(func() string { label, _ := status(info()); return label }).Style(subtitle, s.Dynamic(func() s.Attr {
			if _, c := status(info()); c != nil {
				return s.TextColor(*c)
			}
			return s.Attr{}
		}))
	})
	ui.Divider()
}

// where is "workspace · node" of a session.
func where(m *state.App, info *nodev1.Session) string {
	key := m.Open.Get()
	for _, n := range m.Nodes.Get() {
		if n.ID != key.Node {
			continue
		}
		for _, w := range n.Workspaces.Get() {
			if w.Name == info.Workspace {
				return w.Title + " · " + n.Info.Get().Title
			}
		}
	}
	return ""
}

// status is what the header says of the session, and the color to say it in
// when it is not plain.
func status(info *nodev1.Session) (string, *s.Color) {
	switch {
	case info.State == nodev1.SessionState_SESSION_STATE_RUNNING:
		return "运行中", nil
	case info.State == nodev1.SessionState_SESSION_STATE_FAILED:
		return "失败", &s.Palette.Danger
	case info.Attention:
		return "需要处理", &s.Palette.Accent
	}
	return "空闲", nil
}
