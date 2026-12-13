//go:build !js

package layout

// onPageHide does nothing: a program that exits flushes through Split.Flush and
// Panes.Flush, which its shell calls.
func onPageHide(func()) {}
