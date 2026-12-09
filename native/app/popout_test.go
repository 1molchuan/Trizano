package app

// The two ways to a terminal's own window, a test:
//
//  1. The sidebar's "open in a new window" and the terminal pane's pop-out
//     button ask the desktop app's shell for the node's terminal by its id.

import (
	"testing"

	"github.com/egoist/mygo/ui"

	appshell "github.com/1molchuan/trizano/native/app/shell"
	"github.com/1molchuan/trizano/native/fixture"
)

func TestTerminalEntriesAskTheShellForAWindow(t *testing.T) {
	sh := fixture.NewShell(appshell.Standalone)
	appshell.Current = sh
	t.Cleanup(func() { appshell.Current = nil })
	var side, pane func(node, terminal string)
	tt := ui.NewTester(func() {
		s := new(shell)
		side, pane = s.sidebarHooks(ui.Current()).TerminalWindow, s.terminalHooks().PopOut
	}, 100, 100)
	t.Cleanup(tt.Close)
	side("mac-mini", "terminals/t1")
	pane("vps", "t2")
	if got := sh.Calls; len(got) != 2 || got[0] != "OpenTerminal mac-mini t1" || got[1] != "OpenTerminal vps t2" {
		t.Errorf("the shell was asked %q", got)
	}
}
