package editor

import (
	"github.com/1molchuan/trizano/native/app/keys"
	nodev1 "github.com/1molchuan/trizano/server/gen/trizano/node/v1"
)

// The window's commands of the language service beyond the code actions,
// on the plain editor shown last: renaming, the places of a symbol, the
// parameter hints and formatting the selection.

// Answers says the file shown has a server that does what has says; a
// binding calling it follows that.
func (a *Actions) Answers(has func(*nodev1.LanguageServerStatus) bool) bool {
	ls := a.cur.Get()
	return ls != nil && ls.status() != nil && has(ls.status())
}

// Selected says the editor shown has a selection; a binding calling it
// follows that.
func (a *Actions) Selected() bool {
	ls := a.cur.Get()
	return ls != nil && ls.selected()
}

// on runs fn on the session of the file shown, if any.
func (a *Actions) on(fn func(ls *session)) {
	if ls := a.cur.Peek(); ls != nil {
		fn(ls)
	}
}

// Rename renames the symbol at the caret, as F2 does.
func (a *Actions) Rename() { a.on((*session).rename) }

// References, Implementations and TypeDefinitions go to the places of the
// symbol at the caret.
func (a *Actions) References() { a.on(func(ls *session) { ls.locate(references) }) }

func (a *Actions) Implementations() { a.on(func(ls *session) { ls.locate(implementations) }) }

func (a *Actions) TypeDefinitions() { a.on(func(ls *session) { ls.locate(typeDefinitions) }) }

// ParameterHints shows the signatures of the call at the caret.
func (a *Actions) ParameterHints() { a.on(func(ls *session) { ls.hints.show() }) }

// FormatSelection formats the selection as the file's server does.
func (a *Actions) FormatSelection() { a.on((*session).formatSelection) }

// goEntries are the context menu's items for the places of the symbol at the
// caret that the file's server answers, with their keys; the editor's own
// item goes to the definition.
func (ls *session) goEntries() []menuEntry {
	return ls.answered([]answerable{
		{menuEntry{"转到引用", keys.GoReferences, func() { ls.locate(references) }}, (*nodev1.LanguageServerStatus).GetReferences},
		{menuEntry{"转到实现", keys.GoImplementations, func() { ls.locate(implementations) }}, (*nodev1.LanguageServerStatus).GetImplementation},
		{menuEntry{"转到类型定义", keys.GoTypeDefinition, func() { ls.locate(typeDefinitions) }}, (*nodev1.LanguageServerStatus).GetTypeDefinition},
	})
}

// answerable is a menu item with what the server must be able to do for it.
type answerable struct {
	menuEntry
	has func(*nodev1.LanguageServerStatus) bool
}

// answered are the items of the list the file's server can do.
func (ls *session) answered(items []answerable) []menuEntry {
	var out []menuEntry
	for _, it := range items {
		if ls.answers(it.has) {
			out = append(out, it.menuEntry)
		}
	}
	return out
}
