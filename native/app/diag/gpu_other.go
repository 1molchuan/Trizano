//go:build !js && !windows

package diag

// gpu has no GPU to tell of here: DXGI is Windows'.
func gpu() []Adapter { return nil }
