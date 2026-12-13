package browserpane

import "github.com/1molchuan/trizano/native/state"

// desktop is false in a browser, whose pages come as the node's own
// browser streams them (open.ts).
const desktop = false

func startForward(state.Actions, string, int) error { return nil }

func stopForward(int) {}
