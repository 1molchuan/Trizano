package editor

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	menus "github.com/1molchuan/trizano/native/app/menu"
	"github.com/1molchuan/trizano/native/app/screen"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Code actions: what the file's server offers to do at the caret, asked for
// as the caret rests on a line; a lightbulb beside the line's number while
// there are quick fixes, brighter when the server prefers one; its menu
// (the bulb, mod+.) lists the quick fixes first and the other kinds in
// groups. An action's edits of the files the window holds come into their
// buffers as one edit each, which an undo takes back; the node writes the
// others, which a toast tells of.

const (
	// actionsDelay is how long the caret rests before the actions of its
	// line are asked for: not at each key, soon enough for the bulb to keep
	// up.
	actionsDelay = 250 * time.Millisecond
	// bulbSize is the lightbulb's, a little under a line of code.
	bulbSize = 16
	// actionsWidth is the menu's width: room for a server's titles.
	actionsWidth = 320
)

var (
	// The lightbulb: at the gutter's left edge, on the caret's line.
	bulbBox = s.Of(s.Position(s.Absolute), s.Left(2), s.Width(bulbSize), s.Height(bulbSize), s.Align(s.Center), s.Justify(s.Center),
		s.Radius(theme.RadiusSM), s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)))
	bulbOff = s.Of(s.Opacity(0))
	// The groups of the menu: their titles, muted.
	actionsHead = s.Of(s.Padding(6, 8, 2), theme.TextXS, s.TextColor(s.Palette.TextMuted))
)

// actionGroups are the kinds of code action the menu groups the actions of,
// in its order after the quick fixes, with their names.
var actionGroups = []struct{ kind, name string }{{"refactor", "重构"}, {"source", "源代码操作"}, {"", "其他"}}

// fixes are the code actions of a plain editor's file.
type fixes struct {
	ls *session
	// list is the last answer, of the buffer's version at, for the lines
	// from first to last, of the kinds only (all for nil); bulb says the
	// caret's line has quick fixes, 2 when the server prefers one, and top
	// is where the bulb shows.
	list        *nodev1.CodeActionsResponse
	at          uint64
	first, last int
	only        []string
	bulb        *ui.Signal[int]
	top         *ui.Signal[float32]
	// open says the menu shows.
	open *ui.Signal[bool]
	// stop drops the answer awaited, later the question to come.
	stop, later func()
	// busy says what the user asked for is under way, its question or its
	// doing: the questions asked as the caret rests wait, for the node keeps
	// only the last list of a lease, which the action is of.
	busy bool
}

// Actions are the code actions of the plain editor of a window shown last,
// for the window's commands: mod+., the menus.
type Actions struct{ cur *ui.Signal[*session] }

var (
	actsMu sync.Mutex
	acts   = map[*ui.Context]*Actions{}
)

// CodeActions returns the code actions of the window whose view is being
// made.
func CodeActions() *Actions {
	actsMu.Lock()
	defer actsMu.Unlock()
	c := ui.Current()
	a, ok := acts[c]
	if !ok {
		a = &Actions{cur: ui.NewSignal[*session](nil)}
		acts[c] = a
		screen.OnClose(c, func() { actsMu.Lock(); delete(acts, c); actsMu.Unlock() })
	}
	return a
}

// Offers says the file shown has a server that offers actions of a kind, or
// of any kind for ""; a binding calling it follows that.
func (a *Actions) Offers(kind string) bool {
	ls := a.cur.Get()
	return ls != nil && ls.offers(kind)
}

// offers says the file's server offers actions of a kind, or of any kind
// for "": a binding calling it follows that.
func (ls *session) offers(kind string) bool {
	st := ls.status()
	kinds := st.GetCodeActionKinds()
	return st.GetCodeActions() && !ls.sp.Lacks("CodeActions") && (kind == "" || len(kinds) == 0 || slices.ContainsFunc(kinds, func(k string) bool {
		return kindOf(kind, k) || kindOf(k, kind)
	}))
}

// QuickFix shows the menu of the actions at the caret, as mod+. does.
func (a *Actions) QuickFix() {
	if ls := a.cur.Peek(); ls != nil {
		ls.acts.show()
	}
}

// Run does the action of a kind on the whole file, as organizing its
// imports: the one there is, a menu of them when there are more; none
// found is said in words.
func (a *Actions) Run(kind, none string) {
	if ls := a.cur.Peek(); ls != nil {
		ls.acts.run(kind, none)
	}
}

// codeActions hooks the actions up to the plain editor being made, inside
// the box it fills: the bulb, its menu, and asking as the caret rests.
func (ls *session) codeActions() {
	a := &fixes{ls: ls, bulb: ui.NewSignal(0), top: ui.NewSignal(float32(0)), open: ui.NewSignal(false), stop: func() {}, later: func() {}}
	ls.acts = a
	cur := CodeActions().cur
	ui.Watch(func() bool { return true }, func(bool, bool) { cur.Set(ls) })
	ui.OnCleanup(func() {
		a.stop()
		a.later()
		if cur.Peek() == ls {
			cur.Set(nil)
		}
	})
	st := ls.st
	// The problems the server finds come after the text, and bring their
	// fixes: the last set told of the file stands for them.
	type key struct {
		line    int
		version uint64
		rev     int
		on      bool
		sets    int
		last    *nodev1.DocumentDiagnostics
	}
	ui.Watch(func() key {
		k := key{line: st.CursorPos().Line, version: st.Version(), rev: ls.doc.Rev.Get(), on: ls.offers("")}
		if sets := ls.sp.DiagnosticsOf(ls.e.Path); len(sets) > 0 {
			k.sets, k.last = len(sets), sets[len(sets)-1]
		}
		return k
	}, func(k, _ key) {
		if a.busy || a.open.Peek() {
			return
		}
		a.stop()
		a.later()
		a.bulb.Set(0)
		if k.on {
			a.later = ls.v.c.After(actionsDelay, func() { a.ask(k.line, k.line, nil, false, func() {}) })
		}
	})
	mb := ui.MenuBase(a.open)
	mb.Trigger.Label("快速修复").Tooltip(func() string {
		if k := keys.KeysOf(keys.EditorQuickFix); k != "" {
			return "显示代码操作 (" + keys.Label(k) + ")"
		}
		return "显示代码操作"
	}).KeepFocus().PassThrough(func() bool { return a.bulb.Get() == 0 }).AccessHidden(func() bool { return a.bulb.Get() == 0 }).
		Style(bulbBox, s.Top(func() s.Length { return s.Px(a.top.Get()) }), s.When(func() bool { return a.bulb.Get() == 0 }, bulbOff)).Children(func() {
		icon.Of(icon.Lightbulb, 14).Style(s.TextColor(func() s.Color {
			if a.bulb.Get() == 2 {
				return theme.WarningForeground
			}
			return theme.Subtle
		}))
	})
	mb.Popup(func(p ui.Element) {
		menus.Panel(p, actionsWidth)
		a.menu(mb, a.list, a.at)
	}, ui.Placement{Align: s.Start})
	ui.Watch(a.open.Get, func(on, was bool) {
		if was && !on {
			ls.focus()
		}
	})
}

// input sees the editor's input events (mount): the editor scrolls under the
// bulb, which follows its line.
func (a *fixes) input(ev editor.InputEvent) {
	if a.bulb.Peek() > 0 && (ev.Kind == editor.InputScroll || ev.Kind == editor.InputPointerMove) {
		a.ls.v.c.Post(a.place)
	}
}

// ask asks for the actions of the lines from first to last, of only those
// kinds, and then has them; asked says the user asked, whose failure is
// told.
func (a *fixes) ask(first, last int, only []string, asked bool, then func()) {
	ls := a.ls
	buf := ls.e.Buffer
	version := buf.Version()
	var res *nodev1.CodeActionsResponse
	a.stop()
	a.stop = ls.ask(version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		end := snap.Offset(editor.Pos{Line: last, Col: len(snap.Line(last))})
		r := &nodev1.Range{Start: &nodev1.Position{Line: int32(first)}, End: positionAt(snap, end)}
		res, err = ls.sp.Client().CodeActions(ctx, &nodev1.CodeActionsRequest{Doc: doc, Version: node, Range: r, Only: only})
		return err
	}, func(err error) {
		if err != nil {
			if asked {
				a.busy = false
				ls.failed(err, true)
			} else if err != errStale {
				ls.sp.Quietly("CodeActions", err)
			}
			return
		}
		a.list, a.at, a.first, a.last, a.only = res, version, first, last, only
		if only == nil {
			bulb := 0
			for _, it := range res.GetActions() {
				if kindOf(it.GetKind(), "quickfix") {
					bulb = max(bulb, map[bool]int{false: 1, true: 2}[it.GetPreferred()])
				}
			}
			a.bulb.Set(bulb)
			a.place()
		}
		then()
	})
}

// kindOf says a kind of action is of a group of kinds, or is it.
func kindOf(kind, group string) bool { return kind == group || strings.HasPrefix(kind, group+".") }

// place puts the bulb by its line, as the editor shows it now.
func (a *fixes) place() {
	st := a.ls.st
	r, ok := st.Rect(st.Buffer.Offset(editor.Pos{Line: a.first}))
	if ok {
		a.top.Set(r.Y + (r.H-bulbSize)/2)
	}
}

// show shows the menu of the actions of the caret's lines, asking for them
// unless the last answer is of the buffer and those lines.
func (a *fixes) show() {
	st := a.ls.st
	sel := st.Selection()
	first, last := st.Buffer.Pos(min(sel.Anchor, sel.Head)).Line, st.Buffer.Pos(max(sel.Anchor, sel.Head)).Line
	open := func() {
		a.busy = false
		if len(a.list.GetActions()) == 0 {
			toast.Show(a.ls.v.c, toast.Toast{Title: "这里没有可用的代码操作"})
			return
		}
		a.open.Set(true)
	}
	if a.list != nil && a.only == nil && a.at == st.Buffer.Version() && a.first == first && a.last == last {
		a.place()
		open()
		return
	}
	a.busy = true
	a.later()
	a.ask(first, last, nil, true, open)
}

// run does the action of a kind on the whole file: the one found, or a menu
// of those found.
func (a *fixes) run(kind, none string) {
	buf := a.ls.e.Buffer
	a.busy = true
	a.later()
	a.ask(0, buf.LineCount()-1, []string{kind}, true, func() {
		switch list := a.list.GetActions(); len(list) {
		case 0:
			a.busy = false
			toast.Show(a.ls.v.c, toast.Toast{Title: none})
		case 1:
			a.apply(a.list, 0, a.at)
		default:
			a.busy = false
			a.open.Set(true)
		}
	})
}

// menu makes the menu of a list of actions, of the buffer's version at: the
// quick fixes, then the others in groups of their kinds, each group in a
// submenu of its own when there are more than one.
func (a *fixes) menu(m *ui.MenuParts, list *nodev1.CodeActionsResponse, at uint64) {
	type group struct {
		name  string
		items []int
	}
	var fixes []int
	groups := make([]group, len(actionGroups))
	for i, it := range list.GetActions() {
		if kindOf(it.GetKind(), "quickfix") {
			fixes = append(fixes, i)
			continue
		}
		for g, ag := range actionGroups {
			if ag.kind == "" || kindOf(it.GetKind(), ag.kind) {
				groups[g].name = ag.name
				groups[g].items = append(groups[g].items, i)
				break
			}
		}
	}
	groups = slices.DeleteFunc(groups, func(g group) bool { return len(g.items) == 0 })
	item := func(m *ui.MenuParts, i int) {
		it := list.GetActions()[i]
		var ic *ui.SVG
		if kindOf(it.GetKind(), "quickfix") {
			ic = icon.Lightbulb
		}
		el := menus.Web.Item(m, ic, it.GetTitle()).OnClick(func() { a.apply(list, i, at) })
		if it.GetPreferred() {
			el.Style(s.FontWeight(s.Medium))
		}
	}
	for _, i := range fixes {
		item(m, i)
	}
	for _, g := range groups {
		if len(fixes) > 0 || len(groups) > 1 {
			menus.Separator(m)
		}
		if len(groups) > 1 {
			menus.Web.Sub(m, nil, g.name, actionsWidth, nil, func(sub *ui.MenuParts) {
				for _, i := range g.items {
					item(sub, i)
				}
			})
			continue
		}
		if len(fixes) > 0 {
			ui.Text(g.name).Style(actionsHead)
		}
		for _, i := range g.items {
			item(m, i)
		}
	}
}

// apply does an action of a list, of the buffer's version at, and tells
// what came of it beyond the file.
func (a *fixes) apply(list *nodev1.CodeActionsResponse, i int, at uint64) {
	ls := a.ls
	var res *nodev1.ApplyCodeActionResponse
	a.busy = true
	a.later()
	ls.ask(at, func(ctx context.Context, doc *nodev1.DocumentRef, _ int64, _ editor.Snapshot) (err error) {
		res, err = ls.sp.Client().ApplyCodeAction(ctx, &nodev1.ApplyCodeActionRequest{Doc: doc, List: list.GetList(), Index: int32(i)})
		return err
	}, func(err error) {
		// Before the edits, which the caret's line is asked of again after.
		a.busy = false
		if err == errStale {
			toast.Show(ls.v.c, toast.Toast{Title: "文件在此期间改动了，没有应用这个操作", Tone: toast.Warning})
			return
		}
		if err != nil {
			ls.failed(err, true)
			return
		}
		skipped := ls.v.p.land(ls.e.WsKey, res.GetEdits())
		skipped = append(skipped, res.GetSkipped()...)
		others := len(res.GetWritten())
		for _, e := range res.GetEdits() {
			if e.GetPath() != ls.e.Path && !slices.ContainsFunc(skipped, func(k *nodev1.SkippedEdit) bool { return k.GetPath() == e.GetPath() }) {
				others++
			}
		}
		tellLanded(ls.v.c, others, skipped)
		ls.focus()
	})
}

// tellLanded tells what an action did beyond the file: how many other files
// it changed, and those it left with why. Nothing is told of the file alone.
func tellLanded(c *ui.Context, others int, skipped []*nodev1.SkippedEdit) {
	if others == 0 && len(skipped) == 0 {
		return
	}
	t := toast.Toast{Title: fmt.Sprintf("另外修改了 %d 个文件", others)}
	if others == 0 {
		t.Title = fmt.Sprintf("有 %d 个文件没有修改", len(skipped))
	}
	var why []string
	for _, k := range skipped {
		why = append(why, "没有修改 "+k.GetPath()+"："+k.GetReason())
	}
	if len(why) > 0 {
		t.Description, t.Tone = strings.Join(why, "\n"), toast.Warning
	}
	toast.Show(c, t)
}

// land makes the edits an action gives back in the buffers of the files of a
// workspace the pool holds, each file's as one edit, which one undo takes
// back; those of a file whose buffer changed since the version they are of
// are left, and returned.
func (p *Models) land(wsKey string, edits []*nodev1.DocumentEdits) (skipped []*nodev1.SkippedEdit) {
	for _, de := range edits {
		e := p.entries[modelKey(wsKey, de.GetPath())]
		var snap editor.Snapshot
		ok := e != nil && e.doc != nil
		if ok {
			snap, ok = e.doc.Snapshot(de.GetVersion())
		}
		if !ok || snap.Version() != e.Buffer.Version() {
			skipped = append(skipped, &nodev1.SkippedEdit{Path: de.GetPath(), Reason: "文件在此期间改动了"})
			continue
		}
		out := make([]editor.Edit, len(de.GetEdits()))
		for i, t := range de.GetEdits() {
			out[i] = editor.Edit{Start: offsetOf(snap, t.GetRange().GetStart()), End: offsetOf(snap, t.GetRange().GetEnd()), Text: t.GetText()}
		}
		e.Buffer.Edit(out...)
		p.refresh(e)
		e.doc.Changed()
	}
	return skipped
}
