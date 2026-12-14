package newsession

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	panelButton = s.Of(theme.Ghost, theme.ButtonIconSM, muted, s.Hover(s.TextColor(s.Palette.Text)))
	panelActive = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	panelHead   = s.Of(s.Align(s.Center), s.Height(36), s.NoShrink(true), s.Padding(0, 8, 0, 12), s.Gap(6), theme.TextXS,
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
)

func (p *page) canOpenPanel() bool {
	return !p.embedded() && p.workspace.Get() != nil
}

func (p *page) togglePanel() { p.panelOpen.Set(!p.panelOpen.Peek()) }

func (p *page) panelToggle() {
	label := func() string {
		if p.panelOpen.Get() {
			return "收起右侧面板"
		}
		return "打开右侧面板"
	}
	ui.Button("").Label(label).Tooltip(panes.Hint("切换工作区终端", keys.PaneTerminal)).
		Style(panelButton, s.When(p.panelOpen.Get, panelActive)).OnClick(p.togglePanel).
		Children(func() { icon.Of(icon.PanelRight, 16) })
}

// A draft has a workspace but no session whose pane layout it could use.
// Keep the composer mounted and share the workspace's docked shells with
// the IDE and existing conversations.
func (p *page) workspacePanel() {
	hide := func() { p.panelOpen.Set(false) }
	ui.Show(func() bool { return p.canOpenPanel() && p.pane.Focused() }, func() {
		keys.Handle(keys.PaneToggleArea, p.togglePanel)
		keys.Handle(keys.PaneTerminal, p.togglePanel)
		keys.Handle(keys.PaneCloseAll, hide)
	})
	ui.Watch(p.canOpenPanel, func(available, _ bool) {
		if !available {
			hide()
		}
	})
	preferred := ui.NewSignal(0.0)
	ui.Show(func() bool { return p.panelOpen.Get() && p.canOpenPanel() }, func() {
		width := func() float64 { return float64(p.pane.Width()) }
		floating := func() bool { return !layout.Docks(1, width()) }
		sizes := func() []float64 { return layout.ColumnWidths([]layout.Column{{Width: preferred.Get()}}, width()) }
		live := ui.NewSignal(0.0)
		overlay.Use(overlay.Pane, hide, floating)
		ui.Show(floating, func() {
			ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0), s.ZIndex(20)).OnClick(hide)
		}, func() {
			drag := func(dx float32) float64 {
				return layout.DragColumn(sizes(), 0, float64(dx), layout.ColumnRoom(1, width()))[0]
			}
			panes.Handle(true, "调整窗格列宽", func(dx float32) { live.Set(drag(dx)) }, func(dx float32) {
				preferred.Set(drag(dx))
				live.Set(0)
			})
		})
		ui.Column().Role(ui.RoleRegion).Label("终端面板").Style(s.NoShrink(true), s.Background(s.Palette.Background),
			s.Dynamic(func() s.Attr {
				if floating() {
					return s.Of(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Right(0), s.Width(s.Fill), s.MaxWidth(480), s.ZIndex(30), theme.ShadowPanel)
				}
				if w := live.Get(); w > 0 {
					return s.Width(float32(w))
				}
				return s.Width(float32(sizes()[0]))
			})).Children(func() {
			ui.DynamicOn(func() string { return layout.WsKey(p.nodeID(), p.workspace.Get().GetName()) }, p.panelTerminal)
		})
	})
}

func (p *page) panelTerminal(key string) {
	ws := p.workspace.Peek()
	place := panes.Inline()
	ui.Row().Style(panelHead).Children(func() {
		icon.Of(icon.SquareTerminal, 16).Style(muted)
		ui.Text("终端")
		ui.Spacer()
		place.Actions()
	})
	p.hooks.Terminal(panes.Props{
		M: p.m, Act: p.act, Scope: "new:" + key, Key: state.SessionKey{Node: p.node.Peek().ID},
		Workspace: ui.NewMemo(func() *nodev1.Workspace { return ws }), Place: place,
	})
}
