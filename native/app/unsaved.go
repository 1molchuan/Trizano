package app

import appshell "github.com/1molchuan/trizano/native/app/shell"

// unsaved tells the desktop app's shell whether the editors hold edits that
// are not saved, which it asks about before it quits (desktopSetDirty); a
// browser has no shell.
func unsaved(dirty bool) {
	if appshell.Current != nil {
		appshell.Current.SetUnsaved(dirty)
	}
}
