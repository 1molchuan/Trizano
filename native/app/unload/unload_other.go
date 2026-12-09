//go:build !js

package unload

// Guard has a browser ask before its page goes; a desktop window asks through
// its shell.
func Guard(bool) {}
