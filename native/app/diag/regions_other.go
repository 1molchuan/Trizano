//go:build !js && !windows && !linux

package diag

// regions has no walk of the address space here.
func regions() *Regions { return nil }
