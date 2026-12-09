//go:build !js && !linux && !windows

package diag

// process has nothing of the system's to tell here.
func process() map[string]uint64 { return nil }
