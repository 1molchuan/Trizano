package app

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/editor"
	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/app/unload"
	"github.com/1molchuan/trizano/native/state"
)

// unsaved tells the desktop app's shell whether the editors hold edits that
// are not saved, which it asks about before it quits (desktopSetDirty); a
// browser has no shell, and asks before the page goes.
func unsaved(dirty bool) {
	unload.Guard(dirty)
	if appshell.Current != nil {
		appshell.Current.SetUnsaved(dirty)
	}
}

// serveSaveAll gives the shell what saves every file with unsaved edits, for
// the quit that is to save them first.
func serveSaveAll(m *state.App) {
	if appshell.Current == nil {
		return
	}
	appshell.Current.SetSaveAll(func(done func([]string)) {
		editor.For(m).SaveAll(func(left []string, _ error) { done(left) })
	})
	ui.OnCleanup(func() { appshell.Current.SetSaveAll(nil) })
}
