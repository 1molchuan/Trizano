package editor

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
)

// highlightMax is how long a text shows highlighted in Preview: larger ones
// are shown plain, as the web's HIGHLIGHT_MAX, for highlighting them would
// hold the page up.
const highlightMax = 200_000

// Preview shows a text read only, as the files pane's CodePreview does:
// numbered lines, highlighted as the path says, wrapped as the code setting
// asks, and the line asked for marked and put in the middle (Line 0 for
// none). text is followed as it changes, keeping where the view is; it is
// made anew for another path.
func Preview(path string, text func() string, line func() Reveal) ui.Element {
	return preview(path, text, line, false)
}

// ColorPreview shows the current line as well as the syntax of a sample.
func ColorPreview(path, text string) ui.Element {
	return preview(path, func() string { return text }, func() Reveal { return Reveal{} }, true)
}

func preview(path string, text func() string, line func() Reveal, active bool) ui.Element {
	set := settings.Use()
	// The newline that ends the last line starts no line of its own.
	trim := func() string { return strings.TrimSuffix(text(), "\n") }
	first := ui.Untrack(trim)
	plain := len(first) > highlightMax
	buf := editor.NewBuffer(first)
	lang := "plaintext"
	if !plain {
		lang = canonical(Detect(path, buf.Line(0)))
		buf.SetLanguage(syntaxOf(lang))
		if buf.Language() == nil {
			lang = "plaintext"
		}
	}
	// Monaco's padding of 8 above and below the lines.
	st := &editor.State{Buffer: buf, GutterDigits: 4, ReadOnly: true, NoFolding: true, NoActiveLine: !active, NoScrollPastEnd: true,
		CursorShape: editor.CursorNone, Label: path}
	colorsOf := ui.NewMemo(func() *editor.Theme {
		th := CodeTheme(set, lang)
		// No caret: no line is the active one.
		if !active {
			th.ActiveLineNumber = th.LineNumber
		}
		return th
	})
	marked := ui.NewMemo(func() editor.LineBackground {
		vs, _ := vars()
		return editor.LineBackground{Color: vs.Color("--info-surface")}
	})
	ui.Watch(func() look {
		font, line := fileFont(set, lang, 1.5)
		return look{font: font, line: line, wrap: set.CodeWrap.For(lang), theme: colorsOf.Get()}
	}, func(l, _ look) {
		st.Font, st.LineHeight = l.font, l.line
		st.SoftWrap, st.Theme = l.wrap, l.theme
		st.Scrollbar = barOf()
		st.Refresh()
	})
	el := editor.View(st).Style(fill)
	st.SetBlocks([]editor.Block{{Line: 0, Above: true, Height: 8, Content: room}, {Line: buf.LineCount() - 1, Height: 8, Content: room}})
	ui.Watch(trim, func(t, _ string) {
		if t != buf.String() {
			buf.Reset(t)
			st.SetBlocks([]editor.Block{{Line: 0, Above: true, Height: 8, Content: room}, {Line: buf.LineCount() - 1, Height: 8, Content: room}})
		}
	})
	reveal := func(n int) {
		bg := marked.Peek()
		bg.First, bg.Last = n-1, n-1
		st.LineBackgrounds = []editor.LineBackground{bg}
		st.Refresh()
		st.SetScrollY(st.LineTop(n-1) - st.ViewportHeight()/2)
	}
	// The line is revealed once the view is laid out, and as it is asked again.
	laid := ui.NewMemo(func() bool { return el.Size().Get().Height > 0 })
	type ask struct {
		Reveal
		laid bool
	}
	ui.Watch(func() ask { return ask{line(), laid.Get()} }, func(a, _ ask) {
		if a.Line > 0 && a.laid {
			reveal(min(a.Line, buf.LineCount()))
		}
	})
	return el
}

// barOf is the scroll bar in the palette's thumb color.
func barOf() editor.ScrollbarStyle { v, _ := vars(); return scrollbar(v) }
