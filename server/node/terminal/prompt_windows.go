//go:build windows

package terminal

// awaitPrompt has nothing to go by: a console does not show which program
// reads it, or how. The shell's first output has to do.
func (m *Manager) awaitPrompt(*Terminal, string) {}
