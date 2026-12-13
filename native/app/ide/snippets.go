package ide

import (
	"context"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/editor"
	"github.com/1molchuan/trizano/native/app/fuzzy"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/overlay"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/snippets"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The project's code snippets: its .vscode/*.code-snippets files are read as
// the project opens and again as the files change, the commands insert one,
// wrap the selection in one, open the user's and make a file of the project's,
// and the snippets are in the editor's completions (editor/snippets.go).

var (
	snippetPrefix = s.Of(theme.Mono, s.FontSize(13), s.NoShrink(true), s.MaxWidth(180), s.SingleLine(true))
	snippetTag    = s.Of(s.NoShrink(true), theme.TextXS, muted)
	snippetLabel  = s.Of(theme.TextXS, muted)
)

// snippetState is the picker of snippets and the dialog that names a new file.
type snippetState struct {
	b      *bench
	open   *ui.Signal[bool]
	naming *ui.Signal[bool]
	// wrap says the picker lists the snippets that wrap the selection, and
	// list those it offers, both as it was opened.
	wrap bool
	list []snippets.Snippet
	pick func(snippets.Snippet)
}

// snippets reads the project's snippet files as it opens and again as its
// files change: as an agent's turn ends, as a review changes, or as the
// explorer refreshes.
func (b *bench) snippets() {
	st := &snippetState{b: b, open: ui.NewSignal(false), naming: ui.NewSignal(false)}
	b.snips = st
	store := snippets.Of(b.m, b.act)
	type changed struct {
		files  int
		review uint64
	}
	ui.Watch(func() changed {
		var rev uint64
		if c := b.rv.Counts.Get(); c != nil {
			rev = c.Rev
		}
		return changed{b.files.Version(b.wsKey).Get(), rev}
	}, func(changed, changed) { store.Reload(b.rpc, b.wsKey, b.node, b.wsName) })
	ui.DialogBase(st.open, st.picker)
	ui.Show(st.naming.Get, st.nameDialog)
}

// snippetCommands are the commands of snippets, which have no keys.
func (b *bench) snippetCommands(h *editor.Handle) []IdeCommand {
	cannot := !ui.Untrack(h.CanInsertSnippet)
	words := []string{"snippet", "代码片段", "片段"}
	return []IdeCommand{
		{ID: "snippets.insert", Menu: "edit", Group: 5, Title: "片段：插入片段…", Keywords: words, Disabled: cannot, Run: func() { b.snips.show(h, false) }},
		{ID: "snippets.wrap", Menu: "edit", Group: 5, Title: "片段：用片段包裹选区…", Keywords: append([]string{"wrap", "包裹", "选区"}, words...), Disabled: cannot, Run: func() { b.snips.show(h, true) }},
		{ID: "snippets.configure", Menu: "edit", Group: 5, Title: "片段：配置用户片段", Keywords: append([]string{"user", "用户"}, words...),
			Run: func() { b.ps.ShowFile(b.wsKey, settings.SnippetsPath, 0) }},
		{ID: "snippets.newWorkspaceFile", Menu: "edit", Group: 5, Title: "片段：新建工作区片段文件", Keywords: append([]string{"workspace", "工作区", "新建"}, words...),
			Run: func() { b.snips.naming.Set(true) }},
	}
}

// show lists the snippets of the open file's language, those that wrap the
// selection with wrap, and picks one to put in.
func (st *snippetState) show(h *editor.Handle, wrap bool) {
	b := st.b
	list := snippets.Of(b.m, b.act).For(b.wsKey, h.Status.Peek().Language)
	if wrap {
		list = slices.DeleteFunc(list, func(sn snippets.Snippet) bool { return !sn.WrapsSelection() })
	}
	st.wrap, st.list = wrap, list
	st.open.Set(true)
	st.pick = func(sn snippets.Snippet) {
		st.open.Set(false)
		// The put-in waits for the list to close and give the focus back.
		b.c.Post(func() { h.InsertSnippet(sn) })
	}
}

// found is a snippet the picker lists, with the query's match in its text.
type found struct {
	sn    snippets.Snippet
	score int
}

// picker is the list of snippets, built as the palette is: found by typing,
// Enter puts the one chosen in.
func (st *snippetState) picker(backdrop, panel ui.Element) {
	c := st.b.c
	overlay.Cover()
	size := c.Size()
	title := "插入片段…"
	if st.wrap {
		title = "用片段包裹选区…"
	}
	backdrop.Style(s.Background(theme.CommandScrim), s.Justify(s.Start), s.Dynamic(func() s.Attr { return s.Padding(size.Get().Height*gotoTop, 0, 0, 0) }))
	panel.Label(title).Style(gotoBox, s.Dynamic(func() s.Attr { return s.Width(min(gotoMax, size.Get().Width*gotoWidth)) }))

	query := ui.NewSignal("")
	active := ui.NewSignal(0)
	picks := ui.NewMemoFunc(func() []*found {
		var out []*found
		for _, sn := range st.list {
			f := &found{sn: sn}
			if strings.TrimSpace(query.Get()) != "" {
				m, ok := fuzzy.Find(query.Get(), strings.Join(sn.Prefixes, " ")+" "+sn.Name+" "+sn.Description)
				if !ok {
					continue
				}
				f.score = m.Score
			}
			out = append(out, f)
		}
		slices.SortStableFunc(out, func(a, b *found) int { return b.score - a.score })
		return out
	}, func(a, b []*found) bool { return slices.Equal(a, b) })
	current := ui.NewMemo(func() int { return min(active.Get(), len(picks.Get())-1) })
	chosen := ui.NewSelector(current)
	var list *ui.ListElement[*found, *found]
	ui.Watch(query.Get, func(string, string) { active.Set(0) })
	move := func(by int) {
		if n := len(picks.Peek()); n > 0 {
			active.Set((current.Peek() + by + n) % n)
			list.ScrollTo(current.Peek(), 0)
		}
	}
	ui.Row().Style(gotoField).Children(func() {
		icon.Of(icon.Code, 16).Style(s.TextColor(s.Palette.TextMuted))
		ui.TextInputBase(query).Placeholder(title).OnSubmit(func() {
			if l := picks.Peek(); len(l) > 0 {
				st.pick(l[current.Peek()].sn)
			}
		}).Label(title).Style(gotoInput).Focus()
	}).OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyDown:
			move(1)
		case ui.KeyUp:
			move(-1)
		default:
			return false
		}
		return true
	})
	ui.Column().Style(gotoList, s.Dynamic(func() s.Attr { return s.MaxHeight(size.Get().Height * gotoListShare) })).Children(func() {
		ui.Show(func() bool { return len(picks.Get()) == 0 }, func() {
			ui.Column().Style(gotoNone).Children(func() {
				ui.Text(func() string {
					switch {
					case len(st.list) > 0:
						return "没有匹配的片段"
					case st.wrap:
						return "没有用到选中文字（$TM_SELECTED_TEXT）的片段"
					}
					return "没有适用于当前语言的片段"
				}).Style(s.TextColor(s.Palette.TextMuted), theme.TextSM)
			})
		}, func() {
			list = ui.List(picks, func(f *found) *found { return f }, func(f *found, row ui.ListRow) {
				ui.Row().Label(f.sn.Name).Style(gotoRow, s.When(func() bool { return chosen.Is(row.Index()) }, s.Background(s.Palette.SurfaceHover))).
					OnClick(func() { st.pick(f.sn) }).OnPointerMove(func(float32, float32) { active.Set(row.Index()) }).Children(func() {
					ui.Text(strings.Join(f.sn.Prefixes, " ")).Style(snippetPrefix)
					ui.Text(func() string { return describe(f.sn) }).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), muted)
					ui.Text(map[snippets.Level]string{snippets.Workspace: "工作区", snippets.User: "用户"}[f.sn.Level]).Style(snippetTag)
				})
			}).Label("片段").EstimatedRowHeight(36).Style(s.MinHeight(0))
		})
	})
}

// describe is what a snippet says of itself: its description, else its name.
func describe(sn snippets.Snippet) string {
	if sn.Description != "" {
		return sn.Description
	}
	return sn.Name
}

// nameDialog asks the name of a snippet file of the project, which is made
// in its .vscode folder holding the explanation of the format, and opened.
func (st *snippetState) nameDialog() {
	b := st.b
	name := ui.NewSignal("")
	failure := ui.NewSignal("")
	busy := ui.NewSignal(false)
	close := func() { st.naming.Set(false) }
	file := func() string {
		return snippets.Dir + "/" + strings.TrimSuffix(strings.TrimSpace(name.Get()), snippets.Ext) + snippets.Ext
	}
	valid := func() bool {
		n := strings.TrimSuffix(strings.TrimSpace(name.Get()), snippets.Ext)
		return n != "" && !strings.ContainsAny(n, `/\`)
	}
	create := func() {
		if busy.Peek() || !valid() {
			return
		}
		busy.Set(true)
		path := ui.Untrack(file)
		b.rpc.Do(func(ctx context.Context) error {
			_, err := b.act.Node(b.node).Files.WriteFile(ctx, &nodev1.WriteFileRequest{Workspace: b.wsName, Path: path, Text: snippets.Example})
			return err
		}, func(err error) {
			busy.Set(false)
			if err != nil {
				failure.Set(toast.Message(err))
				return
			}
			close()
			b.files.Refresh(b.wsKey)
			b.ps.ShowFile(b.wsKey, path, 0)
		})
	}
	dialog.Frame(b.c, dialog.Options{Label: "新建工作区片段文件", MaxWidth: 512, Close: close}, func(wide func() bool) {
		dialog.Header(wide, nil, "新建工作区片段文件", "文件放在项目的 .vscode 文件夹里，项目里所有人都能用，VS Code 也认。")
		dialog.Panel(s.Gap(8), func() {
			ui.Column().Style(s.Gap(6)).Children(func() {
				ui.Text("文件名").Style(snippetLabel)
				ui.TextInput(name).Placeholder("例如：team").OnSubmit(create).Label("文件名").AutoFocus().Style(theme.Field)
				ui.Show(valid, func() { ui.Text(func() string { return "将创建 " + file() }).Style(snippetLabel) })
				ui.Show(func() bool { return failure.Get() != "" }, func() {
					ui.Text(failure.Get).Style(theme.TextXS, s.TextColor(s.Palette.Danger))
				})
			})
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("取消").Style(theme.Ghost, tall).OnClick(close)
			ui.Button("创建并打开").Style(theme.Primary, tall).Disabled(func() bool { return busy.Get() || !valid() }).OnClick(create)
		})
	})
}
