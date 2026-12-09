//go:build js

// Package diag has no memory report in a browser, whose page has the
// browser's own tools.
package diag

// Profiling is false: a browser samples nothing for a report.
var Profiling bool

// Enabled is false.
func Enabled() bool { return false }

// Source does nothing.
func Source(string, func() any) {}

// Drop does nothing.
func Drop(string) {}

// Export writes nothing.
func Export() (string, uint64, error) { return "", 0, nil }
