package gitpane

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/panes"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/state"
)

var (
	// GitChangesChip: h-7 rounded-full border-border/80 bg-card/80 px-2.5,
	// font-mono text-[11px] tabular-nums, gap-1.5, bg-accent hovered.
	chipBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(6), s.Height(28), s.NoShrink(true), s.Padding(0, 10), s.Radius(999), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border.Alpha(0.8)), s.Background(theme.Card.Alpha(0.8)), theme.Mono, s.FontSize(11), tnum, s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.Palette.SurfaceHover)))
	chipRule = s.Of(s.Width(1), s.Height(12), s.Background(s.Palette.Border))
)

// Chip is the header's chip of the changes of the session's work tree
// (GitChangesChip): its lines added and deleted, or how many files changed
// when no line did, and how far it leads and trails its upstream; it opens
// the Git pane. It shows the status others fetched, from a window as wide
// as a tablet, while there is something to show.
func Chip(m *state.App, act state.Actions, se *state.Session) {
	info := se.Info.Peek()
	c := ui.Current()
	tree := git.For(m, act).Cached(git.Key{Node: se.Key.Node, Workspace: info.GetWorkspace(), Worktree: info.GetWorktreePath()})
	st := tree.Status.Get
	changes := func() bool { return len(st().GetFiles()) > 0 }
	diverged := func() bool { return st().GetAhead() > 0 || st().GetBehind() > 0 }
	summary := func() string {
		var parts []string
		if changes() {
			parts = append(parts, fmt.Sprintf("%d 个变更文件", len(st().GetFiles())))
		}
		if st().GetAhead() > 0 {
			parts = append(parts, fmt.Sprintf("领先上游 %d 个提交", st().GetAhead()))
		}
		if st().GetBehind() > 0 {
			parts = append(parts, fmt.Sprintf("落后上游 %d 个提交", st().GetBehind()))
		}
		return strings.Join(parts, " · ")
	}
	shown := func() bool {
		return st().GetRepository() && (changes() || diverged()) && c.Size().Get().Width >= panes.PhoneMax
	}
	ui.Show(shown, func() {
		ui.Row().Style(chipBox).Role(ui.RoleButton).Label(func() string { return "查看变更（" + summary() + "）" }).
			Tooltip(func() string { return panes.Hint("查看 "+summary(), keys.PaneDiff) }).
			OnClick(func() { panes.Use().Open(se.Key.Node+"/"+info.GetName(), layout.Diff) }).Children(func() {
			lined := func() bool { return st().GetInsertions() > 0 || st().GetDeletions() > 0 }
			ui.Text(func() string { return fmt.Sprintf("+%d", st().GetInsertions()) }).Style(s.TextColor(theme.DiffAdd)).
				Hidden(func() bool { return !changes() || st().GetInsertions() == 0 })
			ui.Text(func() string { return fmt.Sprintf("−%d", st().GetDeletions()) }).Style(s.TextColor(theme.DiffDel)).
				Hidden(func() bool { return !changes() || st().GetDeletions() == 0 })
			ui.Text(func() string { return fmt.Sprintf("%d 处变更", len(st().GetFiles())) }).Style(s.TextColor(theme.WarningForeground)).
				Hidden(func() bool { return !changes() || lined() })
			ui.Box().Style(chipRule).Hidden(func() bool { return !changes() || !diverged() })
			ui.Text(func() string { return fmt.Sprintf("↑%d", st().GetAhead()) }).Style(s.TextColor(theme.InfoForeground)).Hidden(func() bool { return st().GetAhead() == 0 })
			ui.Text(func() string { return fmt.Sprintf("↓%d", st().GetBehind()) }).Style(s.TextColor(theme.WarningForeground)).Hidden(func() bool { return st().GetBehind() == 0 })
		})
	})
}
