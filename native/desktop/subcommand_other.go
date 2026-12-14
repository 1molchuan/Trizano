//go:build !js

package desktop

// Subcommand reports whether a desktop-only helper command was named.
func Subcommand() bool {
	return false
}
