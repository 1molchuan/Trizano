package gitpane

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/layout"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// recentCommits is how many commits the scope's select offers, as the
// web's ListCommits limit of 20.
const recentCommits = 20

var (
	// A select at xs (select.tsx): h-6 rounded-md px-[7px] text-xs gap-1,
	// border-input over the background; its ghost variant borderless, h-5
	// px-1 here.
	selectXS = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24), s.Padding(0, 7), s.Radius(theme.RadiusMD), s.BorderWidth(1),
		s.BorderColor(theme.Input), s.Background(s.Palette.Background), theme.TextXS, s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer), s.MinWidth(0),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: theme.ShadowXS}))
	selectGhost = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(20), s.Padding(0, 4), s.Radius(theme.RadiusMD), theme.TextXS,
		s.TextColor(s.Palette.Text), s.Cursor(s.CursorPointer), s.MinWidth(0), s.Hover(s.Background(s.Palette.SurfaceHover)))
	// The options: rounded-lg border bg-popover shadow-lg/5 p-1; an option
	// min-h-7 rounded-sm py-1 px-2 text-sm, bg-accent highlighted, its check
	// in a column of its own; a group's label px-2 py-1.5 text-xs medium,
	// muted.
	selectPanel  = s.Of(s.Padding(4), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Background(theme.Popover), theme.ShadowLG, s.Overflow(s.Scroll))
	selectOption = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.MinHeight(28), s.Padding(4, 8), s.Radius(theme.RadiusSM), theme.TextSM,
		s.Focused(s.Background(s.Palette.SurfaceHover)), s.Disabled(s.Opacity(0.64)))
	selectGroup = s.Of(s.Padding(6, 8), theme.TextXS, s.FontWeight(s.Medium), muted)
	checkCol    = s.Of(s.Width(16), s.NoShrink(true))
	// BranchCompare: h-6 rounded-md border bg-card/60 px-2 text-xs gap-1.
	compareBox = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(4), s.Height(24), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1),
		s.BorderColor(s.Palette.Border), s.Background(theme.Card.Alpha(0.6)), theme.TextXS, s.MinWidth(0))
)

// chevron is a select's, size-3 at half.
func chevron() { icon.Of(icon.ChevronDown, 12).Style(s.Opacity(0.5), noShrink) }

// option is a choice of a select, under its group's label unless "".
type option[T comparable] struct {
	value    T
	label    string
	group    string
	disabled bool
}

// picker is a select (select.tsx): the trigger, named name, showing the
// choice's label, or placeholder for none, and the options grouped,
// empty saying so when there are none.
func picker[T comparable](sel *ui.Signal[T], name string, look s.Attr, chevron func(), labelOf func(T) string, options func() []option[T], maxWidth float32, empty string) {
	sp := ui.SelectBase(sel)
	sp.Trigger.Label(name).Style(look).Children(func() {
		ui.Text(func() string { return labelOf(sel.Get()) }).Style(oneLine)
		chevron()
	})
	sp.Popup(func(panel ui.Element) {
		panel.Style(selectPanel, s.MaxWidth(maxWidth))
		group := ""
		list := options()
		if len(list) == 0 {
			ui.Text(empty).Style(s.Padding(6, 8), theme.TextXS, muted)
		}
		for _, o := range list {
			if o.group != group {
				group = o.group
				ui.Text(group).Style(selectGroup)
			}
			sp.Item(o.value).Label(o.label).Disabled(o.disabled).Style(selectOption).Children(func() {
				ui.Box().Style(checkCol).Children(func() {
					icon.Of(icon.Check, 16).Hidden(func() bool { return sel.Get() != o.value })
				})
				ui.Text(o.label).Style(oneLine)
			})
		}
	}, ui.Placement{Align: s.Start})
}

// follow keeps a select's choice as the view's, and tells set a choice the
// person made.
func follow[T comparable](view func() T, set func(T)) *ui.Signal[T] {
	sel := ui.NewSignal(ui.Untrack(view))
	ui.Watch(view, func(v, _ T) { sel.Set(v) })
	ui.Watch(sel.Get, func(v, _ T) {
		if v != ui.Untrack(view) {
			set(v)
		}
	})
	return sel
}

// scopeSelect is what the changes compare (ScopeSelect): the scopes, and
// the recent commits of HEAD.
func (ch *changes) scopeSelect() {
	commits := ui.NewSignalFunc[[]*nodev1.Commit](nil, nil)
	cancel := func() {}
	ui.Watch(func() string { return ch.tree.Status.Get().GetHead() }, func(head, _ string) {
		cancel()
		if head == "" {
			return
		}
		var res *nodev1.ListCommitsResponse
		cancel = ch.scope.Do(func(ctx context.Context) error {
			var err error
			res, err = ch.p.Act.Node(ch.key.Node).Git.ListCommits(ctx, &nodev1.ListCommitsRequest{Workspace: ch.key.Workspace, Worktree: ch.key.Worktree, Limit: recentCommits})
			return err
		}, func(err error) {
			if err != nil {
				ch.p.M.Report(fmt.Errorf("无法列出提交：%w", err))
				return
			}
			commits.Set(res.GetCommits())
		})
	})
	sel := follow(ch.diffScope.Get, func(v layout.DiffScope) { ch.ps.SetDiffScope(ch.wsKey, v) })
	labelOf := func(v layout.DiffScope) string {
		if i := slices.IndexFunc(scopes, func(c scopeChoice) bool { return c.value == v }); i != -1 {
			return scopes[i].label
		}
		sha := commitOf(v)
		for _, c := range commits.Get() {
			if c.GetSha() == sha {
				return c.GetShortSha() + " " + c.GetSubject()
			}
		}
		return "提交 " + sha[:min(7, len(sha))]
	}
	options := func() []option[layout.DiffScope] {
		var out []option[layout.DiffScope]
		for _, c := range scopes {
			off := ch.outside.Peek()
			if c.value == "session" {
				off = ch.key.Worktree != ""
			}
			out = append(out, option[layout.DiffScope]{value: c.value, label: c.label, disabled: off})
		}
		for _, c := range commits.Peek() {
			out = append(out, option[layout.DiffScope]{value: layout.DiffScope("commit:" + c.GetSha()), label: c.GetShortSha() + " " + c.GetSubject(), group: "最近的提交"})
		}
		return out
	}
	picker(sel, "差异范围", s.Of(selectXS, s.MaxWidth(176), s.When(ch.phone, phoneXS)), chevron, labelOf, options, 320, "")
}

// branchCompare is the branch and the base it compares with
// (BranchCompare): "current → base ▾".
func (ch *changes) branchCompare() {
	branches := ui.NewSignalFunc[[]*nodev1.Branch](nil, nil)
	cancel := func() {}
	type at struct {
		head string
		tick int
	}
	ui.Watch(func() at { return at{ch.tree.Status.Get().GetHead(), ch.tick.Get()} }, func(at, at) {
		cancel()
		var res *nodev1.ListBranchesResponse
		cancel = ch.scope.Do(func(ctx context.Context) error {
			var err error
			res, err = ch.p.Act.Node(ch.key.Node).Git.ListBranches(ctx, &nodev1.ListBranchesRequest{Workspace: ch.key.Workspace, Worktree: ch.key.Worktree})
			return err
		}, func(err error) {
			if err != nil {
				ch.p.M.Report(fmt.Errorf("无法列出分支：%w", err))
				return
			}
			branches.Set(res.GetBranches())
		})
	})
	sel := follow(ch.baseRef.Get, func(v string) { ch.ps.SetDiffBase(ch.gitKey(), v) })
	// Local branches, then remote ones, as the node lists them.
	options := func() []option[string] {
		var out []option[string]
		for _, b := range branches.Peek() {
			group := "本地分支"
			if b.GetRemote() {
				group = "远端分支"
			}
			out = append(out, option[string]{value: b.GetName(), label: b.GetName(), group: group})
		}
		return out
	}
	labelOf := func(v string) string { return cmp.Or(v, "选择基线") }
	st := ch.tree.Status.Get
	ui.Row().Style(compareBox).Children(func() {
		icon.Of(icon.GitBranch, 12).Style(muted, noShrink)
		ui.Text(func() string { return cmp.Or(st().GetBranch(), st().GetHead(), "HEAD") }).Style(oneLine, s.MaxWidth(176), s.TextColor(s.Palette.Text))
		ui.Text("→").Style(muted, noShrink)
		picker(sel, "对比基线", s.Of(selectGhost, s.MaxWidth(160)), chevron, labelOf, options, 288, "没有可选分支")
	})
}
