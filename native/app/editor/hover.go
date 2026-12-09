package editor

import (
	"context"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/markdown"
	"github.com/1molchuan/trizano/native/app/theme"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

var (
	// The hover: the editor's popover padded, as wide as a reading column.
	hoverBox = s.Of(s.Padding(8, 10), s.Gap(6), s.MaxWidth(520))
	// A problem in it: the bar of its severity's color, the message, where
	// it comes from muted.
	problemRow = s.Of(s.Gap(6), s.Align(s.Stretch))
	problemBar = s.Of(s.Width(3), s.Radius(1.5), s.NoShrink(true))
	// What the server says, Markdown in the size of the window's tips,
	// scrolled past a third of a screen.
	hoverScroll = s.Of(s.MaxHeight(320))
)

// hovers makes the plain editor's hover: on the text at the end of the
// caret's line, that text in full (the line's problems, its commit);
// elsewhere the problems where the pointer rests, which the editor finds
// itself, and what the file's server says of the word there.
func (v *view) hovers(e *Entry, st *editor.State, ls *session) {
	st.RenderHover = func(panel ui.Element, h *editor.HoverCard) { hoverCard(panel, h, ls) }
	st.OnHover = func(req editor.HoverRequest) {
		buf := e.Buffer
		line := buf.Pos(req.Offset).Line
		end := buf.Offset(editor.Pos{Line: line, Col: len(buf.Line(line))})
		if ls != nil {
			ls.extra = nil
			ls.said.Set(nil)
			ls.stopHover()
		}
		switch {
		case req.Offset == end && v.ends.shown != "" && v.ends.shownLine == line:
			v.lineEndHover(st, ls, line, end)
		case ls != nil && ls.answers(func(st *nodev1.LanguageServerStatus) bool { return st.GetHover() }):
			ls.hover(req.Offset)
		}
	}
}

// lineEndHover shows what the end of a line says, in full: the line's
// problems but those the editor shows there itself, and its commit.
func (v *view) lineEndHover(st *editor.State, ls *session, line, end int) {
	text := ""
	if v.blameDetail != nil {
		text = v.blameDetail(line)
	}
	if ls != nil {
		for _, d := range ls.lineDiagnostics(line) {
			if end < d.Start || end > max(d.End, d.Start+1) {
				ls.extra = append(ls.extra, d)
			}
		}
	}
	if text != "" || ls != nil && len(ls.extra) > 0 {
		st.ShowHover(end, end, text, nil)
	}
}

// hover asks the file's server what the word at off is, and shows it.
func (ls *session) hover(off int) {
	version := ls.e.Buffer.Version()
	var res *nodev1.HoverResponse
	var at editor.Snapshot
	ls.stopHover = ls.ask(version, func(ctx context.Context, doc *nodev1.DocumentRef, node int64, snap editor.Snapshot) (err error) {
		at = snap
		res, err = ls.sp.Client().Hover(ctx, &nodev1.HoverRequest{Doc: doc, Version: node, Position: positionAt(snap, off)})
		return err
	}, func(err error) {
		switch {
		case err != nil:
			ls.failed(err, false)
			return
		case res.GetContents() == "" || ls.e.Buffer.Version() != version:
			return
		}
		start, end := off, off
		if r := res.GetRange(); r != nil {
			start, end = offsetOf(at, r.GetStart()), offsetOf(at, r.GetEnd())
		}
		// The hover may show already, of the problems there: what it says
		// comes into it (hoverCard).
		ls.said.Set(res)
		ls.st.ShowHover(start, end, "", func() {})
	})
}

// hoverCard is the hover's look: the problems, each with the bar of its
// severity's color, then the text in the editor's font, then what the
// server says, which comes into a hover already shown (MyGo makes a hover's
// content anew only as it opens).
func hoverCard(panel ui.Element, h *editor.HoverCard, ls *session) {
	ct := h.Theme()
	panel.Style(hoverBox)
	ds := h.Diagnostics()
	if ls != nil {
		ds = append(ds, ls.extra...)
	}
	for _, d := range ds {
		ui.Row().Style(problemRow).Children(func() {
			ui.Box().Style(problemBar, s.Background(ct.SeverityColor(d.Severity)))
			ui.RichText(func() {
				ui.Text(d.Message)
				if d.Source != "" {
					ui.Text("  " + d.Source).Style(s.TextColor(s.Palette.TextMuted))
				}
			}).Style(theme.TextXS).Selectable()
		})
	}
	if text := h.Text(); text != "" {
		ui.Text(text).Style(s.Font(h.Font().Family), s.FontSize(h.Font().Size), s.TextColor(ct.Text)).Selectable()
	}
	if ls == nil {
		return
	}
	ui.DynamicOn(ls.said.Get, func(res *nodev1.HoverResponse) {
		switch {
		case res == nil:
		case res.GetMarkdown():
			ui.ScrollView().Style(hoverScroll).Children(func() {
				markdown.View(res.GetContents(), &markdown.Options{Size: 12, LineHeight: 18, App: ls.v.m, Act: ls.v.act}).DragAxis(s.Horizontal)
			})
		default:
			ui.Text(res.GetContents()).Style(s.Font(h.Font().Family), s.FontSize(h.Font().Size), s.TextColor(ct.Text)).Selectable()
		}
	})
}
