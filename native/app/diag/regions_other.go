//go:build !js && !windows

package diag

// regions has no walk of the address space here: Linux's smaps_rollup (process)
// tells what it needs.
func regions() *Regions { return nil }
