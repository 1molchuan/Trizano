package editor

import (
	"context"
	"errors"
	"path"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"connectrpc.com/connect/v2"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"google.golang.org/protobuf/proto"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/app/icon"
	"github.com/1molchuan/trizano/native/app/keys"
	"github.com/1molchuan/trizano/native/app/settings"
	"github.com/1molchuan/trizano/native/app/theme"
	"github.com/1molchuan/trizano/native/app/toast"
	"github.com/1molchuan/trizano/native/state"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// Formatting a file: the node formats the buffer's text with the formatter it
// has for the file (FormatService), and the text comes back as one step of
// undo that changes only the lines that differ, so the caret and the scroll
// stay where they were. The text is the buffer's, saved or not; a buffer
// edited while the node worked keeps what was typed, and the result is let go.
//
// The file's language server formats it instead (LanguageService.Formatting)
// when the node's settings say "lsp" for the file, or when no formatter the
// node has for it is installed and the server formats; its edits come as
// one step of undo too. "用…格式化" lists it as 语言服务器（名字）.

// saveWait is how long saving waits for the formatter before it writes the
// file as it is: a save is a keystroke, which should not hang on a tool that
// is slow to start.
const saveWait = 3 * time.Second

// errEdited is why a result was let go: the buffer changed while the node
// formatted it.
var errEdited = errors.New("文档在格式化时被改动，已放弃这次格式化的结果")

// byServer names the file's language server among the formatters, as the
// node's settings do.
const byServer = "lsp"

// formatHost is a window's formatting: the question of which formatter to use,
// and what saving has already told, which it does not tell again.
type formatHost struct {
	c       *ui.Context
	set     *settings.Settings
	picking *ui.Signal[*formatAsk]
	told    map[string]bool
}

// formatAsk is the question "用…格式化": the file, and what its node has for it.
type formatAsk struct {
	e    *Entry
	list *nodev1.ListFormattersResponse
}

// hostFormat makes the window's formatting and shows its question. Host calls
// it, in the window's view.
func (p *Models) hostFormat() {
	h := &formatHost{c: ui.Current(), set: settings.Use(), picking: ui.NewSignalFunc[*formatAsk](nil, nil), told: map[string]bool{}}
	p.fmt = h
	ui.DynamicOn(h.picking.Get, func(q *formatAsk) {
		if q != nil {
			p.pickDialog(q)
		}
	})
}

// format asks the pool to format the file of a view, or which formatter to use.
func (v *view) format(pick bool) {
	e := v.entryOrNil()
	if pick {
		v.p.FormatWith(e.WsKey, e.Path)
	} else {
		v.p.Format(e.WsKey, e.Path, "")
	}
}

// indentNow is the indentation the file has now, as indentationOf tells it for
// a view.
func (e *Entry) indentNow(set *settings.Settings) indentation {
	lang := canonical(e.languageOf())
	switch {
	case e.indent != nil:
		return *e.indent
	case !set.EditorDetectIndent.For(lang):
	case e.detected.Style == editor.IndentSpaces:
		return indentation{e.detected.Width, true}
	case e.detected.Style == editor.IndentTabs:
		return indentation{set.EditorTabSize.For(lang), false}
	}
	return indentation{set.EditorTabSize.For(lang), set.EditorInsertSpaces.For(lang)}
}

// formatted has a text of the file formatted, waiting no longer than wait
// unless that is 0. done is told the text made, which formatter ran, and what
// went wrong, errEdited when the buffer was edited meanwhile, which leaves
// the text no place to go. The formatter is the node's one called name, the
// file's language server for byServer, and for "" the one the settings
// choose: the server when they name it or when no formatter of the node's is
// installed. The server formats the buffer's text, which it holds, whatever
// text is.
func (p *Models) formatted(e *Entry, text, name string, wait time.Duration, done func(out, used string, err error)) {
	switch {
	case name == byServer:
		p.formattedByServer(e, nil, wait, done)
		return
	case name == "" && serverFormats(e, false):
		var res *nodev1.ListFormattersResponse
		p.scope.Do(func(ctx context.Context) (err error) {
			res, err = p.act.Node(e.Node).Format.ListFormatters(ctx, &nodev1.ListFormattersRequest{Workspace: e.Workspace, Path: e.Path})
			return err
		}, func(err error) {
			switch {
			case err != nil:
				done("", "", err)
			case res.GetConfigured() == byServer || res.GetConfigured() == "" && !slices.ContainsFunc(res.GetFormatters(), (*nodev1.FormatterInfo).GetInstalled):
				p.formattedByServer(e, nil, wait, done)
			default:
				p.formattedByNode(e, text, "", wait, done)
			}
		})
		return
	}
	p.formattedByNode(e, text, name, wait, done)
}

// serverFormats says the file's language server formats it, or its ranges.
func serverFormats(e *Entry, ranges bool) bool {
	if e.doc == nil {
		return false
	}
	st := ui.Untrack(e.doc.Status)
	call, can := "Formatting", st.GetFormatting()
	if ranges {
		call, can = "RangeFormatting", st.GetRangeFormatting()
	}
	return can && !ui.Untrack(func() bool { return e.doc.Space().Lacks(call) })
}

// formattedByServer has the file's language server format the buffer's text,
// or the range r of it (offsets of the buffer's text now), waiting no longer
// than wait unless that is 0, and tells done the text its edits make of it.
func (p *Models) formattedByServer(e *Entry, r *[2]int, wait time.Duration, done func(out, used string, err error)) {
	ind := e.indentNow(p.fmt.set)
	var edits []*nodev1.TextEdit
	var at editor.Snapshot
	over := false
	stop := e.doc.Ask(p.scope, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) error {
		at = snap
		if r == nil {
			res, err := e.doc.Space().Client().Formatting(ctx, &nodev1.FormattingRequest{Doc: doc, Version: node, TabSize: int32(ind.tabSize), InsertSpaces: ind.spaces})
			edits = res.GetEdits()
			return err
		}
		res, err := e.doc.Space().Client().RangeFormatting(ctx, &nodev1.RangeFormattingRequest{Doc: doc, Version: node, TabSize: int32(ind.tabSize), InsertSpaces: ind.spaces,
			Range: &nodev1.Range{Start: positionAt(snap, r[0]), End: positionAt(snap, r[1])}})
		edits = res.GetEdits()
		return err
	}, func(err error) {
		if over {
			return
		}
		over = true
		out := ""
		switch {
		case err != nil:
		case p.entries[modelKey(e.WsKey, e.Path)] != e || e.Buffer.Version() != at.Version():
			err = errEdited
		default:
			// The edits are all of the text asked about: made at once.
			all := make([]editor.Edit, len(edits))
			for i, t := range edits {
				all[i] = editor.Edit{Start: offsetOf(at, t.GetRange().GetStart()), End: offsetOf(at, t.GetRange().GetEnd()), Text: t.GetText()}
			}
			made := editor.NewBuffer(at.String())
			made.Edit(all...)
			out = made.String()
		}
		done(out, byServer, err)
	})
	if wait > 0 {
		// The text goes to the node first, which the wait takes in too.
		p.fmt.c.After(wait, func() {
			if !over {
				over = true
				stop()
				done("", byServer, connect.Errorf(connect.CodeDeadlineExceeded, "语言服务器超过 %d 秒没有格式化完", int(wait/time.Second)))
			}
		})
	}
}

// formatRange has the file's language server format the range r of the
// buffer's text and puts the result in the buffer as one step of undo.
func (p *Models) formatRange(e *Entry, r [2]int, done func(error)) {
	before := e.Buffer.String()
	p.formattedByServer(e, &r, 0, func(out, _ string, err error) {
		if err == nil {
			p.put(e, before, out)
		}
		done(err)
	})
}

// formattedByNode has the node format text with the formatter name, or the
// one it has for the file when name is "", as formatted.
func (p *Models) formattedByNode(e *Entry, text, name string, wait time.Duration, done func(out, used string, err error)) {
	ind := e.indentNow(p.fmt.set)
	req := &nodev1.FormatFileRequest{Workspace: e.Workspace, Path: e.Path, Text: text, TabSize: int32(ind.tabSize), InsertSpaces: ind.spaces, Formatter: name}
	was := e.Buffer.Version()
	var res *nodev1.FormatFileResponse
	p.scope.Do(func(ctx context.Context) (err error) {
		if wait > 0 {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, wait)
			defer cancel()
		}
		res, err = p.act.Node(e.Node).Format.FormatFile(ctx, req)
		return err
	}, func(err error) {
		if err == nil && (p.entries[modelKey(e.WsKey, e.Path)] != e || e.Buffer.Version() != was) {
			err = errEdited
		}
		done(res.GetText(), res.GetFormatter(), err)
	})
}

// put makes the buffer's text out of before, which it is, as one step of undo
// that changes only the lines that differ.
func (p *Models) put(e *Entry, before, text string) {
	if edits := lineEdits(before, text); len(edits) > 0 {
		e.Buffer.Edit(edits...)
		p.refresh(e)
	}
}

// formatText has the buffer's text formatted, as formatted does, and puts
// the result in the buffer.
func (p *Models) formatText(e *Entry, name string, wait time.Duration, done func(used string, err error)) {
	before := e.Buffer.String()
	p.formatted(e, before, name, wait, func(out, used string, err error) {
		if err == nil {
			p.put(e, before, out)
		}
		done(used, err)
	})
}

// Format formats an open file with the formatter name, or the one its node has
// for it when name is "". What goes wrong is told in a toast.
func (p *Models) Format(wsKey, path, name string) {
	e := p.entries[modelKey(wsKey, path)]
	if e.Path == settings.IDEJSONPath || e.Path == settings.SnippetsPath {
		p.fmt.say(connect.NewError(connect.CodeNotFound, "这个文档存在这台设备上，没有可用的格式化器"))
		return
	}
	p.formatText(e, name, 0, func(_ string, err error) { p.fmt.say(err) })
}

// FormatWith lists the formatters the node has for an open file and asks which
// one to use, offering to make it the default of files like it.
func (p *Models) FormatWith(wsKey, path string) {
	e := p.entries[modelKey(wsKey, path)]
	var res *nodev1.ListFormattersResponse
	p.scope.Do(func(ctx context.Context) (err error) {
		res, err = p.act.Node(e.Node).Format.ListFormatters(ctx, &nodev1.ListFormattersRequest{Workspace: e.Workspace, Path: e.Path})
		return err
	}, func(err error) {
		if err == nil && serverFormats(e, false) {
			// The file's server, listed as the formatters are.
			name := ui.Untrack(e.doc.Status).GetName()
			res.Formatters = append(res.Formatters, &nodev1.FormatterInfo{Name: byServer, Title: "语言服务器（" + name + "）", Program: name,
				Installed: true, Selected: res.GetConfigured() == byServer})
		}
		switch {
		case err != nil:
			p.fmt.say(err)
		case len(res.GetFormatters()) == 0:
			p.fmt.say(connect.Errorf(connect.CodeNotFound, "没有适用于 %s 的格式化器", e.Path))
		default:
			p.fmt.picking.Set(&formatAsk{e, res})
		}
	})
}

// say tells in a toast why formatting did not go through; nothing for success.
func (h *formatHost) say(err error) {
	switch {
	case err == nil:
	case connect.CodeOf(err) == connect.CodeUnimplemented:
		toast.Show(h.c, toast.Toast{Title: "无法格式化", Description: "这台机器的节点版本过旧，升级节点后可用。", Tone: toast.Error})
	case errors.Is(err, errEdited):
		toast.Show(h.c, toast.Toast{Title: "已放弃格式化", Description: err.Error()})
	case connect.CodeOf(err) == connect.CodeNotFound:
		toast.Show(h.c, toast.Toast{Title: "没有可用的格式化器", Description: toast.Message(err)})
	case connect.CodeOf(err) == connect.CodeFailedPrecondition:
		toast.Show(h.c, toast.Toast{Title: "无法格式化", Description: toast.Message(err), Tone: toast.Warning})
	default:
		toast.Show(h.c, toast.Toast{Title: "格式化失败", Description: toast.Message(err), Tone: toast.Error})
	}
}

// savedUnformatted tells, once for each reason, why saving formatted nothing.
// A file no formatter applies to, a node too old, and a buffer edited
// meanwhile are not worth a word.
func (h *formatHost) savedUnformatted(err error) {
	if err == nil || errors.Is(err, errEdited) {
		return
	}
	if code := connect.CodeOf(err); code == connect.CodeNotFound || code == connect.CodeUnimplemented {
		return
	}
	reason := toast.Message(err)
	if !h.told[reason] {
		h.told[reason] = true
		toast.Show(h.c, toast.Toast{Title: "保存时没能格式化，已照常保存", Description: reason, Tone: toast.Warning})
	}
}

// save writes the file, made ready as the settings say: the spaces taken off
// the ends of its lines (but a Markdown file's, which two make a line break),
// then formatted, then ended with a line break. The three are one step of undo.
func (p *Models) save(e *Entry, force bool, encoding string, done func(error)) {
	set := p.fmt.set
	lang := canonical(e.languageOf())
	trim := set.TrimOnSave.For(lang) && !IsMarkdown(lang)
	final, format := set.FinalNewlineOnSave.For(lang), set.FormatOnSave.For(lang)
	if settings.IsDocument(e.Path) || !trim && !final && !format {
		p.write(e, force, encoding, done)
		return
	}
	before := e.Buffer.String()
	text := before
	if trim {
		text = trimTrailingSpace(text)
	}
	finish := func(text string) {
		if final {
			text = endWithNewline(text)
		}
		p.put(e, before, text)
		p.write(e, force, encoding, done)
	}
	if !format {
		finish(text)
		return
	}
	p.formatted(e, text, "", saveWait, func(out, used string, err error) {
		p.fmt.savedUnformatted(err)
		switch {
		case err == nil:
			if trim && used == byServer {
				// The server formatted the buffer's text, not the one trimmed.
				out = trimTrailingSpace(out)
			}
			finish(out)
		case errors.Is(err, errEdited):
			p.write(e, force, encoding, done)
		default:
			finish(text)
		}
	})
}

// trimTrailingSpace is the text with the spaces and tabs taken off the end of
// each line.
func trimTrailingSpace(text string) string {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Join(lines, "\n")
}

// endWithNewline is the text with a line break at its end, unless it is empty
// or has one: the line it ends with is the last.
func endWithNewline(text string) string {
	if text == "" || strings.HasSuffix(text, "\n") {
		return text
	}
	return text + "\n"
}

// setFormatDefault makes the formatter name the default of the files whose
// key, an extension or a name, is key, in the node's settings.
func (p *Models) setFormatDefault(node, key, name, title string) {
	n := p.m.Nodes.Peek()[indexOfNode(p.m, node)]
	next := proto.CloneOf(n.Settings.Peek())
	if next.FormatDefault == nil {
		next.FormatDefault = map[string]string{}
	}
	next.FormatDefault[key] = name
	var got *nodev1.NodeSettings
	p.scope.Do(func(ctx context.Context) error {
		res, err := p.act.Node(node).System.UpdateSettings(ctx, &nodev1.UpdateSettingsRequest{Settings: next})
		got = res.GetSettings()
		return err
	}, func(err error) {
		if err != nil {
			toast.Show(p.fmt.c, toast.Toast{Title: "无法保存默认格式化器", Description: toast.Message(err), Tone: toast.Error})
			return
		}
		n.Settings.Set(got)
		toast.Show(p.fmt.c, toast.Toast{Title: "已设为 " + key + " 文件的默认格式化器", Description: title + "，记在这台机器的节点设置里。", Tone: toast.Success})
	})
}

func indexOfNode(m *state.App, id string) int {
	for i, n := range m.Nodes.Peek() {
		if n.ID == id {
			return i
		}
	}
	return -1
}

var (
	// A formatter of the question: a bordered row, the chosen one filled.
	formatRow   = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Padding(10, 12), s.Radius(theme.RadiusLG), s.BorderWidth(1), s.BorderColor(s.Palette.Border), theme.TextSM, s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Muted.Alpha(0.7))))
	formatChose = s.Of(s.Background(theme.Muted.Alpha(0.45)), s.BorderColor(s.Palette.Text.Alpha(0.4)))
	formatWords = s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))
	formatMuted = s.Of(theme.TextXS, s.TextColor(s.Palette.TextMuted))
	formatCode  = s.Of(theme.Mono, theme.TextXS, s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	// The choice of making it the default: as the options of a question.
	formatDefault = s.Of(s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10), s.Margin(4, 0, 0, 0), s.Padding(2, 4), theme.TextXS, s.Cursor(s.CursorPointer))
)

// pickDialog asks which of the node's formatters of the file to use; the one it
// would use is chosen, else the first that is installed.
func (p *Models) pickDialog(q *formatAsk) {
	h := p.fmt
	list := q.list.GetFormatters()
	first := 0
	for i, f := range list {
		if f.GetSelected() {
			first = i
			break
		}
		if f.GetInstalled() && !list[first].GetInstalled() {
			first = i
		}
	}
	chosen := ui.NewSignal(first)
	asDefault := ui.NewSignal(false)
	shut := func() { h.picking.Set(nil) }
	run := func() {
		f := list[chosen.Peek()]
		setDefault := asDefault.Peek()
		shut()
		p.formatText(q.e, f.GetName(), 0, func(_ string, err error) {
			h.say(err)
			if err == nil && setDefault {
				p.setFormatDefault(q.e.Node, q.list.GetDefaultKey(), f.GetName(), f.GetTitle())
			}
		})
	}
	title := "用…格式化"
	dialog.Frame(h.c, dialog.Options{Label: title, MaxWidth: 440, Close: shut}, func(wide func() bool) {
		dialog.Header(wide, nil, title, "选一个格式化器来整理「"+path.Base(q.e.Path)+"」。")
		dialog.Panel(s.Gap(6), func() {
			for i, f := range list {
				ui.Row().Role(ui.RoleButton).Label(f.GetTitle()).Style(formatRow, s.When(func() bool { return chosen.Get() == i }, formatChose)).
					OnClick(func() { chosen.Set(i) }).Children(func() {
					ui.Column().Style(formatWords).Children(func() {
						ui.Text(f.GetTitle()).Style(s.FontWeight(s.Medium))
						ui.Text(f.GetProgram()).Style(formatCode)
					})
					ui.Show(func() bool { return !f.GetInstalled() }, func() { ui.Text("未安装").Style(formatMuted) })
					ui.Show(func() bool { return q.list.GetConfigured() == f.GetName() }, func() { ui.Text("默认").Style(formatMuted) })
					ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true)).Children(func() {
						ui.Show(func() bool { return chosen.Get() == i }, func() { icon.Of(icon.Check, 16) })
					})
				})
			}
			ui.Row().Style(formatDefault).OnClick(func() { asDefault.Set(!asDefault.Peek()) }).Children(func() {
				ui.Checkbox(asDefault, "").Label("设为 " + q.list.GetDefaultKey() + " 文件的默认")
				ui.Text("设为 " + q.list.GetDefaultKey() + " 文件的默认").Style(s.Grow(1))
			})
		})
		dialog.Footer(wide, nil, func(tall s.Attr) {
			ui.Button("取消").Style(theme.Ghost, tall).OnClick(shut)
			ui.Button("格式化").Style(theme.Primary, tall).AutoFocus().OnClick(run)
		})
	})
}

// lineEdits are the edits that make old into new by their lines, as the lines
// that differ say, each cut to the bytes within them that do: the edits of
// formatting, which leave carets and folds in the lines that stay. Offsets are
// of old.
func lineEdits(old, new string) []editor.Edit {
	if old == new {
		return nil
	}
	lines := strings.SplitAfter(old, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	starts := make([]int, len(lines)+1)
	for i, l := range lines {
		starts[i+1] = starts[i] + len(l)
	}
	var edits []editor.Edit
	for _, h := range editor.DiffPatch("", "", old, new).Hunks {
		// A hunk that has no old lines starts after the line it names.
		line := h.OldStart - 1
		if h.OldLines == 0 {
			line++
		}
		var cur *editor.Edit
		var last byte
		for _, l := range h.Lines {
			switch l[0] {
			case ' ':
				if cur != nil {
					edits, cur = append(edits, trimmed(old, *cur)), nil
				}
				line++
			case '-':
				if cur == nil {
					cur = &editor.Edit{Start: starts[line]}
				}
				line++
				cur.End = starts[line]
			case '+':
				if cur == nil {
					cur = &editor.Edit{Start: starts[line], End: starts[line]}
				}
				cur.Text += l[1:] + "\n"
			case '\\':
				// The line before has no newline at its end.
				if last == '+' {
					cur.Text = strings.TrimSuffix(cur.Text, "\n")
				}
			}
			last = l[0]
		}
		if cur != nil {
			edits = append(edits, trimmed(old, *cur))
		}
	}
	return edits
}

// trimmed is the edit without the bytes at the ends of its range that its text
// has alike, cut at whole characters.
func trimmed(old string, e editor.Edit) editor.Edit {
	a, b := old[e.Start:e.End], e.Text
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	for i > 0 && i < len(a) && !utf8.RuneStart(a[i]) {
		i--
	}
	j := 0
	for j < len(a)-i && j < len(b)-i && a[len(a)-1-j] == b[len(b)-1-j] {
		j++
	}
	for j > 0 && !utf8.RuneStart(a[len(a)-j]) {
		j--
	}
	return editor.Edit{Start: e.Start + i, End: e.End - j, Text: b[i : len(b)-j]}
}

// formatEntries are the context menu's items of formatting: the document,
// the selection when the file's server formats ranges, and a pick of the
// formatter.
func (v *view) formatEntries() []menuEntry {
	items := []menuEntry{{"格式化文档", keys.FormatDocument, func() { v.format(false) }}}
	if v.lang != nil && v.lang.selected() && serverFormats(v.entryOrNil(), true) {
		items = append(items, menuEntry{"格式化选区", "", v.lang.formatSelection})
	}
	return append(items, menuEntry{"用…格式化…", "", func() { v.format(true) }})
}

// selected says the editor has a selection.
func (ls *session) selected() bool {
	sel := ls.st.Selection()
	return sel.Anchor != sel.Head
}

// formatSelection has the file's server format the lines of the selection.
func (ls *session) formatSelection() {
	sel := ls.st.Selection()
	r := [2]int{min(sel.Anchor, sel.Head), max(sel.Anchor, sel.Head)}
	ls.v.p.formatRange(ls.e, r, ls.v.p.fmt.say)
}
