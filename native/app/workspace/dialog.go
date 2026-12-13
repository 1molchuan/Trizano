// Package workspace is the dialogs that pick a directory of a node to add as
// a workspace and a file of a workspace to go to: the web client's
// web/src/components/WorkspaceDialog.tsx, AddWorkspaceDialog.tsx and
// FilePicker.tsx.
//
// They are opened from anywhere by Add, Directory and PickFile, which say
// what to do with the answer; Host, made once in the window's view, shows
// them, as toast.Host shows the questions of toast.Confirm. Each is modal:
// it covers the page (overlay.Cover), and Escape closes it.
package workspace

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/app/dialog"
	"github.com/1molchuan/trizano/native/state"
)

// host is a window's dialogs: each is open while its request is not nil.
type host struct {
	m    *state.App
	act  state.Actions
	dir  *ui.Signal[*dirRequest]
	node *ui.Signal[*nodeRequest]
	file *ui.Signal[*fileRequest]
}

// hosts are the windows' dialogs, by their contexts.
var hosts = map[*ui.Context]*host{}

// Host shows the dialogs Add, Directory and PickFile open. Call it once in
// the window's view.
func Host(m *state.App, act state.Actions) {
	c := ui.Current()
	h := &host{m: m, act: act, dir: ui.NewSignal[*dirRequest](nil), node: ui.NewSignal[*nodeRequest](nil), file: ui.NewSignal[*fileRequest](nil)}
	hosts[c] = h
	ui.OnCleanup(func() { delete(hosts, c) })
	ui.DynamicOn(h.dir.Get, func(r *dirRequest) {
		if r != nil {
			directoryDialog(c, h, r)
		}
	})
	ui.DynamicOn(h.node.Get, func(r *nodeRequest) {
		if r != nil {
			nodeDialog(c, h, r)
		}
	})
	ui.DynamicOn(h.file.Get, func(r *fileRequest) {
		if r != nil {
			fileDialog(c, h, r)
		}
	})
}

var (
	// The directory dialog's panel: a scroll view with a gap between its rows.
	panelBox = s.Of(s.MinHeight(0), dialog.PanelPadding, s.Gap(12))
	plain    = s.Of()
)

// pick chooses the style by the width of the window.
func pick(wide func() bool, w, n s.Attr) func() s.Attr {
	return func() s.Attr {
		if wide() {
			return w
		}
		return n
	}
}
