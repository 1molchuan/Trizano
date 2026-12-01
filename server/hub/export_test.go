package hub

import "testing"

// SetHubOS has the hub take itself for running on goos until the test ends.
func SetHubOS(t testing.TB, goos string) {
	old := hubOS
	hubOS = goos
	t.Cleanup(func() { hubOS = old })
}
