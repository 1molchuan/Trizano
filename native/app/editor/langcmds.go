package editor

import (
	"github.com/egoist/mygo/ui"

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

// placeItems are the context menu's items of the places of the symbol at
// the caret and renaming it, those the file's server answers, with their
// keys.
func (ls *session) placeItems(m *ui.Menu) {
	for _, it := range []struct {
		title string
		cmd   keys.Command
		has   func(*nodev1.LanguageServerStatus) bool
		run   func()
	}{
		{"转到类型定义", keys.GoTypeDefinition, (*nodev1.LanguageServerStatus).GetTypeDefinition, func() { ls.locate(typeDefinitions) }},
		{"转到实现", keys.GoImplementations, (*nodev1.LanguageServerStatus).GetImplementation, func() { ls.locate(implementations) }},
		{"转到引用", keys.GoReferences, (*nodev1.LanguageServerStatus).GetReferences, func() { ls.locate(references) }},
		{"重命名符号", keys.EditorRename, (*nodev1.LanguageServerStatus).GetRename, ls.rename},
	} {
		if !ls.answers(it.has) {
			continue
		}
		item := m.Item(it.title).OnClick(it.run)
		if mods, key, ok := keys.Stroke(it.cmd); ok {
			item.Shortcut(mods, key)
		}
	}
}
