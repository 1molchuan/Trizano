package timeline

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/annotations"
	"github.com/1molchuan/trizano/native/app/composer"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/filespane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// The dock (AnnotationDock): chips in rows, mb-1.5 gap-1.5.
	dockBox = s.Of(s.Direction(s.Horizontal), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Margin(0, 0, 6, 0), s.Width(s.Fill))
	// A chip: glass, rounded-lg, py-1 ps-2 pe-1, text-xs.
	annChip = s.Of(s.Gap(6), s.Padding(4, 4, 4, 8), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.8)),
		s.Background(theme.Glass), s.Shadow(s.BoxShadow{Y: 1, Color: theme.ShadowXS}), theme.TextXS, s.MinWidth(0))
	annOpen   = s.Of(s.Gap(6), s.MinWidth(0), pointer)
	annNumber = s.Of(s.Width(16), s.Height(16), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Background(theme.Clay.Alpha(0.15)),
		s.FontSize(10), s.FontWeight(s.Semibold), s.TextColor(theme.ClayForeground), s.FontFeatures("tnum"))
	annQuote = s.Of(oneLine, s.MaxWidth(160), s.TextColor(s.Palette.Text.Alpha(0.9)))
	annPlace = s.Of(oneLine, s.MaxWidth(208), theme.Mono, s.FontSize(11), s.TextColor(s.Palette.Text.Alpha(0.9)))
	annNote  = s.Of(oneLine, s.MaxWidth(144), s.Padding(2, 6), s.Radius(theme.RadiusSM), s.Background(s.Palette.SurfaceHover), s.FontSize(11), muted)
	annDrop  = s.Of(s.Width(20), s.Height(20), s.Radius(theme.RadiusSM), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), muted, pointer,
		s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	annClear = s.Of(s.Padding(2, 6), s.Radius(theme.RadiusSM), s.FontSize(11), muted, pointer, s.Hover(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text)))
	// diffLine is the item of a quote of a diff's line (diffAnnotationLine).
	diffLine = regexp.MustCompile(`^diff:(.+):(\d+)$`)
)

// annExcerpt is how long a quote's chip says it (annotationExcerpt's 36).
const annExcerpt = 36

// Dock shows quotes attached to the session, with their sources and targets.
func Dock(m *state.App, se *state.Session, to Reassign) {
	DockIn(m, se, "", to)
}

// DockIn reveals a side conversation's files in its host workbench.
func DockIn(m *state.App, se *state.Session, host string, to Reassign) {
	scope := scopeOf(se.Key)
	ps := panes.Use()
	SourceHint(scope, func() string {
		info := se.Info.Get()
		if info.GetWorktreePath() != "" {
			return info.GetWorktreePath()
		}
		for _, node := range m.Nodes.Get() {
			if node.ID == se.Key.Node {
				return node.Workspace(info.GetWorkspace()).GetPath()
			}
		}
		return ""
	})
	QuoteDock(m, scope, se.Key.Node, se.Info.Peek().GetWorkspace(), func(a *annotations.Annotation) {
		if a.Source != "" && a.Location == nil && a.Source != scope {
			if a.Source == se.Key.Node+"/"+ps.SideSession(scope) {
				ps.Open(scope, layout.Sidechat)
			} else if ps.SideSession(a.Source) == "sessions/"+se.Key.Session {
				ps.Maximize(a.Source, "")
				if ps.View(a.Source).Mode != layout.ModeColumns {
					ps.SetAway(a.Source, true)
				}
			} else {
				ps.BindSide(scope, strings.TrimPrefix(a.Source, se.Key.Node+"/"))
				ps.Open(scope, layout.Sidechat)
			}
			ps.ShowInTimeline(a.Source, a.ItemID)
			return
		}
		ws := ps.SessionWorkspace(scope, se.Info.Peek().GetWorkspace())
		if host != "" && a.Location != nil {
			Reveal(m, ps, host, layout.WsKey(se.Key.Node, ws), a)
			return
		}
		Reveal(m, ps, scope, layout.WsKey(se.Key.Node, ws), a)
	}, to)
}

// SourceHint calls out a quote taken outside the receiving checkout.
func SourceHint(scope string, dir func() string) {
	text := ui.NewMemo(func() string {
		for _, a := range annotations.Of(scope).Get() {
			if l := a.Location; l != nil && l.Root != "" && l.Root != dir() {
				return "跨目录引用，来源 " + l.Root + "，执行目录 " + dir()
			}
		}
		return ""
	})
	ui.Show(func() bool { return text.Get() != "" }, func() {
		ui.Text(text.Get).Style(theme.TextXS, s.TextColor(theme.WarningForeground), s.Margin(0, 0, 4, 0)).Selectable()
	})
}

// Reveal shows what a quote taken in scope quotes: its file's lines, its
// line of the workspace's diff, or the item of the conversation.
func Reveal(m *state.App, ps *layout.Panes, scope, wsKey string, a *annotations.Annotation) {
	if match := diffLine.FindStringSubmatch(a.ItemID); match != nil && a.Location == nil {
		line, _ := strconv.Atoi(match[2])
		ps.ShowDiffLine(scope, wsKey, match[1], line)
		return
	}
	if a.Location != nil {
		filespane.For(m).OpenQuote(scope, wsKey, a)
		return
	}
	ps.ShowInTimeline(scope, a.ItemID)
}

// Named is how a chip names a quote: by its place, said when unsaved, or by
// its words cut to max characters.
func Named(a *annotations.Annotation, max int) string {
	if a.Location == nil {
		return annotations.Excerpt(a.Quote, max)
	}
	if a.Location.Dirty {
		return annotations.FormatLocation(a.Location) + " · 未保存"
	}
	return annotations.FormatLocation(a.Location)
}

// QuoteDock is shared by existing conversations and the IDE's new chat.
func QuoteDock(m *state.App, scope, nodeID, project string, jump func(*annotations.Annotation), to Reassign) {
	anns := annotations.Of(scope)
	hovered := annotations.Hovered(scope)
	ui.Show(func() bool { return len(anns.Get()) > 0 }, func() {
		ui.Row().Style(dockBox).Label("已添加的引用与批注").Children(func() {
			ui.For(anns, func(a *annotations.Annotation) *annotations.Annotation { return a }, func(a *annotations.Annotation) {
				n := func() int { return slices.Index(anns.Get(), a) + 1 }
				tip, label, ic, look := a.Quote, Named(a, annExcerpt), icon.Quote, annQuote
				if a.Location != nil {
					tip, ic, look = label+"\n"+a.Location.Root+"\n"+a.Quote, icon.FileCode, annPlace
				}
				if a.Note != "" {
					tip += "\n批注：" + a.Note
				}
				ui.Row().Style(annChip).OnHover(func(in bool) {
					if a.Location == nil && a.Source == "" {
						hovered.Set(map[bool]string{true: a.ItemID}[in])
					}
				}).Children(func() {
					ui.Row().Style(annOpen).Role(ui.RoleButton).Label(label).Tooltip(tip).OnClick(func() { jump(a) }).Children(func() {
						ui.Text(func() string { return strconv.Itoa(n()) }).Style(annNumber)
						icon.Of(ic, 12).Style(muted, s.NoShrink(true))
						ui.Text(label).Style(look)
						if a.Location != nil {
							ui.Show(func() bool { return editor.For(m).QuoteStale(a) }, func() { ui.Text("已过期").Style(theme.TextXS, s.TextColor(theme.WarningForeground)) })
						}
						if a.Note != "" {
							ui.Text(a.Note).Style(annNote)
						}
					})
					reassign(m, nodeID, project, scope, a, n, to)
					if a.Location != nil {
						editNote(scope, a)
					}
					ui.ButtonBase().Style(annDrop).Label(func() string { return fmt.Sprintf("移除引用 #%d", n()) }).
						OnClick(func() { annotations.Remove(scope, a.ID) }).Children(func() { icon.Of(icon.X, 12) })
				})
			})
			ui.Show(func() bool { return len(anns.Get()) > 1 }, func() {
				ui.ButtonBase().Style(annClear).OnClick(func() { annotations.Clear(scope) }).Children(func() { ui.Text("清空引用") })
			})
		})
	})
}

func editNote(scope string, a *annotations.Annotation) {
	open := ui.NewSignal(false)
	btn := ui.ButtonBase().Label("编辑批注").Tooltip("编辑批注").Style(annDrop).
		Disabled(func() bool { return composer.Sending(scope) }).OnClick(func() { open.Set(!open.Peek()) }).
		Children(func() { icon.Of(icon.Pencil, 12) })
	ui.Popover(btn, open, func(panel ui.Element) {
		note := ui.NewSignal(a.Note)
		save := func() {
			open.Set(false)
			annotations.UpdateNote(scope, a, note.Peek())
		}
		panel.Style(s.Width(280), s.Padding(10), s.Gap(8))
		ui.TextInput(note).Placeholder("输入说明").OnSubmit(save).AutoFocus().Label("批注内容")
		ui.Button("保存批注").Style(theme.Outline, theme.ButtonXS).OnClick(save)
	})
}
