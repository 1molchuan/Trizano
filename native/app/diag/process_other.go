//go:build !js && !linux && !windows

package diag

// process has nothing of the system's to tell here.
func process() map[string]uint64 { return nil }

// memoryOf has nothing to tell here.
func memoryOf(map[string]uint64) Memory { return Memory{} }
