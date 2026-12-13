package editor

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/snippets"
)

// ready shows the open file in the mode its state asks, under its conflict's
// banner; the editor is made anew as the mode changes.
func (v *view) ready() {
	e := v.entryOrNil()
	type key struct {
		mode  Mode
		large bool
	}
	mode := ui.NewMemo(func() key {
		v.p.rev.Get()
		return key{modeOf(v.disk.Get(), e.DiskText != nil, v.tab.Reviewing(), e.Base != nil, e.BaseExists), e.large}
	})
	ui.Show(func() bool { v.p.rev.Get(); return e.SaveError != "" }, func() {
		ui.Row().Style(bannerBox, saveConflict, s.Gap(8)).Role(ui.RoleAlert).Children(func() {
			icon.Of(icon.CircleAlert, 14).Style(s.NoShrink(true))
			ui.Text(func() string { v.p.rev.Get(); return "无法保存 settings.json：" + e.SaveError }).Style(s.MinWidth(0), s.SingleLine(true), s.Grow(1))
		})
	})
	ui.Show(func() bool { v.p.rev.Get(); return e.Notice != "" }, func() {
		ui.Row().Style(bannerBox, saveConflict, s.Gap(8)).Role(ui.RoleAlert).Children(func() {
			icon.Of(icon.CircleAlert, 14).Style(s.NoShrink(true))
			ui.Text(func() string { v.p.rev.Get(); return "片段文件有问题：" + e.Notice }).Style(s.MinWidth(0), s.SingleLine(true), s.Grow(1))
		})
	})
	if e.Path == settings.IDEJSONPath {
		v.followSettings(e)
		ui.Show(func() bool { return v.set.CodeColors().Notice != "" }, func() {
			ui.Text(func() string { return v.set.CodeColors().Notice }).Style(bannerBox, saveConflict)
		})
	}
	ui.Show(func() bool { v.p.rev.Get(); return e.Conflict == DiskChanged || e.Conflict == SaveConflict }, func() { v.banner(e) })
	ui.Show(func() bool { v.p.rev.Get(); return e.Conflict == DiskDeleted }, func() { v.deletedBanner() })
	ui.Show(func() bool { v.p.rev.Get(); return e.Lossy }, func() { v.lossyBanner(e) })
	ui.Box().Style(area).Children(func() {
		ui.DynamicOn(mode.Get, func(k key) {
			if k.mode == Normal {
				v.code(e)
			} else {
				v.diff(e, k.mode)
			}
		})
	})
}

// code is the plain editor of the file.
func (v *view) code(e *Entry) {
	st := &editor.State{Buffer: e.Buffer, GutterDigits: 4, Label: e.Path, RenderFindBar: v.findBar, RenderGoToLine: goToBar}
	v.ends = &lineEnds{st: st, buf: e.Buffer, out: &e.trailing}
	v.lang = v.language(e, st)
	v.snips = v.snippetsOf(e, st)
	var comp *completer
	if !e.large {
		comp = newCompleter(st, e.Buffer, v.lang, v.snips)
		st.OnCompletion = comp.request
	}
	v.hovers(e, st, v.lang)
	v.contextMenu(e, st)
	ui.Watch(v.lookOf(e), func(l, _ look) {
		st.Font, st.LineHeight, st.SoftWrap, st.TabSize, st.Theme, st.Scrollbar = l.font, l.line, l.wrap, l.indent.tabSize, l.theme, l.bar
		st.Indent = map[bool]editor.IndentStyle{true: editor.IndentSpaces, false: editor.IndentTabs}[l.indent.spaces]
		st.Refresh()
	})
	// The user's keys of the editor's commands (package keys' table).
	ui.Watch(keys.Current, func(t, _ *keys.Table) {
		st.Bindings = t.EditorBindings()
		st.Refresh()
	})
	if e.view.set {
		if len(e.view.sels) > 0 {
			st.SetSelections(e.view.sels...)
		}
		for _, line := range e.view.folds {
			st.Fold(line)
		}
	}
	vm := v.vimOf(e, st)
	// The editor's input events have one owner: the bulb of the code actions
	// follows the scrolling, and Vim takes the text typed.
	lang := v.lang
	st.OnInput = func(ev editor.InputEvent) bool {
		if lang != nil {
			lang.acts.input(ev)
			lang.observe(ev)
		}
		return vm.input(ev)
	}
	v.display(e, st, vm)
	h := Active()
	keys.Handle(keys.ConvertIndentToSpaces, func() { h.ConvertIndent(false) })
	keys.Handle(keys.ConvertIndentToTabs, func() { h.ConvertIndent(true) })
	el := editor.View(st).Style(fill).OnKey(func(k ui.KeyEvent) bool { return vm.key(k) || v.own(k, Normal, st, nil) || keys.Dispatch(k) })
	vm.focus = func() { el.Focus() }
	keys.Editor(el)
	if v.lang != nil {
		v.lang.focus = func() { el.Focus() }
	}
	if comp != nil {
		comp.focus = func() { el.Focus() }
	}
	if v.snips != nil {
		v.snips.focus = func() { el.Focus() }
	}
	if e.view.set {
		y := e.view.y
		laidOut(el, func() { st.SetScrollY(y) })
	}
	ui.OnCleanup(func() { e.view = viewState{sels: st.Selections(), y: st.ScrollY(), folds: st.Folded(), set: true} })

	// Monaco's padding above the first line and below the last, and the room
	// it makes for its find bar at the top.
	type pads struct{ lines, top int }
	ui.Watch(func() pads {
		st.Version()
		return pads{e.Buffer.LineCount(), padTop + map[bool]int{true: findHeight}[v.finding.Get()]}
	}, func(p, _ pads) {
		st.SetBlocks([]editor.Block{{Line: 0, Above: true, Height: float32(p.top), Content: room}, {Line: p.lines - 1, Height: padBottom, Content: room}})
	})
	ui.Watch(st.CursorPos, func(pos, _ editor.Pos) { v.moved(e, pos) })
	v.follow(e, st.Version)
	v.git(e, st)
	if v.lang != nil {
		v.lang.mount()
	}
	v.handle(e, func(cmd editor.Command) {
		el.Focus()
		st.Run(cmd)
	}, func(line, col int) {
		st.GoTo(editor.Pos{Line: line, Col: col})
		el.Focus()
	}, func(line int) {
		st.GoTo(editor.Pos{Line: line})
		el.Focus()
		st.ScrollTo(line)
	}, st.Version)
	v.lines(func(r Reveal) {
		line := min(r.Line, e.Buffer.LineCount()) - 1
		st.GoTo(editor.Pos{Line: line})
		if r.Quote != nil {
			selectQuote(st, r.Quote)
		} else if r.End > 0 {
			text := e.Buffer.Line(line)
			st.Select(e.Buffer.Offset(editor.Pos{Line: line, Col: min(r.Col, len(text))}), e.Buffer.Offset(editor.Pos{Line: line, Col: min(r.End, len(text))}))
		}
		// GoTo in an effect wakes no binding of the caret until a method of
		// the State's runs again.
		st.Refresh()
	})
	ui.Show(func() bool { return !st.Selection().Empty() && !v.finding.Get() }, func() {
		v.quoteBar(func() Quote { return e.selection(st.Selection()) })
	})
}

// diff is the file against its baseline, or against the disk, inline,
// editable.
func (v *view) diff(e *Entry, mode Mode) {
	v.snips = nil
	old := e.Base
	if mode == DiskDiff {
		old = editor.NewBuffer(*e.DiskText)
		old.SetLanguage(e.Buffer.Language())
	}
	d := &editor.DiffState{
		Old: old, New: e.Buffer, Layout: editor.DiffUnified, Editable: true, ExpansionLines: revealLines,
		ExpandUnchanged: mode == DiskDiff, RenderFindBar: v.findBar, RenderGoToLine: goToBar, RenderSeparator: separator,
		LineSelection: true,
	}
	ui.Watch(v.lookOf(e), func(l, _ look) {
		d.Font, d.LineHeight, d.Wrap, d.TabSize, d.Theme = l.font, l.line, l.wrap, l.indent.tabSize, l.theme
		d.Refresh()
	})
	ui.Watch(keys.Current, func(t, _ *keys.Table) {
		d.Bindings = yields(mode, t)
		d.Refresh()
	})
	hunks := ui.NewMemoFunc(d.Hunks, slices.Equal)
	active := ui.NewSignal(0)
	r := &review{v: v, e: e, d: d, mode: mode, hunks: hunks, active: active, picked: ui.NewSignal(false), pendingLine: -1}
	el := editor.DiffView(d).Style(fill).
		OnKey(func(k ui.KeyEvent) bool { return v.own(k, mode, nil, r) || keys.Dispatch(k) || runYielded(d, k) }).
		ObserveInput(func(ui.InputEvent) { v.scope.Post(func() { r.moved(); r.pick() }) })
	keys.Editor(el)
	if e.view.set {
		y := e.view.y
		laidOut(el, func() { d.SetScrollY(y) })
	}
	ui.OnCleanup(func() { e.view = viewState{sels: e.view.sels, y: d.ScrollY(), folds: e.view.folds, set: true} })
	laidOut(el, func() {
		r.moved()
		r.centerPending()
	})

	version := func() uint64 { d.Stats(); return e.Buffer.Version() }
	v.follow(e, version)
	v.handle(e, func(cmd editor.Command) {
		d.Focus()
		d.Run(cmd)
	}, func(line, _ int) { r.center(line) }, r.center, version)
	v.lines(r.reveal)
	if mode != DiskDiff {
		r.mount()
	}
	ui.Show(func() bool { return r.picked.Get() && !v.finding.Get() }, func() { v.quoteBar(r.quote) })
}

// padTop and padBottom are the room above the first line and below the last
// of the plain editor, Monaco's padding of 8 and 16.
const (
	padTop    = 8
	padBottom = 16
)

// room fills a block of padding with nothing, as high as it was asked.
func room(e ui.Element, b editor.Block) { e.Style(s.Height(b.Height)) }

// revealLines is how many unchanged lines a click on a fold shows, as
// Monaco's hideUnchangedRegions.revealLineCount.
const revealLines = 20

// laidOut runs fn once the element was first laid out, as what scrolls it
// needs.
func laidOut(el ui.Element, fn func()) {
	done := false
	ui.Watch(func() bool { return el.Size().Get().Height > 0 }, func(on, _ bool) {
		if on && !done {
			done = true
			fn()
		}
	})
}

// moved takes the caret's place: the line the pool keeps, and the caller's.
func (v *view) moved(e *Entry, pos editor.Pos) {
	v.cursor.Set(pos)
	e.cursor = pos.Line + 1
	if v.tab.OnCursor != nil {
		v.tab.OnCursor(pos.Line+1, column16(e.Buffer.Line(pos.Line), pos.Col))
	}
}

// follow sees the buffer's edits: whether it is dirty, and the user's
// typing, which the caller hears of (onUserEdit) but for what the view's own
// actions changed.
func (v *view) follow(e *Entry, version func() uint64) {
	first := true
	ui.Watch(version, func(ver, _ uint64) {
		e.edits.Set(ver)
		v.p.refresh(e)
		if e.doc != nil {
			e.doc.Changed()
		}
		if !first && ver != e.quiet && v.tab.OnUserEdit != nil {
			v.tab.OnUserEdit()
		}
		first = false
	})
}

// lines reveals the line the caller asks for, from 1, as the view shows and
// as it asks again.
func (v *view) lines(reveal func(Reveal)) {
	ui.Watch(v.tab.Line, func(r, _ Reveal) {
		if r.Line > 0 {
			if r.Quote != nil && v.entryOrNil().quoteStale(r.Quote) {
				staleNotice(v.c)
			}
			reveal(r)
		}
	})
}

// own runs the editor's shortcuts of the web's (Monaco's addCommand), which
// go before the editor's keys and the window's: save and quote, and in a
// review accept and reject.
func (v *view) own(k ui.KeyEvent, mode Mode, st *editor.State, r *review) bool {
	switch {
	case st != nil && v.lang != nil && v.lang.menuKey(k):
	case keys.Matches(k, keys.FileSave):
		v.save(false)
	case keys.Matches(k, keys.FormatDocument):
		v.format(false)
	case keys.Matches(k, keys.EditorQuote):
		if st != nil {
			if sel := st.Selection(); !sel.Empty() {
				v.tab.OnQuote(v.entryOrNil().selection(sel))
			}
		} else if r.picked.Peek() {
			v.tab.OnQuote(r.quote())
		}
	case mode == Review || mode == ReviewNew:
		switch {
		case keys.Match(k, "mod+y"):
			r.acceptCurrent()
		case keys.Match(k, "mod+n"):
			r.rejectCurrent()
		case k.Key == ui.KeyEnter && keys.Match(ui.KeyEvent{Mods: k.Mods, Key: ui.KeyA}, "mod+a"):
			r.acceptAll()
		default:
			return false
		}
	default:
		return false
	}
	return true
}

// yields are the keys a diff's editors leave to the view (own) and to the
// window: the review's own, and those of the window's shortcuts and the
// views' own in the table t, which the web gives the app first; then the
// user's keys of the editor's commands. A diff's editors take their keys
// before any handler of the view's, where a plain editor's OnKey goes first.
func yields(mode Mode, t *keys.Table) []editor.Binding {
	var out []editor.Binding
	if mode != DiskDiff {
		for _, key := range []ui.Key{ui.KeyY, ui.KeyN, ui.KeyEnter} {
			out = append(out, editor.Binding{Mods: ui.Cmd, Key: key, Command: editor.NoCommand})
		}
	}
	return append(append(out, t.WindowBindings()...), t.EditorBindings()...)
}

// runYielded does what the editor's binding of a key it yielded does, as the
// user's keys and MyGo's table have it, when the window took the key for
// none of its commands.
func runYielded(d *editor.DiffState, k ui.KeyEvent) bool {
	for _, b := range append(keys.Current().EditorBindings(), editor.DefaultBindings()...) {
		if b.ThenKey == 0 && b.Mods == k.Mods && b.Key == k.Key {
			if b.Command == editor.NoCommand {
				return false
			}
			d.Run(b.Command)
			return true
		}
	}
	return false
}

// handle makes the view the window's editor in use (Active) while it shows.
func (v *view) handle(e *Entry, run func(editor.Command), reveal func(line, col int), top func(line int), version func() uint64) {
	Active().take(&control{
		run:     run,
		text:    func() string { return textOf(e.Buffer) },
		snips:   func() bool { return v.snips != nil },
		snippet: func(sn snippets.Snippet) { v.snips.insert(sn) },
		goTop:   func(line int) { top(max(1, min(line, e.Buffer.LineCount())) - 1) },
		convert: func(tabs bool) { v.convertIndent(e, tabs) },
		tabSize: func(n int) {
			ind := v.indentationOf(e)
			e.indent = &indentation{n, ind.spaces}
			v.opts.Set(v.opts.Peek() + 1)
		},
		spaces: func(on bool) {
			ind := v.indentationOf(e)
			e.indent = &indentation{ind.tabSize, on}
			v.opts.Set(v.opts.Peek() + 1)
		},
		eol: func(eol string) {
			// Not an edit: no version tells of it.
			e.Buffer.SetLineEnding(map[string]string{"LF": "\n", "CRLF": "\r\n"}[eol])
			v.p.refresh(e)
			v.opts.Set(v.opts.Peek() + 1)
		},
		language: func(id string) {
			e.language = id
			v.applyLanguage(e)
			v.opts.Set(v.opts.Peek() + 1)
		},
		revealPoint: func(line, col int) {
			l := max(1, min(line, e.Buffer.LineCount())) - 1
			reveal(l, byteColumn(e.Buffer.Line(l), col))
		},
	}, version, func() *Status {
		pos := v.cursor.Get()
		v.opts.Get()
		v.p.rev.Get()
		ind := v.indentationOf(e)
		eol := "LF"
		if e.Buffer.LineEnding() == "\r\n" {
			eol = "CRLF"
		}
		// Reopening the file in another encoding replaces the buffer before the
		// caret has been put back in it.
		line := min(pos.Line, e.Buffer.LineCount()-1)
		text := e.Buffer.Line(line)
		return &Status{
			WsKey: e.WsKey, Path: e.Path, Line: line + 1, Column: column16(text, min(pos.Col, len(text))),
			TabSize: ind.tabSize, InsertSpaces: ind.spaces, EOL: eol, Language: e.languageOf(), Encoding: e.Encoding, Lossy: e.Lossy,
		}
	})
}

func (e *Entry) quoteSnapshot() Quote {
	var q Quote
	q.Path, q.Version, q.BaseSHA, q.Dirty = e.Path, e.Buffer.Version(), e.Sha, e.dirty
	return q
}

// A selection ending at the start of a line leaves that line out.
func (e *Entry) selection(sel editor.Selection) Quote {
	from, to := sel.Start(), sel.End()
	b := e.Buffer
	start, end := b.Pos(from), b.Pos(to)
	q := e.quoteSnapshot()
	q.Text = b.Slice(from, to)
	if end.Col == 0 {
		end = b.Pos(to - 1)
	}
	q.StartLine, q.EndLine = start.Line+1, end.Line+1
	q.StartColumn = column16(b.Line(start.Line), start.Col)
	q.EndColumn = column16(b.Line(end.Line), end.Col)
	return q
}

// save writes the file (mod+S), telling what failed; then runs after it,
// whatever came of it.
func (v *view) save(force bool, then ...func()) {
	e := v.entryOrNil()
	v.p.save(e, force, e.sentEncoding(), func(err error) {
		if err != nil {
			toastError(v.c, "保存失败", err)
		}
		for _, fn := range then {
			fn()
		}
	})
}

// followSettings keeps a clean settings document as the settings change
// from the settings pages.
func (v *view) followSettings(e *Entry) {
	ui.Watch(v.set.IDEJSONBound, func(text, _ string) {
		if !e.dirty && text != textOf(e.Buffer) {
			v.p.sync(e, text, "")
		}
	})
}
