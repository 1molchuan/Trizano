package ide

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/git"
	"github.com/1molchuan/trizano/native/app/gitpane"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// toastFor is how long the toasts of a finished commit, push or switch stay.
const toastFor = 2500 * time.Millisecond

var (
	// The branch's row: h-8 gap-1.5 border-b px-2.5 text-xs.
	branchRow = s.Of(row, s.Height(32), s.NoShrink(true), s.Gap(6), s.Padding(0, 10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider), theme.TextXS)
	// Its picker: h-6 max-w-40 gap-1 rounded px-1.5.
	branchButton = s.Of(bare, s.Height(24), s.MaxWidth(160), s.MinWidth(0), s.Gap(4), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.TextColor(s.Palette.Text.Alpha(0.9)), hoverable,
		s.Disabled(s.Opacity(0.5)))
	// The push button: h-6 px-2 text-[11px], an outline one when there is
	// something to push.
	pushButton = s.Of(theme.Outline, s.Height(24), s.Padding(0, 8), s.Gap(4), s.Radius(theme.RadiusMD), s.FontSize(11), s.FixedLineHeight(16), s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true))
	pushQuiet  = s.Of(theme.Ghost, s.Height(24), s.Padding(0, 8), s.Gap(4), s.Radius(theme.RadiusMD), s.FontSize(11), s.FixedLineHeight(16), s.Margin(0, 0, 0, s.AutoMargin), s.NoShrink(true))
	// The message's box: border-b px-2.5 py-2; its field min-h-[52px] max-h-36
	// rounded-md border bg-background px-2 py-1.5 text-[13px].
	messageBox   = s.Of(s.NoShrink(true), s.Padding(8, 10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(theme.Divider))
	messageField = s.Of(s.Width(s.Fill), s.MinHeight(52), s.Padding(6, 8), s.Radius(theme.RadiusMD), s.BorderWidth(1), s.BorderColor(theme.Input), s.Background(s.Palette.Background),
		s.FontSize(13), s.FixedLineHeight(18), s.PlaceholderColor(theme.Placeholder), s.Focused(s.BorderColor(s.Palette.Focus)))
	// The commit button: h-7 rounded-md, its dropdown w-7 after a line.
	splitBox  = s.Of(row, s.Align(s.Stretch), s.Width(s.Fill), s.Height(28), s.Margin(6, 0, 0, 0), s.Radius(theme.RadiusMD), s.Overflow(s.Clip))
	splitMain = s.Of(bare, s.Grow(1), s.MinWidth(0), s.Justify(s.Center), s.Gap(6), s.Padding(0, 8), s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText), theme.TextXS, s.FontWeight(s.Medium),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.9))), s.Disabled(s.Opacity(0.5), s.Cursor(s.CursorDefault)))
	splitMore = s.Of(bare, s.Justify(s.Center), s.NoShrink(true), s.Width(28), s.Height(28), s.BorderWidth(0, 0, 0, 1), s.BorderColor(s.Palette.AccentText.Alpha(0.2)), s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText), s.Hover(s.Background(s.Palette.Accent.Alpha(0.9))), s.Disabled(s.Opacity(0.5), s.Cursor(s.CursorDefault)))
	// A group's header: h-6 gap-1 ps-2 pe-2 text-[11px] font-semibold, muted.
	groupHead  = s.Of(row, s.Width(s.Fill), s.Height(24), s.Gap(4), s.Padding(0, 8), s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Semibold), muted, s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.6))))
	groupName  = s.Of(bare, s.Grow(1), s.MinWidth(0), s.Gap(4), s.TextAlign(s.Start), muted)
	groupBadge = s.Of(row, s.Height(16), s.MinWidth(16), s.NoShrink(true), s.Justify(s.Center), s.Padding(0, 6), s.Radius(8), s.Background(s.Palette.SurfaceHover), s.FontSize(10), s.FixedLineHeight(14),
		s.FontWeight(s.Medium), muted, s.FontFeatures("tnum"))
	// A change's row: h-[22px] gap-1 rounded px-1.5 text-[13px].
	changeRow  = s.Of(row, s.Height(22), s.Width(s.Fill), s.Gap(4), s.Padding(0, 6), s.Radius(theme.RadiusSM), s.FontSize(13), s.FixedLineHeight(20), hoverable)
	changeOpen = s.Of(s.Background(s.Palette.SurfaceHover), s.TextColor(s.Palette.Text))
	changeName = s.Of(bare, s.Grow(1), s.MinWidth(0), s.Gap(6), s.TextAlign(s.Start))
	// The actions of a row show while it is hovered.
	hoverOnly = s.Of(row, s.NoShrink(true), s.Gap(2), s.Opacity(0), s.GroupHover(s.Opacity(1)))
	rowAction = s.Of(bare, s.Justify(s.Center), s.NoShrink(true), s.Width(20), s.Height(20), s.Radius(theme.RadiusSM), muted, s.Hover(s.Background(s.Palette.Background.Alpha(0.8)), s.TextColor(s.Palette.Text)),
		s.Disabled(s.Opacity(0.4)))
	badgeLetter = s.Of(s.Width(14), s.NoShrink(true), s.TextAlign(s.Center), theme.Mono, s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(s.Semibold))
)

// tones are the badges' colors.
var tones = map[string]s.Color{toneWarning: theme.WarningForeground, toneSuccess: theme.SuccessForeground, toneDestructive: theme.DestructiveForeground, toneInfo: theme.InfoForeground}

// scmRow is a line of the changes: a group's header, one of its files, or the
// line that says there are none.
//
// A file is its path and its change, not the status's own record of it, which
// is made anew with every fetch: a row stays while those do.
type scmRow struct {
	group  string // "staged", "unstaged", or "" for a file or the empty line
	title  string
	count  int
	open   bool
	path   string // "" for the empty line
	from   string
	change Change
	staged bool
}

func (r scmRow) key() string {
	switch {
	case r.group != "":
		return "g:" + r.group
	case r.path == "":
		return "none"
	case r.staged:
		return "s:" + r.path
	}
	return "u:" + r.path
}

// scm is source control: the branch and its push, the commit's message, and
// the staged and the other changes (ScmView).
func (b *bench) scm() {
	key := git.Key{Node: b.node, Workspace: b.wsName}
	g := git.For(b.m, b.act)
	tree := g.Watch(key, true)
	status := tree.Status
	writes := gitpane.NewWrites(b.rpc)
	busy := func() bool { return writes.Busy().Get() > 0 }
	message := ui.NewSignal("")
	stagedOpen, unstagedOpen := ui.NewSignal(true), ui.NewSignal(true)
	reviewPaths := ui.NewMemoFunc(func() map[string]bool {
		out := map[string]bool{}
		for _, f := range b.rv.Review.Get().GetFiles() {
			out[f.GetPath()] = true
		}
		return out
	}, func(a, c map[string]bool) bool {
		return len(a) == len(c) && func() bool {
			for k := range a {
				if !c[k] {
					return false
				}
			}
			return true
		}()
	})
	split := ui.NewMemoFunc(func() [2][]Entry {
		st, un := SplitFiles(status.Get().GetFiles())
		return [2][]Entry{st, un}
	}, func(a, c [2][]Entry) bool { return slices.Equal(a[0], c[0]) && slices.Equal(a[1], c[1]) })
	staged := func() []Entry { return split.Get()[0] }
	unstaged := func() []Entry { return split.Get()[1] }
	hasChanges := func() bool { return len(staged()) > 0 || len(unstaged()) > 0 }
	trimmed := func() string { return strings.TrimSpace(message.Get()) }
	canCommit := func() bool { return !busy() && trimmed() != "" && hasChanges() }
	canAmend := func() bool { return !busy() && status.Get().GetHead() != "" }

	// A diff jump from the chat opens the file asked for in the editor.
	ui.Watch(func() bool { _, ok := b.ps.DiffJump(b.wsKey); return ok && status.Get().GetRepository() }, func(go_, _ bool) {
		if !go_ {
			return
		}
		jump, _ := b.ps.DiffJump(b.wsKey)
		b.ps.ConsumeDiffJump(b.wsKey)
		// A jump to no file only asked for source control.
		if jump.Path == "" {
			return
		}
		st := status.Peek()
		rel := jump.Path
		for _, f := range st.GetFiles() {
			if _, r := git.GitPath(st, f.GetPath()); f.GetPath() == jump.Path || r == jump.Path {
				rel = r
				break
			}
		}
		b.ps.ShowFile(b.wsKey, rel, jump.Line)
	})

	commit := func(amend, andPush bool) {
		text := ui.Untrack(trimmed)
		if !amend && text == "" {
			return
		}
		writes.Run(func(sc state.Scope) {
			finish := func(res git.Result) {
				message.Set("")
				detail := text
				if res.SHA != "" {
					detail = res.SHA
					if text != "" {
						detail = res.SHA + " · " + text
					}
				}
				title := "已创建提交"
				if amend {
					title = "已修补上次提交"
				}
				toast.Show(b.c, toast.Toast{Title: title, Description: detail, Tone: toast.Success, Duration: toastFor})
				if andPush && res.Status.GetBranch() != "" {
					b.sync.Push(sc, nil)
				}
			}
			if !amend && ui.Untrack(func() bool { return len(staged()) == 0 && len(unstaged()) > 0 }) {
				g.StageFiles(sc, key, git.Selection{All: true}, func(git.Result) { g.CommitChanges(sc, key, text, amend, finish) })
				return
			}
			g.CommitChanges(sc, key, text, amend, finish)
		})
	}
	push := func() { writes.Run(func(sc state.Scope) { b.sync.Push(sc, nil) }) }
	stage := func(paths []string, all bool) {
		writes.Run(func(sc state.Scope) { g.StageFiles(sc, key, git.Selection{Paths: paths, All: all}, nil) })
	}
	unstage := func(f *nodev1.GitFile) {
		writes.Run(func(sc state.Scope) {
			if f == nil {
				g.UnstageFiles(sc, key, git.Selection{All: true}, nil)
				return
			}
			g.UnstageFiles(sc, key, git.Selection{Paths: UnstagePaths(f)}, nil)
		})
	}
	discard := func(paths []string) {
		writes.Run(func(sc state.Scope) { g.DiscardFiles(sc, key, paths, func(git.Result) { b.files.Refresh(b.wsKey) }) })
	}
	discardOne := func(f *nodev1.GitFile) {
		untracked := f.GetUnstaged() == nodev1.GitChange_GIT_CHANGE_UNTRACKED && f.GetStaged() == nodev1.GitChange_GIT_CHANGE_UNSPECIFIED
		why := f.GetPath() + " 未暂存的修改将被还原为索引内容，无法恢复。"
		if untracked {
			why = f.GetPath() + " 是未跟踪文件，将被永久删除，无法恢复。"
		}
		toast.Confirm(b.c, toast.Request{Title: "放弃「" + baseName(f.GetPath()) + "」的更改？", Description: why, Action: "放弃更改", Destructive: true}, func(yes bool) {
			if yes {
				discard([]string{f.GetPath()})
			}
		})
	}
	discardAll := func() {
		var paths []string
		untracked := 0
		for _, e := range ui.Untrack(unstaged) {
			paths = append(paths, e.File.GetPath())
			if e.Change == nodev1.GitChange_GIT_CHANGE_UNTRACKED && e.File.GetStaged() == nodev1.GitChange_GIT_CHANGE_UNSPECIFIED {
				untracked++
			}
		}
		why := "所有未暂存的修改将被还原为索引内容，此操作无法撤销。"
		if untracked > 0 {
			why = fmt.Sprintf("将还原已跟踪文件并永久删除 %d 个未跟踪文件，此操作无法撤销。", untracked)
		}
		toast.Confirm(b.c, toast.Request{Title: fmt.Sprintf("放弃全部 %d 个文件的未暂存更改？", len(paths)), Description: why, Action: "放弃全部更改", Destructive: true}, func(yes bool) {
			if yes {
				discard(paths)
			}
		})
	}

	rows := ui.NewMemoFunc(func() []scmRow {
		if !hasChanges() {
			return []scmRow{{}}
		}
		var out []scmRow
		for _, grp := range []struct {
			id, title string
			list      []Entry
			open      bool
		}{{"staged", "暂存的更改", staged(), stagedOpen.Get()}, {"unstaged", "更改", unstaged(), unstagedOpen.Get()}} {
			if len(grp.list) == 0 {
				continue
			}
			out = append(out, scmRow{group: grp.id, title: grp.title, count: len(grp.list), open: grp.open})
			if grp.open {
				for _, e := range grp.list {
					out = append(out, scmRow{path: e.File.GetPath(), from: e.File.GetFromPath(), change: e.Change, staged: grp.id == "staged"})
				}
			}
		}
		return out
	}, slices.Equal[[]scmRow])

	viewHeader("源代码管理", func() { viewButton(icon.RefreshCw, "刷新", tree.Refresh) })
	ui.DynamicOn(func() int {
		switch st := status.Get(); {
		case tree.Error.Get() != "" && st == nil:
			return 0
		case st == nil:
			return 1
		case !st.GetRepository():
			return 2
		}
		return 3
	}, func(state int) {
		switch state {
		case 0:
			ui.Text(tree.Error).Style(s.TextColor(theme.DestructiveForeground), theme.TextXS, s.Padding(0, 16))
		case 1:
			ui.Column().Style(s.Align(s.Center), s.Padding(24, 0)).Children(func() { icon.Spinner(16, "加载中") })
		case 2:
			notice("当前工作区不在 git 仓库内。")
		default:
			b.branchRow(status, tree, writes, busy, push)
			b.commitBox(message, status, staged, unstaged, canCommit, canAmend, busy, commit)
			ui.List(rows, scmRow.key, func(r scmRow, _ ui.ListRow) {
				switch {
				case r.group != "":
					open := stagedOpen
					if r.group == "unstaged" {
						open = unstagedOpen
					}
					ui.Row().Group().Style(groupHead).Children(func() {
						ui.ButtonBase().Label(r.title).Checked(func() bool { return r.open }).Style(groupName).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
							icon.Of(icon.ChevronRight, 14).Style(s.NoShrink(true), s.Rotate(func() float32 {
								if r.open {
									return 90
								}
								return 0
							}))
							ui.Text(strings.ToUpper(r.title)).Style(oneLine)
						})
						ui.Row().Style(hoverOnly).Children(func() {
							if r.group == "staged" {
								rowButton(icon.Minus, "取消暂存全部更改", busy, func() { unstage(nil) })
								return
							}
							rowButton(icon.Undo2, "放弃全部更改", busy, discardAll)
							rowButton(icon.Plus, "暂存全部更改", busy, func() { stage(nil, true) })
						})
						ui.Text(strconv.Itoa(r.count)).Style(groupBadge)
					})
				case r.path == "":
					notice("没有未提交的更改。")
				default:
					b.changeRow(r, status, reviewPaths, busy, stage, unstage, discardOne)
				}
			}).Label("更改").EstimatedRowHeight(24).Style(s.Grow(1), s.MinHeight(0), s.Padding(4, 6))
		}
	})
}

// firstOf is the first of the texts that is not empty.
func firstOf(texts ...string) string {
	for _, t := range texts {
		if t != "" {
			return t
		}
	}
	return ""
}

func baseName(path string) string { return path[strings.LastIndex(path, "/")+1:] }
func dirName(path string) string  { return path[:max(0, strings.LastIndex(path, "/"))] }

// rowButton is a small action of a row, which busy turns off.
func rowButton(ic *ui.SVG, label string, busy func() bool, run func()) {
	ui.ButtonBase().Label(label).Tooltip(label).Disabled(busy).Style(rowAction).OnClick(run).Children(func() { icon.Of(ic, 14) })
}

// changeRow is a file in a group: its name and folder, what can be done with
// it, and the letter of its change.
func (b *bench) changeRow(r scmRow, status *ui.Signal[*nodev1.GitStatus], reviewPaths *ui.Memo[map[string]bool], busy func() bool,
	stage func([]string, bool), unstage func(*nodev1.GitFile), discard func(*nodev1.GitFile)) {
	change := r.change
	// The status's record of the file, as it is when an action asks.
	file := func() *nodev1.GitFile {
		for _, f := range status.Peek().GetFiles() {
			if f.GetPath() == r.path {
				return f
			}
		}
		return &nodev1.GitFile{Path: r.path, FromPath: r.from}
	}
	abs, rel := git.GitPath(status.Peek(), r.path)
	shown := rel
	if rel == abs {
		shown = r.path
	}
	name, dir := baseName(shown), dirName(shown)
	badge := BadgeOf(change)
	deleted := change == nodev1.GitChange_GIT_CHANGE_DELETED
	openable := func() bool { return !deleted || reviewPaths.Get()[rel] }
	tip := shown
	if r.from != "" {
		tip = r.from + " → " + shown
	}
	open := func() {
		if openable() {
			b.ps.ShowFile(b.wsKey, rel, 0)
		}
	}
	ui.Row().Group().Style(changeRow, s.When(func() bool { return b.ps.Files(b.wsKey).Active == rel }, changeOpen)).Children(func() {
		ui.ButtonBase().Label(shown).Tooltip(tip).Disabled(func() bool { return !openable() }).Style(changeName).OnClick(open).Children(func() {
			icon.Seti(name, 14, 13)
			ui.Text(name).Style(s.NoShrink(true), s.MaxWidth(s.Percent(65)), oneLine, s.When(deleted, s.Of(muted, s.Strikethrough(true))))
			if dir != "" {
				ui.Text(dir).Style(grow, oneLine, theme.TextXS, muted).TruncateStart()
			}
		})
		ui.Row().Style(hoverOnly).Children(func() {
			ui.Show(openable, func() { rowButton(icon.FileText, "打开文件", func() bool { return false }, open) })
			if r.staged {
				rowButton(icon.Minus, "取消暂存更改", busy, func() { unstage(file()) })
				return
			}
			rowButton(icon.Undo2, "放弃更改", busy, func() { discard(file()) })
			rowButton(icon.Plus, "暂存更改", busy, func() { stage([]string{r.path}, false) })
		})
		ui.Text(badge.Letter).Style(badgeLetter, s.TextColor(tones[badge.Tone])).Tooltip(badge.Label)
	})
}

// branchRow is the branch and how far it is behind, the push, and the menu of
// the rest of the remote: fetch and pull.
func (b *bench) branchRow(status *ui.Signal[*nodev1.GitStatus], tree *git.Tree, writes *gitpane.Writes, busy func() bool, push func()) {
	ui.Row().Style(branchRow).Children(func() {
		b.branchPicker(status, writes, busy)
		ui.Show(func() bool { st := status.Get(); return st.GetUpstream() != "" && st.GetBehind() > 0 }, func() {
			ui.Text(func() string { return fmt.Sprintf("↓%d", status.Get().GetBehind()) }).Style(s.NoShrink(true), s.FontSize(11), s.FixedLineHeight(16), muted, s.FontFeatures("tnum")).
				Tooltip(func() string {
					return fmt.Sprintf("落后上游 %s %d 个提交", status.Get().GetUpstream(), status.Get().GetBehind())
				})
		})
		ui.ButtonBase().Label("推送").Disabled(func() bool { return busy() || !b.sync.CanPush() }).OnClick(push).Style(pushQuiet, s.Dynamic(func() s.Attr {
			if st := status.Get(); st.GetAhead() > 0 || st.GetUpstream() == "" {
				return pushButton
			}
			return s.Of()
		})).Children(func() {
			ui.Show(func() bool { return tree.Remote.Get() == git.Pushing }, func() { icon.Spinner(12, "推送中") }, func() { icon.Of(icon.ArrowUp, 12) })
			ui.Text(func() string {
				st := status.Get()
				switch {
				case st.GetUpstream() == "":
					return "发布分支"
				case st.GetAhead() > 0:
					return fmt.Sprintf("推送 ↑%d", st.GetAhead())
				}
				return "推送"
			})
		})
		open := ui.NewSignal(false)
		mb := ui.MenuBase(open)
		mb.Trigger.Label("获取与拉取").Tooltip("获取与拉取").Disabled(busy).Style(barButton, s.Width(24), s.Height(24), s.NoShrink(true), s.When(open, lit)).Children(func() {
			ui.Show(b.running, func() { icon.Spinner(14, "进行中") }, func() { icon.Of(icon.Ellipsis, 14) })
		})
		mb.Popup(func(p ui.Element) {
			menu.Panel(p, 176)
			b.syncItems(mb, false, writes.Run)
		}, ui.Placement{Align: s.End})
	})
}

// commitBox is the commit's message, its button, and the menu of the other
// ways to commit.
func (b *bench) commitBox(message *ui.Signal[string], status *ui.Signal[*nodev1.GitStatus], staged, unstaged func() []Entry,
	canCommit, canAmend, busy func() bool, commit func(amend, andPush bool)) {
	keyLabel := keys.Label("mod+enter")
	hasBranch := func() bool { return status.Get().GetBranch() != "" }
	ui.Column().Style(messageBox).Children(func() {
		ui.TextArea(message).Placeholder(func() string {
			switch {
			case len(staged()) > 0:
				return fmt.Sprintf("消息（%s 提交已暂存的 %d 个文件）", keyLabel, len(staged()))
			case len(unstaged()) > 0:
				return fmt.Sprintf("消息（%s 提交，将自动暂存全部改动）", keyLabel)
			}
			return fmt.Sprintf("消息（%s 提交）", keyLabel)
		}).Lines(2, 6).OnTextKey(func(k ui.TextKey) bool {
			if k.Key != ui.KeyEnter || k.Mods&(ui.Super|ui.Ctrl) == 0 || !ui.Untrack(canCommit) {
				return false
			}
			commit(false, false)
			return true
		}).Label("提交说明").Style(messageField)
		ui.Row().Style(splitBox).Children(func() {
			ui.ButtonBase().Label("提交").Disabled(func() bool { return !canCommit() }).Style(splitMain).OnClick(func() { commit(false, false) }).Children(func() {
				icon.Of(icon.Check, 14).Style(s.NoShrink(true))
				ui.Text("提交")
			})
			open := ui.NewSignal(false)
			mb := ui.MenuBase(open)
			mb.Trigger.Label("更多提交选项").Disabled(busy).Style(splitMore, s.When(open, s.Background(s.Palette.Accent.Alpha(0.85)))).Children(func() { icon.Of(icon.ChevronDown, 14) })
			mb.Popup(func(p ui.Element) {
				menu.Panel(p, 192)
				for _, it := range []struct {
					label   string
					ok      func() bool
					amend   bool
					andPush bool
					rule    bool
				}{
					{"提交", canCommit, false, false, false},
					{"修补上次提交 (Amend)", canAmend, true, false, false},
					{"提交并推送", func() bool { return canCommit() && hasBranch() }, false, true, true},
					{"修补并推送", func() bool { return canAmend() && hasBranch() }, true, true, false},
				} {
					if it.rule {
						menu.Separator(mb)
					}
					menu.Item(mb, nil, it.label).Disabled(!ui.Untrack(it.ok)).OnClick(func() { commit(it.amend, it.andPush) })
				}
			}, ui.Placement{Align: s.End})
		})
	})
}

// branchPicker is the branch's button and the list it drops down: the
// branches found by typing, and a new one.
func (b *bench) branchPicker(status *ui.Signal[*nodev1.GitStatus], writes *gitpane.Writes, busy func() bool) {
	open := b.branchOpen
	label := func() string {
		st := status.Get()
		switch {
		case st.GetBranch() != "":
			return st.GetBranch()
		case st.GetHead() != "":
			return st.GetHead()
		}
		return "无提交"
	}
	btn := ui.ButtonBase().Label("切换分支").Disabled(busy).Style(branchButton, s.When(open, lit)).Tooltip(func() string {
		if br := status.Get().GetBranch(); br != "" {
			return "切换分支（当前：" + br + "）"
		}
		return "切换分支"
	}).OnClick(func() { open.Set(!open.Peek()) })
	btn.Children(func() {
		icon.Of(icon.GitBranch, 14).Style(muted, s.NoShrink(true))
		ui.Text(label).Style(oneLine, s.FontWeight(s.Medium))
		icon.Of(icon.ChevronDown, 12).Style(muted, s.NoShrink(true))
	})
	key := git.Key{Node: b.node, Workspace: b.wsName}
	ui.PopoverBase(btn, open, func(panel ui.Element) {
		menu.PopoverPanel(panel, 256)
		panel.Label("分支菜单").Style(s.Padding(4), s.Radius(theme.RadiusMenu))
		branches := ui.NewSignalFunc[[]*nodev1.Branch](nil, nil)
		loaded := ui.NewSignal(false)
		query, creating := ui.NewSignal(""), ui.NewSignal(false)
		b.rpc.Do(func(ctx context.Context) error {
			res, err := b.act.Node(b.node).Git.ListBranches(ctx, &nodev1.ListBranchesRequest{Workspace: b.wsName})
			branches.Set(res.GetBranches())
			return err
		}, func(err error) {
			if err != nil {
				toast.Show(b.c, toast.Toast{Title: "无法列出分支", Description: toast.Message(err), Tone: toast.Error})
			}
			loaded.Set(true)
		})
		shown := ui.NewMemoFunc(func() []*nodev1.Branch {
			q := strings.ToLower(query.Get())
			var out []*nodev1.Branch
			for _, br := range branches.Get() {
				if strings.Contains(strings.ToLower(br.GetName()), q) {
					out = append(out, br)
				}
			}
			return out
		}, slices.Equal[[]*nodev1.Branch])
		choose := func(name string, create bool) {
			writes.Run(func(sc state.Scope) {
				git.For(b.m, b.act).SwitchBranch(sc, key, name, create, func(git.Result) {
					b.files.Refresh(b.wsKey)
					open.Set(false)
					title := "已切换分支"
					if create {
						title = "已创建并切换分支"
					}
					toast.Show(b.c, toast.Toast{Title: title, Description: name, Tone: toast.Success, Duration: 2 * time.Second})
				})
			})
		}
		var field ui.Element
		ui.Column().Children(func() {
			ui.Row().Style(row, s.Height(32), s.Gap(8), s.Padding(0, 8), s.FontSize(13), s.FixedLineHeight(20)).Children(func() {
				ui.Show(creating.Get, func() { icon.Of(icon.GitBranchPlus, 14).Style(s.TextColor(theme.Subtle), s.NoShrink(true)) }, func() {
					icon.Of(icon.Search, 14).Style(s.TextColor(theme.Subtle), s.NoShrink(true))
				})
				field = ui.TextInputBase(query).Placeholder(func() string {
					if creating.Get() {
						return "新分支名称，回车创建"
					}
					return "查找分支…"
				}).OnSubmit(func() {
					name := strings.TrimSpace(query.Peek())
					if creating.Peek() {
						if name != "" {
							choose(name, true)
						}
						return
					}
					for _, br := range shown.Peek() {
						if !br.GetCurrent() {
							choose(br.GetName(), false)
							return
						}
					}
				}).Label("查找分支").Style(pickerInput)
				field.Focus()
			})
			ui.Box().Style(s.Height(1), s.Margin(4, 0), s.Background(s.Palette.Border))
			ui.Show(creating.Get, func() {
				ui.Row().Style(row, s.Justify(s.End), s.Gap(4), s.Padding(4)).Children(func() {
					ui.Button("返回").Style(theme.Ghost, theme.ButtonXS).OnClick(func() { creating.Set(false); field.Focus() }).Children(func() {
						icon.Of(icon.ArrowLeft, 12)
						ui.Text("返回")
					})
					ui.Button("创建").Style(theme.Primary, theme.ButtonXS).Disabled(func() bool { return strings.TrimSpace(query.Get()) == "" }).
						OnClick(func() { choose(strings.TrimSpace(query.Peek()), true) })
				})
			}, func() {
				ui.Show(func() bool { return !loaded.Get() }, func() {
					ui.Column().Style(s.Height(32), s.Align(s.Center), s.Justify(s.Center)).Children(func() { icon.Spinner(16, "加载中") })
				}, func() {
					ui.Show(func() bool { return len(shown.Get()) == 0 }, func() {
						ui.Text("没有匹配的分支").Style(s.Padding(6, 8), theme.TextXS, muted)
					}, func() {
						ui.List(shown, (*nodev1.Branch).GetName, func(br *nodev1.Branch, _ ui.ListRow) {
							ui.ButtonBase().Label(br.GetName()).Disabled(br.GetCurrent()).Style(branchItem, s.When(br.GetRemote(), muted), s.When(br.GetCurrent(), s.Cursor(s.CursorDefault))).
								OnClick(func() { choose(br.GetName(), false) }).Children(func() {
								icon.Of(icon.Check, 14).Style(s.NoShrink(true), s.Opacity(map[bool]float32{true: 1, false: 0}[br.GetCurrent()]))
								ui.Text(br.GetName()).Style(oneLine)
							})
						}).Label("分支").EstimatedRowHeight(28).Style(s.MaxHeight(240))
					})
				})
				ui.Box().Style(s.Height(1), s.Margin(4, 0), s.Background(s.Palette.Border))
				ui.ButtonBase().Label("新建分支…").Style(branchItem).OnClick(func() { creating.Set(true); field.Focus() }).Children(func() {
					icon.Of(icon.GitBranchPlus, 14).Style(s.TextColor(theme.Subtle), s.NoShrink(true))
					ui.Text("新建分支…")
				})
			})
		})
	}, ui.Placement{Align: s.Start})
}

// branchItem is a row of the branch list: h-7 gap-2 rounded-md px-2
// text-[13px].
var branchItem = s.Of(bare, s.Width(s.Fill), s.Height(28), s.Gap(8), s.Padding(0, 8), s.Radius(theme.RadiusMD), s.FontSize(13), s.FixedLineHeight(20), s.TextAlign(s.Start), hoverable)
