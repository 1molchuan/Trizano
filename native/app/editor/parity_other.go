//go:build !(parity && js)

package editor

import "github.com/1molchuan/trizano/native/state"

// parityStage is the parity bench's (parity_js.go), which only builds with
// the tag parity have.
func parityStage(*state.App, state.Actions) {}
