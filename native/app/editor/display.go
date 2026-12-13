package editor

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"github.com/1molchuan/trizano/native/app/settings"
)

// What the device's settings make of how the plain editor shows its text: the
// line numbers, where spaces and tabs show, the carets' shape, the ruler,
// where lines wrap, whether the text scrolls past its last line and whether
// indentation shows its levels. Each is a field of MyGo's State, set as the
// setting changes, so that an editor already open follows it.

// shapes are the carets' shapes of the settings.
var shapes = map[settings.CaretShape]editor.CursorShape{
	settings.CaretLine: editor.CursorBar, settings.CaretBlock: editor.CursorBlock, settings.CaretUnderline: editor.CursorUnderline,
}

// display has the editor st follow the settings of how it shows its text; vm
// tells it the carets' shape, which the Vim mode has a say in.
func (v *view) display(e *Entry, st *editor.State, vm *vimMode) {
	set := v.set
	numbers := map[settings.LineNumbers]editor.LineNumbers{
		settings.LinesOn: editor.LineNumbersOn, settings.LinesRelative: editor.LineNumbersRelative, settings.LinesOff: editor.LineNumbersOff,
	}
	spaces := map[settings.Whitespace]editor.Whitespace{
		settings.SpaceSelection: editor.WhitespaceSelection, settings.SpaceNone: editor.WhitespaceNone, settings.SpaceAll: editor.WhitespaceAll,
		settings.SpaceTrailing: editor.WhitespaceTrailing, settings.SpaceBoundary: editor.WhitespaceBoundary,
	}
	type shown struct {
		cursor  settings.CaretShape
		numbers settings.LineNumbers
		spaces  settings.Whitespace
		ruler   int
		wrap    int
		past    bool
		guides  bool
	}
	ui.Watch(func() shown {
		v.opts.Get()
		v.p.rev.Get()
		lang := canonical(e.languageOf())
		return shown{
			cursor: set.EditorCursorShape.For(lang), numbers: set.EditorLineNumbers.For(lang),
			spaces: set.EditorWhitespace.For(lang), ruler: set.EditorRuler.For(lang),
			wrap: set.EditorWrapColumn.For(lang), past: set.EditorScrollPastEnd.For(lang),
			guides: set.EditorIndentGuides.For(lang),
		}
	}, func(d, _ shown) {
		st.LineNumbers, st.Whitespace, st.WrapColumn = numbers[d.numbers], spaces[d.spaces], d.wrap
		st.NoScrollPastEnd, st.NoIndentGuides = !d.past, !d.guides
		st.WrapGuides = nil
		if d.ruler > 0 {
			st.WrapGuides = []int{d.ruler}
		}
		vm.cursor = shapes[d.cursor]
		vm.reshape()
		st.Refresh()
	})
}

// newFile gives a file that is new, empty, the line ending the settings ask
// for, which it keeps as lines are added; one with text keeps the ending it has.
func (v *view) newFile(e *Entry) {
	if e.Disk == "" && ui.Untrack(func() settings.LineEnding { return v.set.EditorNewFileEOL.For(canonical(e.languageOf())) }) == settings.EndCRLF {
		e.Buffer.SetLineEnding(string(settings.EndCRLF))
		e.Buffer.MarkSaved()
	}
}
