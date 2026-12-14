package knowledgepane

import (
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/knowledge"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The capsules over the composer: mb-1.5 wrapping gap-1.5; each h-6
	// rounded-full border bg-card ps-2 pe-1 text-[11px].
	pinsRow     = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 6, 0))
	capsule     = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Height(24), s.MaxWidth(s.Fill), s.Gap(4), s.Radius(999), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Card), s.Padding(0, 4, 0, 8), s.FontSize(11), s.TextColor(s.Palette.Text.Alpha(0.85)))
	capsuleOpen = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.Cursor(s.CursorPointer), s.Hover(s.TextColor(s.Palette.Text)))
	capsuleOff  = s.Of(iconButton, s.Width(16), s.Height(16), s.Radius(999), s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
)

var kindWords = map[knowledge.Tab]string{knowledge.Notes: "笔记", knowledge.Plans: "计划"}

// Pinned shows the notes and plans pinned to a session over its composer
// (PinnedKnowledgeBar), but those the workspace no longer has: each opens
// in the knowledge pane, or comes off the session.
func Pinned(m *state.App, se *state.Session) {
	PinnedIn(m, se, se.Key)
}

// PinnedIn keeps the pins on se while opening them in the host workbench.
func PinnedIn(m *state.App, se *state.Session, host state.SessionKey) {
	k := knowledge.For(m)
	info := se.Info.Get
	ui.Show(func() bool { return len(info().GetKnowledgePins()) > 0 }, func() {
		ws := ui.Untrack(info).GetWorkspace()
		w := k.Watch(se.Key.Node, ws)
		pins := ui.NewMemoFunc(func() []knowledge.VisiblePin {
			e := w.Knowledge.Get()
			return knowledge.ResolveVisiblePins(info().GetKnowledgePins(), e.Notes, e.Plans)
		}, slices.Equal)
		ui.Show(func() bool { return len(pins.Get()) > 0 }, func() {
			ui.Row().Style(pinsRow).Label("本会话挂接的项目知识").Children(func() {
				ui.For(pins.Get, func(p knowledge.VisiblePin) string { return p.Name }, func(p knowledge.VisiblePin) {
					steps := ""
					if p.Progress != nil {
						steps = fmt.Sprintf(" (%d/%d)", p.Progress.GetDone(), p.Progress.GetTotal())
					}
					ui.Row().Style(capsule).Children(func() {
						ui.Row().Style(capsuleOpen).Label(kindWords[p.Kind] + "：" + p.Title + steps).Tooltip(kindWords[p.Kind] + "：" + p.Title + steps).
							OnClick(func() { Open(m, host, ws, p.Kind, p.Name) }).Children(func() {
							icon.Of(icon.Pin, 12).Style(muted)
							ui.Text(kindWords[p.Kind]).Style(muted, s.NoShrink(true))
							ui.Text(p.Title).Style(one, s.MinWidth(0))
							if steps != "" {
								ui.Text(steps).Style(s.NoShrink(true), theme.Mono, s.FontSize(10), muted, tabular)
							}
						})
						ui.Button("").Label("从本会话移除" + p.Title).Tooltip("从本会话移除").Style(capsuleOff).
							OnClick(func() { k.TogglePin(se.Key.Node, se.Info.Peek(), p.Name, false) }).Children(func() { icon.Of(icon.X, 12) })
					})
				})
			})
		})
	})
}
