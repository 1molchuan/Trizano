package gitpane

import (
	"github.com/egoist/mygo/ui"

	"github.com/1molchuan/trizano/native/state"
)

// Writes is a queue of git writes, run one after another, as the Git pane's
// are: a window with source control of its own (the IDE's) uses it too.
// Run gives a write the scope its calls run in; Busy counts the writes
// waiting or running.
type Writes = writes

// NewWrites makes a queue whose calls run in scope.
func NewWrites(scope state.Scope) *Writes { return &writes{scope: scope, busy: ui.NewSignal(0)} }

// Busy counts the writes waiting or running.
func (w *writes) Busy() *ui.Signal[int] { return w.busy }

// Run queues a write, which makes its calls in the scope it is given.
func (w *writes) Run(write func(state.Scope)) { w.run(write) }
